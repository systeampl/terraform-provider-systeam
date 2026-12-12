package notification_channel_test

import (
	"context"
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

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	syschecks "github.com/systeampl/syschecks-go"
	nc "github.com/systeampl/terraform-provider-systeam/internal/resources/notification_channel"
)

func newConfiguredResource(t *testing.T, baseURL string) resource.Resource {
	t.Helper()
	client, err := syschecks.New(baseURL, "pat_test")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	res := nc.NewResource()
	cfgRes := res.(resource.ResourceWithConfigure)
	var cfgResp resource.ConfigureResponse
	cfgRes.Configure(context.Background(), resource.ConfigureRequest{ProviderData: client}, &cfgResp)
	if cfgResp.Diagnostics.HasError() {
		t.Fatalf("Configure diagnostics: %v", cfgResp.Diagnostics)
	}
	return res
}

func makeRawModel(ctx context.Context, t *testing.T, res resource.Resource, m nc.NotificationChannelModel) tfsdk.State {
	t.Helper()
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	st := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := st.Set(ctx, &m); diags.HasError() {
		t.Fatalf("state.Set: %v", diags)
	}
	return st
}

func makePlanModel(ctx context.Context, t *testing.T, res resource.Resource, m nc.NotificationChannelModel) tfsdk.Plan {
	t.Helper()
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	pl := tfsdk.Plan{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := pl.Set(ctx, &m); diags.HasError() {
		t.Fatalf("plan.Set: %v", diags)
	}
	return pl
}

// TestMaskedSecretConfigPreservedAcrossCRUD verifies that masked "******"
// values returned by the API preserve planned/prior secrets, unmanaged
// server-generated secrets (signing_secret) do not pollute state and are
// preserved on PUT, while intentionally removed secrets are dropped on PUT.
func TestMaskedSecretConfigPreservedAcrossCRUD(t *testing.T) {
	ctx := context.Background()

	var mu sync.Mutex
	stored := map[string]any{}
	var lastPutConfig map[string]any

	maskConfig := func(cfg map[string]any) map[string]any {
		out := make(map[string]any, len(cfg))
		for k, v := range cfg {
			switch k {
			case "webhook_url", "url", "signing_secret", "webhook_secret":
				if v != nil && fmt.Sprintf("%v", v) != "" {
					out[k] = "******"
				}
			default:
				out[k] = v
			}
		}
		return out
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")

		render := func() []byte {
			resp := map[string]any{
				"id":              7,
				"name":            stored["name"],
				"channel_type":    stored["channel_type"],
				"is_active":       stored["is_active"],
				"organization_id": stored["organization_id"],
				"config":          maskConfig(stored["config"].(map[string]any)),
			}
			b, _ := json.Marshal(resp)
			return b
		}

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/notification-channels/":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			cfg := body["config"].(map[string]any)
			if body["channel_type"] == "webhook" {
				if _, ok := cfg["signing_secret"]; !ok {
					cfg["signing_secret"] = "server-generated-secret"
				}
			}
			stored = body
			stored["config"] = cfg
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(render())
		case r.Method == http.MethodGet && r.URL.Path == "/api/notification-channels/7":
			_, _ = w.Write(render())
		case r.Method == http.MethodPut && r.URL.Path == "/api/notification-channels/7":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if n, ok := body["name"]; ok {
				stored["name"] = n
			}
			if a, ok := body["is_active"]; ok {
				stored["is_active"] = a
			}
			if rawCfg, ok := body["config"].(map[string]any); ok {
				lastPutConfig = make(map[string]any, len(rawCfg))
				for k, v := range rawCfg {
					lastPutConfig[k] = v
				}
				// Mimic backend _unmask_config
				prevCfg := stored["config"].(map[string]any)
				nextCfg := make(map[string]any, len(rawCfg))
				for k, v := range rawCfg {
					if v == "******" {
						if prev, ok := prevCfg[k]; ok {
							nextCfg[k] = prev
							continue
						}
						w.WriteHeader(http.StatusBadRequest)
						_, _ = w.Write([]byte(`{"detail":"invalid mask"}`))
						return
					}
					nextCfg[k] = v
				}
				stored["config"] = nextCfg
			}
			_, _ = w.Write(render())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	res := newConfiguredResource(t, srv.URL)
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	// 1. Create webhook with url + webhook_secret; server auto-generates signing_secret.
	initCfg, _ := types.MapValueFrom(ctx, types.StringType, map[string]string{
		"url":            "https://hooks.example.com/events",
		"webhook_secret": "user-secret-1",
	})
	plan := makePlanModel(ctx, t, res, nc.NotificationChannelModel{
		ID:             types.Int64Unknown(),
		Name:           types.StringValue("Ops Webhook"),
		ChannelType:    types.StringValue("webhook"),
		Config:         initCfg,
		IsActive:       types.BoolValue(true),
		OrganizationID: types.Int64Value(1),
	})
	createResp := resource.CreateResponse{
		State: tfsdk.State{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
		},
	}
	res.Create(ctx, resource.CreateRequest{Plan: plan}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create diagnostics: %v", createResp.Diagnostics)
	}

	var created nc.NotificationChannelModel
	createResp.State.Get(ctx, &created)
	gotCfg := map[string]string{}
	created.Config.ElementsAs(ctx, &gotCfg, false)
	if gotCfg["url"] != "https://hooks.example.com/events" || gotCfg["webhook_secret"] != "user-secret-1" {
		t.Fatalf("Create state lost secrets: %#v", gotCfg)
	}
	if _, leaked := gotCfg["signing_secret"]; leaked {
		t.Fatalf("Create state should omit unmanaged server-generated signing_secret: %#v", gotCfg)
	}

	// 2. Read preserves non-masked secrets and still omits unmanaged signing_secret.
	readResp := resource.ReadResponse{State: createResp.State}
	res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read diagnostics: %v", readResp.Diagnostics)
	}
	var afterRead nc.NotificationChannelModel
	readResp.State.Get(ctx, &afterRead)
	readCfg := map[string]string{}
	afterRead.Config.ElementsAs(ctx, &readCfg, false)
	if readCfg["url"] != "https://hooks.example.com/events" || readCfg["webhook_secret"] != "user-secret-1" {
		t.Fatalf("Read state lost secrets: %#v", readCfg)
	}
	if _, leaked := readCfg["signing_secret"]; leaked {
		t.Fatalf("Read state should omit unmanaged signing_secret: %#v", readCfg)
	}

	// 3. Update removes optional webhook_secret intentionally while renaming channel.
	//    Server-generated signing_secret must be preserved via "******", while
	//    removed webhook_secret must NOT be re-sent.
	updCfg, _ := types.MapValueFrom(ctx, types.StringType, map[string]string{
		"url": "https://hooks.example.com/events",
	})
	updPlan := makePlanModel(ctx, t, res, nc.NotificationChannelModel{
		ID:             types.Int64Value(7),
		Name:           types.StringValue("Ops Webhook Renamed"),
		ChannelType:    types.StringValue("webhook"),
		Config:         updCfg,
		IsActive:       types.BoolValue(true),
		OrganizationID: types.Int64Value(1),
	})
	updResp := resource.UpdateResponse{State: readResp.State}
	res.Update(ctx, resource.UpdateRequest{Plan: updPlan, State: readResp.State}, &updResp)
	if updResp.Diagnostics.HasError() {
		t.Fatalf("Update diagnostics: %v", updResp.Diagnostics)
	}

	mu.Lock()
	putSnap := lastPutConfig
	storedCfg := stored["config"].(map[string]any)
	mu.Unlock()

	if putSnap["signing_secret"] != "******" {
		t.Fatalf("Update PUT should preserve unmanaged server signing_secret via mask, got: %#v", putSnap)
	}
	if _, sentRemoved := putSnap["webhook_secret"]; sentRemoved {
		t.Fatalf("Update PUT should NOT resend intentionally removed webhook_secret, got: %#v", putSnap)
	}
	if storedCfg["signing_secret"] != "server-generated-secret" {
		t.Fatalf("backend signing_secret was wiped: %#v", storedCfg)
	}
	if _, stillThere := storedCfg["webhook_secret"]; stillThere {
		t.Fatalf("removed webhook_secret should not remain in backend: %#v", storedCfg)
	}

	// 4. Fresh ImportState Read (null config) surfaces server keys including "******".
	//    Then Update from that imported state omitting optional webhook_secret MUST
	//    drop webhook_secret while still preserving server-generated signing_secret.
	mu.Lock()
	stored["config"].(map[string]any)["webhook_secret"] = "imported-optional-secret"
	mu.Unlock()

	impState := makeRawModel(ctx, t, res, nc.NotificationChannelModel{
		ID:     types.Int64Value(7),
		Config: types.MapNull(types.StringType),
	})
	impReadResp := resource.ReadResponse{State: impState}
	res.Read(ctx, resource.ReadRequest{State: impState}, &impReadResp)
	if impReadResp.Diagnostics.HasError() {
		t.Fatalf("Import Read diagnostics: %v", impReadResp.Diagnostics)
	}
	var afterImp nc.NotificationChannelModel
	impReadResp.State.Get(ctx, &afterImp)
	impCfg := map[string]string{}
	afterImp.Config.ElementsAs(ctx, &impCfg, false)
	if impCfg["url"] != "******" || impCfg["webhook_secret"] != "******" {
		t.Fatalf("Import Read expected masked url and webhook_secret, got: %#v", impCfg)
	}

	postImpCfg, _ := types.MapValueFrom(ctx, types.StringType, map[string]string{
		"url": "https://hooks.example.com/events",
	})
	postImpPlan := makePlanModel(ctx, t, res, nc.NotificationChannelModel{
		ID:             types.Int64Value(7),
		Name:           types.StringValue("Ops Webhook Renamed"),
		ChannelType:    types.StringValue("webhook"),
		Config:         postImpCfg,
		IsActive:       types.BoolValue(true),
		OrganizationID: types.Int64Value(1),
	})
	postImpResp := resource.UpdateResponse{State: impReadResp.State}
	res.Update(ctx, resource.UpdateRequest{Plan: postImpPlan, State: impReadResp.State}, &postImpResp)
	if postImpResp.Diagnostics.HasError() {
		t.Fatalf("Post-import Update diagnostics: %v", postImpResp.Diagnostics)
	}

	mu.Lock()
	postImpPut := lastPutConfig
	postImpStored := stored["config"].(map[string]any)
	mu.Unlock()
	if _, leakedOpt := postImpPut["webhook_secret"]; leakedOpt {
		t.Fatalf("Post-import Update must NOT re-send omitted optional webhook_secret: %#v", postImpPut)
	}
	if postImpPut["signing_secret"] != "******" {
		t.Fatalf("Post-import Update must preserve server-generated signing_secret: %#v", postImpPut)
	}
	if _, stillOpt := postImpStored["webhook_secret"]; stillOpt {
		t.Fatalf("Omitted optional webhook_secret remained in backend after import+apply: %#v", postImpStored)
	}
	if postImpStored["signing_secret"] != "server-generated-secret" {
		t.Fatalf("Server-generated signing_secret was lost after import+apply: %#v", postImpStored)
	}
}

// TestSlackAndWebhookNotificationChannelTerraformCLI runs real Terraform Core
// against a stateful fake API that masks webhook_url / url / signing_secret as
// "******", proving:
//  1. `apply` creates Slack + webhook + email channels with ZERO inconsistent result errors.
//  2. Immediate `plan -detailed-exitcode` exits 0 (zero diff).
//  3. In-place `apply` updating Slack name/webhook_url succeeds cleanly and converges to exit 0.
//  4. `import` + `apply` of an existing Slack channel succeeds cleanly and converges to exit 0.
func TestSlackAndWebhookNotificationChannelTerraformCLI(t *testing.T) {
	tfBin, err := exec.LookPath("terraform")
	if err != nil {
		tfBin, err = exec.LookPath("tofu")
		if err != nil {
			t.Skip("neither terraform nor tofu CLI found in PATH")
		}
	}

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

	var mu sync.Mutex
	nextID := 10
	channels := map[int]map[string]any{
		99: {
			"id":              99,
			"name":            "Imported Slack",
			"channel_type":    "slack",
			"is_active":       true,
			"organization_id": 1,
			"config":          map[string]any{"webhook_url": "https://hooks.slack.com/services/T/B/EXISTING"},
		},
		100: {
			"id":              100,
			"name":            "Imported Webhook",
			"channel_type":    "webhook",
			"is_active":       true,
			"organization_id": 1,
			"config": map[string]any{
				"url":            "https://hooks.example.com/imported",
				"webhook_secret": "old-optional-secret",
				"signing_secret": "server-auto-signing-secret",
			},
		},
	}

	maskConfig := func(cfg map[string]any) map[string]any {
		out := make(map[string]any, len(cfg))
		for k, v := range cfg {
			if k == "webhook_url" || k == "url" || k == "signing_secret" || k == "webhook_secret" {
				out[k] = "******"
			} else {
				out[k] = v
			}
		}
		return out
	}

	renderChannel := func(ch map[string]any) []byte {
		copyMap := map[string]any{
			"id":              ch["id"],
			"name":            ch["name"],
			"channel_type":    ch["channel_type"],
			"is_active":       ch["is_active"],
			"organization_id": ch["organization_id"],
			"config":          maskConfig(ch["config"].(map[string]any)),
		}
		b, _ := json.Marshal(copyMap)
		return b
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")

		if r.Method == http.MethodPost && r.URL.Path == "/api/notification-channels/" {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := nextID
			nextID++
			cfg := body["config"].(map[string]any)
			if body["channel_type"] == "webhook" {
				if _, ok := cfg["signing_secret"]; !ok {
					cfg["signing_secret"] = "auto-signing-secret"
				}
			}
			body["id"] = id
			body["config"] = cfg
			channels[id] = body
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(renderChannel(body))
			return
		}

		if strings.HasPrefix(r.URL.Path, "/api/notification-channels/") {
			var id int
			if _, err := fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/api/notification-channels/"), "%d", &id); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			ch, ok := channels[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"detail":"not found"}`))
				return
			}
			switch r.Method {
			case http.MethodGet:
				_, _ = w.Write(renderChannel(ch))
			case http.MethodPut:
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				if n, ok := body["name"]; ok {
					ch["name"] = n
				}
				if a, ok := body["is_active"]; ok {
					ch["is_active"] = a
				}
				if rawCfg, ok := body["config"].(map[string]any); ok {
					prevCfg := ch["config"].(map[string]any)
					nextCfg := make(map[string]any, len(rawCfg))
					for k, v := range rawCfg {
						if v == "******" {
							nextCfg[k] = prevCfg[k]
						} else {
							nextCfg[k] = v
						}
					}
					ch["config"] = nextCfg
				}
				_, _ = w.Write(renderChannel(ch))
			case http.MethodDelete:
				delete(channels, id)
				w.WriteHeader(http.StatusNoContent)
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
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

	writeTF := func(slackName, slackURL string, includeImport bool) {
		imp := ""
		if includeImport {
			imp = `
import {
  to = systeam_notification_channel.imported_slack
  id = "99"
}

resource "systeam_notification_channel" "imported_slack" {
  name            = "Imported Slack"
  channel_type    = "slack"
  organization_id = 1
  config = {
    webhook_url = "https://hooks.slack.com/services/T/B/EXISTING"
  }
}

import {
  to = systeam_notification_channel.imported_webhook
  id = "100"
}

resource "systeam_notification_channel" "imported_webhook" {
  name            = "Imported Webhook"
  channel_type    = "webhook"
  organization_id = 1
  config = {
    url = "https://hooks.example.com/imported"
  }
}
`
		}
		tf := fmt.Sprintf(`terraform {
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

resource "systeam_notification_channel" "slack" {
  name            = %q
  channel_type    = "slack"
  organization_id = 1
  config = {
    webhook_url = %q
  }
}

resource "systeam_notification_channel" "webhook" {
  name            = "Ops Webhook"
  channel_type    = "webhook"
  organization_id = 1
  config = {
    url = "https://hooks.example.com/notify"
  }
}

resource "systeam_notification_channel" "email" {
  name            = "Ops Email"
  channel_type    = "email"
  organization_id = 1
  config = {
    recipients = "ops@example.com,oncall@example.com"
  }
}
%s`, srv.URL, slackName, slackURL, imp)
		if err := os.WriteFile(filepath.Join(workDir, "main.tf"), []byte(tf), 0o600); err != nil {
			t.Fatalf("write main.tf: %v", err)
		}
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

	// Step 1: Create Slack + webhook + email -> must succeed without inconsistent result.
	writeTF("Ops Slack", "https://hooks.slack.com/services/T/B/ONE", false)
	if out, err := runTF("apply", "-auto-approve", "-no-color"); err != nil {
		t.Fatalf("initial apply failed: %v\n%s", err, out)
	}

	// Step 2: Immediate plan must show zero diff (exit code 0).
	if out, err := runTF("plan", "-detailed-exitcode", "-no-color"); err != nil {
		t.Fatalf("expected zero-diff plan after create, got %v\n%s", err, out)
	}

	// Step 3: Update Slack name + webhook_url -> must succeed cleanly and converge to zero diff.
	writeTF("Ops Slack Updated", "https://hooks.slack.com/services/T/B/TWO", false)
	if out, err := runTF("apply", "-auto-approve", "-no-color"); err != nil {
		t.Fatalf("update apply failed: %v\n%s", err, out)
	}
	if out, err := runTF("plan", "-detailed-exitcode", "-no-color"); err != nil {
		t.Fatalf("expected zero-diff plan after update, got %v\n%s", err, out)
	}

	// Step 4: Import existing Slack (id=99) and webhook (id=100, omitting optional
	// webhook_secret from HCL) via import blocks + apply -> optional webhook_secret
	// must be removed, server signing_secret preserved, and plan converges to exit 0.
	writeTF("Ops Slack Updated", "https://hooks.slack.com/services/T/B/TWO", true)
	if out, err := runTF("apply", "-auto-approve", "-no-color"); err != nil {
		t.Fatalf("import apply failed: %v\n%s", err, out)
	}
	mu.Lock()
	impWhCfg := channels[100]["config"].(map[string]any)
	mu.Unlock()
	if _, stillHasOpt := impWhCfg["webhook_secret"]; stillHasOpt {
		t.Fatalf("expected optional webhook_secret to be removed after import+apply, got: %#v", impWhCfg)
	}
	if impWhCfg["signing_secret"] != "server-auto-signing-secret" {
		t.Fatalf("expected server signing_secret preserved after import+apply, got: %#v", impWhCfg)
	}
	if out, err := runTF("plan", "-detailed-exitcode", "-no-color"); err != nil {
		t.Fatalf("expected zero-diff plan after import+apply, got %v\n%s", err, out)
	}
}
