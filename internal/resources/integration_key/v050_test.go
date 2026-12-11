package integration_key

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	syschecks "github.com/systeampl/syschecks-go"
	"github.com/systeampl/syschecks-go/models"
)

func TestAlertTimeoutAttributeIsUpdatableInPlace(t *testing.T) {
	r := NewResource()
	var sresp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &sresp)

	attr, ok := sresp.Schema.Attributes["alert_timeout_seconds"].(schema.Int64Attribute)
	if !ok {
		t.Fatalf("alert_timeout_seconds not an Int64Attribute")
	}
	if !attr.Optional || len(attr.PlanModifiers) != 0 {
		t.Fatalf("alert_timeout_seconds must be Optional with no RequiresReplace modifier")
	}
}

func TestIntegrationKeyPatchUpdatesAlertTimeoutWithoutRotatingToken(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":42,"name":"prom","token_prefix":"sc_live_","escalation_policy_id":7,"is_active":true,"grouping_type":"none","grouping_window_seconds":300,"alert_timeout_seconds":3600}`))
	}))
	defer srv.Close()

	c, err := syschecks.New(srv.URL, "pat_test")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	timeout := 3600
	raw, err := c.IntegrationKeys.UpdateIntegrationKey(context.Background(), 93, 42, models.IntegrationKeyUpdate{
		AlertTimeoutSeconds: &timeout,
	})
	if err != nil {
		t.Fatalf("UpdateIntegrationKey: %v", err)
	}
	if gotMethod != http.MethodPatch || gotPath != "/api/organizations/93/integration-keys/42" {
		t.Fatalf("got %s %s, want PATCH /api/organizations/93/integration-keys/42", gotMethod, gotPath)
	}
	if gotBody["alert_timeout_seconds"] != float64(3600) {
		t.Fatalf("body = %v", gotBody)
	}

	var decoded rawKey
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	state := IntegrationKeyModel{Token: types.StringValue("secret-token-preserved")}
	mapKeyToState(&decoded, &state)
	if state.AlertTimeoutSeconds.ValueInt64() != 3600 {
		t.Fatalf("alert_timeout_seconds = %v, want 3600", state.AlertTimeoutSeconds)
	}
	if state.Token.ValueString() != "secret-token-preserved" {
		t.Fatalf("secret token must be preserved across in-place update")
	}
}
