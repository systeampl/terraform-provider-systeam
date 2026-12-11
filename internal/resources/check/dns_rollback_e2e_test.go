package check_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestCreatePostCreateDNSPatchFailureRollbackFailsTerraformCLI exercises real
// Terraform Core behavior when Create succeeds, post-create DNS Update fails,
// and automatic rollback Delete also fails:
//  1. Initial `terraform apply` fails loudly, saves check ID 88 into state as
//     tainted, and warns the operator to run `terraform untaint` rather than
//     blindly re-applying.
//  2. Following the documented recovery (`terraform untaint` + `terraform plan`
//     + `terraform apply`) produces strictly an in-place `["update"]` action
//     (zero replacement / zero second DELETE / zero duplicate POST) and
//     converges to a zero-diff plan.
func TestCreatePostCreateDNSPatchFailureRollbackFailsTerraformCLI(t *testing.T) {
	tfBin, err := exec.LookPath("terraform")
	if err != nil {
		t.Skip("terraform CLI not found in PATH")
	}

	// Build provider binary into a temp dir for dev_overrides.
	binDir := t.TempDir()
	providerBin := filepath.Join(binDir, "terraform-provider-systeam")
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	buildCmd := exec.Command("go", "build", "-o", providerBin, ".")
	buildCmd.Dir = repoRoot
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build provider failed: %v\n%s", err, out)
	}

	// Stateful fake SysChecks API injecting:
	//   POST /api/checks/       -> 200 (creates check 88 with DNS flags false)
	//   1st PUT /api/checks/88  -> 500 (DNS post-create patch fails)
	//   1st DELETE /api/checks/88 -> 503 (rollback delete fails)
	//   subsequent GET/PUT /api/checks/88 -> 200 (in-place reconciliation)
	var mu sync.Mutex
	var calls []string
	var postCount, putCount, deleteCount int
	stored := map[string]any{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")

		renderCheck := func() []byte {
			b, _ := json.Marshal(stored)
			return b
		}

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/checks/":
			postCount++
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			stored = map[string]any{
				"id":                           88,
				"geo_monitoring_enabled":       true,
				"pagespeed_interval":           86400,
				"dns_change_detection_enabled": false,
				"dns_change_alert_channel_ids": "",
				"dns_dnssec_enabled":           false,
			}
			for k, v := range payload {
				stored[k] = v
			}
			// Simulate backend CheckCreate ignoring DNS-only update fields.
			stored["id"] = 88
			stored["dns_change_detection_enabled"] = false
			stored["dns_change_alert_channel_ids"] = ""
			stored["dns_dnssec_enabled"] = false
			_, _ = w.Write(renderCheck())
		case r.Method == http.MethodGet && r.URL.Path == "/api/checks/88":
			_, _ = w.Write(renderCheck())
		case (r.Method == http.MethodPut || r.Method == http.MethodPatch) && r.URL.Path == "/api/checks/88":
			putCount++
			if putCount == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"detail":"injected dns update failure"}`))
				return
			}
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			for k, v := range payload {
				stored[k] = v
			}
			_, _ = w.Write(renderCheck())
		case r.Method == http.MethodDelete && r.URL.Path == "/api/checks/88":
			deleteCount++
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"detail":"injected delete failure"}`))
		default:
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	workDir := t.TempDir()
	tfrcPath := filepath.Join(workDir, "dev.tfrc")
	tfrc := fmt.Sprintf(`provider_installation {
  dev_overrides {
    "systeampl/systeam" = %q
  }
  direct {}
}
`, binDir)
	if err := os.WriteFile(tfrcPath, []byte(tfrc), 0o600); err != nil {
		t.Fatalf("write tfrc: %v", err)
	}

	mainTF := fmt.Sprintf(`terraform {
  required_providers {
    systeam = {
      source = "systeampl/systeam"
    }
  }
}

provider "systeam" {
  api_url   = %q
  api_token = "pat_test"
}

resource "systeam_check" "dns" {
  name                         = "dns-e2e-recovery"
  project_id                   = 93
  type                         = "dns"
  url                          = "example.com"
  dns_change_detection_enabled = true
  dns_change_alert_channel_ids = "12"
  dns_dnssec_enabled           = true
}
`, srv.URL)
	if err := os.WriteFile(filepath.Join(workDir, "main.tf"), []byte(mainTF), 0o600); err != nil {
		t.Fatalf("write main.tf: %v", err)
	}

	runTF := func(args ...string) (string, error) {
		cmd := exec.Command(tfBin, args...)
		cmd.Dir = workDir
		cmd.Env = append(os.Environ(),
			"TF_CLI_CONFIG_FILE="+tfrcPath,
			"TF_IN_AUTOMATION=1",
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// Step 1: Initial apply fails after Create=200, Update=500, Delete=503.
	applyOut, err := runTF("apply", "-auto-approve", "-no-color")
	if err == nil {
		t.Fatalf("expected initial terraform apply to fail, succeeded:\n%s", applyOut)
	}
	normalizedApplyOut := strings.Join(strings.Fields(applyOut), " ")
	if !strings.Contains(normalizedApplyOut, "88") ||
		!strings.Contains(normalizedApplyOut, "terraform untaint <resource_address>") ||
		!strings.Contains(normalizedApplyOut, "terraform destroy -target=<resource_address>") ||
		!strings.Contains(normalizedApplyOut, "tofu destroy -target=<resource_address>") ||
		strings.Contains(normalizedApplyOut, "'terraform destroy'") {
		t.Fatalf("expected error output to mention check ID 88, terraform untaint, and target-scoped destroy commands, got:\n%s", applyOut)
	}

	// Step 2: Confirm state recorded check ID 88 as tainted (not orphaned).
	showOut, err := runTF("state", "show", "-no-color", "systeam_check.dns")
	if err != nil {
		t.Fatalf("terraform state show failed: %v\n%s", err, showOut)
	}
	if !strings.Contains(showOut, "id") || !strings.Contains(showOut, "88") || !strings.Contains(showOut, "(tainted)") {
		t.Fatalf("expected tainted check 88 in state, got:\n%s", showOut)
	}

	// Step 3: Follow documented recovery: untaint, then plan and inspect JSON plan.
	if out, err := runTF("untaint", "-no-color", "systeam_check.dns"); err != nil {
		t.Fatalf("terraform untaint failed: %v\n%s", err, out)
	}
	if out, err := runTF("plan", "-out=tfplan", "-no-color"); err != nil {
		t.Fatalf("terraform plan after untaint failed: %v\n%s", err, out)
	}
	planJSON, err := runTF("show", "-json", "tfplan")
	if err != nil {
		t.Fatalf("terraform show -json tfplan failed: %v\n%s", err, planJSON)
	}
	var parsedPlan struct {
		ResourceChanges []struct {
			Address string `json:"address"`
			Change  struct {
				Actions []string `json:"actions"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal([]byte(planJSON), &parsedPlan); err != nil {
		t.Fatalf("unmarshal plan JSON: %v", err)
	}
	if len(parsedPlan.ResourceChanges) != 1 {
		t.Fatalf("expected 1 resource change, got %d", len(parsedPlan.ResourceChanges))
	}
	actions := parsedPlan.ResourceChanges[0].Change.Actions
	if len(actions) != 1 || actions[0] != "update" {
		t.Fatalf("expected strictly in-place [\"update\"] after untaint (no destroy/recreate), got actions=%v", actions)
	}

	// Step 4: Apply the in-place plan and verify no second POST or DELETE occurred.
	if out, err := runTF("apply", "-auto-approve", "-no-color", "tfplan"); err != nil {
		t.Fatalf("recovery terraform apply failed: %v\n%s", err, out)
	}

	mu.Lock()
	gotPost, gotPut, gotDelete := postCount, putCount, deleteCount
	gotDNSChange, _ := stored["dns_change_detection_enabled"].(bool)
	gotDNSChannels, _ := stored["dns_change_alert_channel_ids"].(string)
	gotDNSSEC, _ := stored["dns_dnssec_enabled"].(bool)
	gotCalls := append([]string(nil), calls...)
	mu.Unlock()

	if gotPost != 1 {
		t.Fatalf("expected exactly 1 POST /api/checks/ (zero duplicate), got %d; calls=%v", gotPost, gotCalls)
	}
	if gotDelete != 1 {
		t.Fatalf("expected exactly 1 DELETE (initial failed rollback only, zero replacement delete), got %d; calls=%v", gotDelete, gotCalls)
	}
	if gotPut != 2 {
		t.Fatalf("expected 2 PUTs (1 failed initial + 1 recovery in-place update), got %d; calls=%v", gotPut, gotCalls)
	}
	if !gotDNSChange || gotDNSChannels != "12" || !gotDNSSEC {
		t.Fatalf("DNS settings not reconciled in place: change=%v channels=%q dnssec=%v", gotDNSChange, gotDNSChannels, gotDNSSEC)
	}

	// Step 5: Final plan must report zero diff (exit code 0).
	if out, err := runTF("plan", "-detailed-exitcode", "-no-color"); err != nil {
		t.Fatalf("expected zero-diff final plan after recovery, got %v:\n%s", err, out)
	}
}
