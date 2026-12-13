package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	syschecks "github.com/systeampl/syschecks-go"
	"github.com/systeampl/syschecks-go/models"
	"github.com/systeampl/terraform-provider-systeam/internal/sdkutil"
)

func TestGeoMonitoringUnsetHasNoClientDefault(t *testing.T) {
	r := NewResource()
	var sresp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &sresp)

	attr, ok := sresp.Schema.Attributes["geo_monitoring_enabled"].(schema.BoolAttribute)
	if !ok {
		t.Fatalf("geo_monitoring_enabled not a BoolAttribute")
	}
	if attr.Default != nil {
		t.Fatalf("geo_monitoring_enabled must have no client-side default (got %v); server applies per-type default", attr.Default)
	}
	if !attr.Optional || !attr.Computed {
		t.Fatalf("geo_monitoring_enabled must be Optional+Computed")
	}
	if len(attr.PlanModifiers) == 0 {
		t.Fatalf("geo_monitoring_enabled must set UseStateForUnknown to preserve existing v0.4.1 state without diff")
	}
	if sdkutil.BoolPtr(types.BoolNull()) != nil || sdkutil.BoolPtr(types.BoolUnknown()) != nil {
		t.Fatalf("unset geo_monitoring_enabled must serialize as nil (omitted)")
	}
}

func TestV050CheckFieldsRoundTrip(t *testing.T) {
	ctx := context.Background()
	botOn := true
	botInt := 1800
	flapOn := true
	flapThresh := 3
	flapWin := 15
	psOn := true
	psInt := 7200
	psScore := 85
	psLoad := 2500
	psSize := 1024
	dnsChange := true
	dnsChannels := "12,13"
	dnssec := true
	geoExcl := []int{4, 9}
	psExcl := []int{2}

	resp := &models.CheckResponse{
		Id:                         101,
		Name:                       "v050-full",
		BotUaComparisonEnabled:     &botOn,
		BotUaInterval:              &botInt,
		FlapDetectionEnabled:       &flapOn,
		FlapThreshold:              &flapThresh,
		FlapWindowMinutes:          &flapWin,
		PagespeedEnabled:           &psOn,
		PagespeedInterval:          &psInt,
		PagespeedBudgetScore:       &psScore,
		PagespeedBudgetLoadMs:      &psLoad,
		PagespeedBudgetSizeKb:      &psSize,
		DnsChangeDetectionEnabled:  &dnsChange,
		DnsChangeAlertChannelIds:   &dnsChannels,
		DnsDnssecEnabled:           &dnssec,
		GeoExcludedLocations:       &geoExcl,
		PagespeedExcludedLocations: &psExcl,
	}

	state := &CheckModel{
		OwnerUserID: types.Int64Value(42),
	}
	diags := mapCheckToState(ctx, resp, state)
	if diags.HasError() {
		t.Fatalf("mapCheckToState errors: %v", diags)
	}
	if !state.BotUAComparisonEnabled.ValueBool() || state.BotUAInterval.ValueInt64() != 1800 {
		t.Fatalf("bot_ua mismatch: %v / %v", state.BotUAComparisonEnabled, state.BotUAInterval)
	}
	if !state.FlapDetectionEnabled.ValueBool() || state.FlapThreshold.ValueInt64() != 3 || state.FlapWindowMinutes.ValueInt64() != 15 {
		t.Fatalf("flap mismatch: %v / %v / %v", state.FlapDetectionEnabled, state.FlapThreshold, state.FlapWindowMinutes)
	}
	if !state.PagespeedEnabled.ValueBool() || state.PagespeedInterval.ValueInt64() != 7200 ||
		state.PagespeedBudgetScore.ValueInt64() != 85 || state.PagespeedBudgetLoadMs.ValueInt64() != 2500 ||
		state.PagespeedBudgetSizeKb.ValueInt64() != 1024 {
		t.Fatalf("pagespeed mismatch: %+v", state)
	}
	if !state.DNSChangeDetection.ValueBool() || state.DNSChangeAlertChannelIDs.ValueString() != "12,13" || !state.DNSDNSSECEnabled.ValueBool() {
		t.Fatalf("dns fields mismatch: %v / %v / %v", state.DNSChangeDetection, state.DNSChangeAlertChannelIDs, state.DNSDNSSECEnabled)
	}
	if state.OwnerUserID.ValueInt64() != 42 {
		t.Fatalf("owner_user_id should be preserved from plan/state, got %v", state.OwnerUserID)
	}
	var gotGeo, gotPS []int64
	_ = state.GeoExcludedLocations.ElementsAs(ctx, &gotGeo, false)
	_ = state.PagespeedExcludedLocations.ElementsAs(ctx, &gotPS, false)
	if len(gotGeo) != 2 || gotGeo[0] != 4 || gotGeo[1] != 9 {
		t.Fatalf("geo_excluded_locations = %v, want [4 9]", gotGeo)
	}
	if len(gotPS) != 1 || gotPS[0] != 2 {
		t.Fatalf("pagespeed_excluded_locations = %v, want [2]", gotPS)
	}
}

func TestGeoMonitoringOmittedOnWireWhenUnset(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":7,"name":"wire-test","type":"uptime","geo_monitoring_enabled":true,"created_at":"2026-12-11T10:00:00Z"}`))
	}))
	defer srv.Close()

	c, err := syschecks.New(srv.URL, "pat_test")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	_, err = c.Checks.CreateNewCheck(context.Background(), models.CheckCreate{
		Name:                 "wire-test",
		ProjectId:            93,
		GeoMonitoringEnabled: sdkutil.BoolPtr(types.BoolUnknown()),
	})
	if err != nil {
		t.Fatalf("CreateNewCheck: %v", err)
	}
	if _, present := body["geo_monitoring_enabled"]; present {
		t.Fatalf("unset geo_monitoring_enabled must not be sent on wire, got body=%v", body)
	}
}

func makeDNSCreatePlan(t *testing.T, s schema.Schema) tfsdk.Plan {
	t.Helper()
	ctx := context.Background()
	model := CheckModel{
		ID:                         types.Int64Unknown(),
		Name:                       types.StringValue("dns-rollback-test"),
		ProjectID:                  types.Int64Value(93),
		Type:                       types.StringValue("dns"),
		URL:                        types.StringValue("example.com"),
		DNSChangeDetection:         types.BoolValue(true),
		DNSChangeAlertChannelIDs:   types.StringValue("12"),
		DNSDNSSECEnabled:           types.BoolValue(true),
		ExpectedStatusCodes:        types.ListNull(types.Int64Type),
		DNSExpectedIPs:             types.ListNull(types.StringType),
		AssignedAgentIDs:           types.ListNull(types.Int64Type),
		GeoExcludedLocations:       types.ListNull(types.Int64Type),
		PagespeedExcludedLocations: types.ListNull(types.Int64Type),
		ContentIgnorePatterns:      types.ListNull(types.StringType),
		HTTPHeaders:                jsontypes.NewNormalizedNull(),
		HTTPFormLoginData:          jsontypes.NewNormalizedNull(),
		APIScenarioSteps:           jsontypes.NewNormalizedNull(),
		APIScenarioSecrets:         jsontypes.NewNormalizedNull(),
		OIDCConfig:                 jsontypes.NewNormalizedNull(),
		DNSRecordsConfig:           jsontypes.NewNormalizedNull(),
		CheckSourceCritical:        jsontypes.NewNormalizedNull(),
		ResponseAssertions:         jsontypes.NewNormalizedNull(),
	}
	plan := tfsdk.Plan{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
	}
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatalf("plan.Set failed: %v", diags)
	}
	return plan
}

func TestCreatePostCreateDNSPatchFailureRollsBackCheck(t *testing.T) {
	ctx := context.Background()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/checks/":
			_, _ = w.Write([]byte(`{"id":77,"uuid":"u-77","name":"dns-rollback-test","project_id":93,"type":"dns","url":"example.com","dns_change_detection_enabled":false,"dns_dnssec_enabled":false}`))
		case (r.Method == http.MethodPut || r.Method == http.MethodPatch) && r.URL.Path == "/api/checks/77":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"detail":"dns patch boom"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/checks/77":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"message":"deleted"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := syschecks.New(srv.URL, "pat_test")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	res := &checkResource{sdk: c}
	var sresp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &sresp)

	resp := resource.CreateResponse{
		State: tfsdk.State{
			Schema: sresp.Schema,
			Raw:    tftypes.NewValue(sresp.Schema.Type().TerraformType(ctx), nil),
		},
	}
	res.Create(ctx, resource.CreateRequest{Plan: makeDNSCreatePlan(t, sresp.Schema)}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatalf("expected error diagnostic on post-create DNS PATCH failure")
	}
	if !resp.State.Raw.IsNull() {
		t.Fatalf("state must remain null when rollback delete succeeds, got: %v", resp.State.Raw)
	}
	if len(calls) != 3 || calls[2] != "DELETE /api/checks/77" {
		t.Fatalf("expected POST -> UPDATE -> DELETE rollback sequence, got %v", calls)
	}
	diagText := resp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(diagText, "77") || !strings.Contains(diagText, "rolled back") {
		t.Fatalf("expected rollback message mentioning check 77, got: %q", diagText)
	}
}

func TestCreatePostCreateDNSPatchFailureRollbackFailsSavesPartialState(t *testing.T) {
	ctx := context.Background()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/checks/":
			_, _ = w.Write([]byte(`{"id":88,"uuid":"u-88","name":"dns-rollback-test","project_id":93,"type":"dns","url":"example.com","dns_change_detection_enabled":false,"dns_dnssec_enabled":false}`))
		case (r.Method == http.MethodPut || r.Method == http.MethodPatch) && r.URL.Path == "/api/checks/88":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"detail":"dns patch boom"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/checks/88":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"detail":"delete unavailable"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := syschecks.New(srv.URL, "pat_test")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	res := &checkResource{sdk: c}
	var sresp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &sresp)

	resp := resource.CreateResponse{
		State: tfsdk.State{
			Schema: sresp.Schema,
			Raw:    tftypes.NewValue(sresp.Schema.Type().TerraformType(ctx), nil),
		},
	}
	res.Create(ctx, resource.CreateRequest{Plan: makeDNSCreatePlan(t, sresp.Schema)}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatalf("expected error diagnostic when both PATCH and rollback DELETE fail")
	}
	if resp.State.Raw.IsNull() {
		t.Fatalf("partial state must be persisted when rollback DELETE fails so Terraform tracks check 88")
	}
	var saved CheckModel
	if diags := resp.State.Get(ctx, &saved); diags.HasError() {
		t.Fatalf("State.Get failed: %v", diags)
	}
	if saved.ID.ValueInt64() != 88 {
		t.Fatalf("saved state ID = %v, want 88", saved.ID)
	}
	if saved.DNSChangeDetection.ValueBool() {
		t.Fatalf("saved state must reflect server-side dns_change_detection_enabled=false so next apply reconciles")
	}
	if len(calls) != 3 || calls[2] != "DELETE /api/checks/88" {
		t.Fatalf("expected POST -> UPDATE -> DELETE attempt sequence, got %v", calls)
	}
	diagText := resp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(diagText, "88") ||
		!strings.Contains(diagText, "tainted") ||
		!strings.Contains(diagText, "terraform untaint <resource_address>") ||
		!strings.Contains(diagText, "terraform destroy -target=<resource_address>") ||
		!strings.Contains(diagText, "tofu destroy -target=<resource_address>") ||
		strings.Contains(diagText, "'terraform destroy'") {
		t.Fatalf("expected diagnostic with check ID 88, taint warning, untaint recovery, and target-scoped destroy commands, got: %q", diagText)
	}
}

func TestCheckCreateSendsEscalationPolicyID(t *testing.T) {
	ctx := context.Background()
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/checks/" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":99,"name":"esc-create-test","type":"uptime","project_id":93,"url":"https://example.com","is_active":true,"escalation_policy_id":1021,"created_at":"2026-12-12T00:00:00Z","updated_at":"2026-12-12T00:00:00Z","uuid":"u99"}`))
	}))
	defer srv.Close()

	c, err := syschecks.New(srv.URL, "pat_test")
	if err != nil {
		t.Fatalf("syschecks.New: %v", err)
	}
	res := &checkResource{sdk: c}
	var sresp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &sresp)

	model := CheckModel{
		ID:                         types.Int64Unknown(),
		Name:                       types.StringValue("esc-create-test"),
		ProjectID:                  types.Int64Value(93),
		Type:                       types.StringValue("uptime"),
		URL:                        types.StringValue("https://example.com"),
		IsActive:                   types.BoolValue(true),
		EscalationPolicyID:         types.Int64Value(1021),
		ExpectedStatusCodes:        types.ListNull(types.Int64Type),
		DNSExpectedIPs:             types.ListNull(types.StringType),
		AssignedAgentIDs:           types.ListNull(types.Int64Type),
		GeoExcludedLocations:       types.ListNull(types.Int64Type),
		PagespeedExcludedLocations: types.ListNull(types.Int64Type),
		ContentIgnorePatterns:      types.ListNull(types.StringType),
		HTTPHeaders:                jsontypes.NewNormalizedNull(),
		HTTPFormLoginData:          jsontypes.NewNormalizedNull(),
		APIScenarioSteps:           jsontypes.NewNormalizedNull(),
		APIScenarioSecrets:         jsontypes.NewNormalizedNull(),
		OIDCConfig:                 jsontypes.NewNormalizedNull(),
		DNSRecordsConfig:           jsontypes.NewNormalizedNull(),
		CheckSourceCritical:        jsontypes.NewNormalizedNull(),
		ResponseAssertions:         jsontypes.NewNormalizedNull(),
	}
	plan := tfsdk.Plan{
		Schema: sresp.Schema,
		Raw:    tftypes.NewValue(sresp.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := plan.Set(ctx, &model); diags.HasError() {
		t.Fatalf("plan.Set: %v", diags)
	}

	resp := resource.CreateResponse{
		State: tfsdk.State{
			Schema: sresp.Schema,
			Raw:    tftypes.NewValue(sresp.Schema.Type().TerraformType(ctx), nil),
		},
	}
	res.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Create failed: %v", resp.Diagnostics)
	}
	if gotBody["escalation_policy_id"] != float64(1021) {
		t.Fatalf("POST /api/checks/ escalation_policy_id = %#v, want 1021", gotBody["escalation_policy_id"])
	}
	var saved CheckModel
	if diags := resp.State.Get(ctx, &saved); diags.HasError() {
		t.Fatalf("State.Get: %v", diags)
	}
	if saved.EscalationPolicyID.ValueInt64() != 1021 {
		t.Fatalf("saved EscalationPolicyID = %v, want 1021", saved.EscalationPolicyID)
	}
}

func TestHTTPHeadersSchemaIsWriteOnly(t *testing.T) {
	var sresp resource.SchemaResponse
	NewResource().Schema(context.Background(), resource.SchemaRequest{}, &sresp)
	attr, ok := sresp.Schema.Attributes["http_headers"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("http_headers not a StringAttribute")
	}
	if !attr.Optional || attr.Computed || !attr.Sensitive {
		t.Fatalf("http_headers must be Optional+Sensitive and not Computed, got optional=%v computed=%v sensitive=%v", attr.Optional, attr.Computed, attr.Sensitive)
	}
	if !strings.Contains(attr.Description, "Write-only") {
		t.Fatalf("http_headers description must say write-only, got %q", attr.Description)
	}
}

func headerModel(id int64, headers jsontypes.Normalized) CheckModel {
	return CheckModel{
		ID:                         types.Int64Value(id),
		Name:                       types.StringValue("headers-test"),
		ProjectID:                  types.Int64Value(93),
		Type:                       types.StringValue("uptime"),
		URL:                        types.StringValue("https://example.com"),
		IsActive:                   types.BoolValue(true),
		ExpectedStatusCodes:        types.ListNull(types.Int64Type),
		DNSExpectedIPs:             types.ListNull(types.StringType),
		AssignedAgentIDs:           types.ListNull(types.Int64Type),
		GeoExcludedLocations:       types.ListNull(types.Int64Type),
		PagespeedExcludedLocations: types.ListNull(types.Int64Type),
		ContentIgnorePatterns:      types.ListNull(types.StringType),
		HTTPHeaders:                headers,
		HTTPFormLoginData:          jsontypes.NewNormalizedNull(),
		APIScenarioSteps:           jsontypes.NewNormalizedNull(),
		APIScenarioSecrets:         jsontypes.NewNormalizedNull(),
		OIDCConfig:                 jsontypes.NewNormalizedNull(),
		DNSRecordsConfig:           jsontypes.NewNormalizedNull(),
		CheckSourceCritical:        jsontypes.NewNormalizedNull(),
		ResponseAssertions:         jsontypes.NewNormalizedNull(),
	}
}

func headerJSON(t *testing.T, n jsontypes.Normalized) map[string]interface{} {
	t.Helper()
	if n.IsNull() || n.IsUnknown() {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(n.ValueString()), &m); err != nil {
		t.Fatalf("unmarshal %q: %v", n.ValueString(), err)
	}
	return m
}

func TestHTTPHeadersNotRefreshedFromAPI(t *testing.T) {
	ctx := context.Background()
	norm := jsontypes.NewNormalizedValue
	masked := func(names ...string) *map[string]interface{} {
		m := map[string]interface{}{}
		for _, n := range names {
			m[n] = headerValueMask
		}
		return &m
	}
	cases := []struct {
		name  string
		prior jsontypes.Normalized
		api   *map[string]interface{}
		want  map[string]interface{} // nil = null
	}{
		{"same names keep prior values", norm(`{"X-Api-Key":"secret","Accept":"json"}`), masked("X-Api-Key", "Accept"), map[string]interface{}{"X-Api-Key": "secret", "Accept": "json"}},
		{"names match case-insensitively", norm(`{"x-api-key":"secret"}`), masked("X-Api-Key"), map[string]interface{}{"x-api-key": "secret"}},
		{"undecryptable values still match by name", norm(`{"X-Api-Key":"secret"}`), &map[string]interface{}{"X-Api-Key": nil}, map[string]interface{}{"X-Api-Key": "secret"}},
		{"header added outside terraform shows drift", norm(`{"X-Api-Key":"secret"}`), masked("X-Api-Key", "X-Extra"), map[string]interface{}{"X-Api-Key": headerValueMask, "X-Extra": headerValueMask}},
		{"header removed outside terraform shows drift", norm(`{"X-Api-Key":"secret","Accept":"json"}`), masked("Accept"), map[string]interface{}{"Accept": headerValueMask}},
		{"all headers removed outside terraform", norm(`{"X-Api-Key":"secret"}`), nil, nil},
		{"import gets names with masked values", jsontypes.NewNormalizedNull(), masked("X-Api-Key"), map[string]interface{}{"X-Api-Key": headerValueMask}},
		{"no headers stays null", jsontypes.NewNormalizedNull(), &map[string]interface{}{}, nil},
		{"empty object kept when api has none", norm(`{}`), nil, map[string]interface{}{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := headerModel(5, tc.prior)
			if d := mapCheckToState(ctx, &models.CheckResponse{Id: 5, Name: "h", HttpHeaders: tc.api}, &state); d.HasError() {
				t.Fatalf("mapCheckToState: %v", d)
			}
			got := headerJSON(t, state.HTTPHeaders)
			if tc.want == nil {
				if !state.HTTPHeaders.IsNull() {
					t.Fatalf("want null, got %s", state.HTTPHeaders.ValueString())
				}
				return
			}
			gb, _ := json.Marshal(got)
			wb, _ := json.Marshal(tc.want)
			if string(gb) != string(wb) {
				t.Fatalf("http_headers = %s, want %s", gb, wb)
			}
		})
	}
}

func runHeaderUpdate(t *testing.T, prior, planned jsontypes.Normalized, respHeaders string) (map[string]any, CheckModel) {
	t.Helper()
	ctx := context.Background()
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/checks/5" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":5,"name":"headers-test","type":"uptime","project_id":93,"url":"https://example.com","is_active":true,"http_headers":` + respHeaders + `,"created_at":"2026-12-14T00:00:00Z"}`))
	}))
	defer srv.Close()

	c, err := syschecks.New(srv.URL, "pat_test")
	if err != nil {
		t.Fatalf("syschecks.New: %v", err)
	}
	res := &checkResource{sdk: c}
	var sresp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &sresp)
	s := sresp.Schema
	nullRaw := tftypes.NewValue(s.Type().TerraformType(ctx), nil)

	plan := tfsdk.Plan{Schema: s, Raw: nullRaw}
	priorModel := headerModel(5, prior)
	planModel := headerModel(5, planned)
	if d := plan.Set(ctx, &planModel); d.HasError() {
		t.Fatalf("plan.Set: %v", d)
	}
	state := tfsdk.State{Schema: s, Raw: nullRaw}
	if d := state.Set(ctx, &priorModel); d.HasError() {
		t.Fatalf("state.Set: %v", d)
	}
	resp := resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: nullRaw}}
	res.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", resp.Diagnostics)
	}
	var saved CheckModel
	if d := resp.State.Get(ctx, &saved); d.HasError() {
		t.Fatalf("State.Get: %v", d)
	}
	return gotBody, saved
}

func TestHTTPHeadersUpdateSendsValuesAndKeepsThemInState(t *testing.T) {
	body, saved := runHeaderUpdate(t,
		jsontypes.NewNormalizedValue(`{"X-Api-Key":"old"}`),
		jsontypes.NewNormalizedValue(`{"X-Api-Key":"new"}`),
		`{"X-Api-Key":"********"}`)
	sent, _ := body["http_headers"].(map[string]any)
	if sent["X-Api-Key"] != "new" {
		t.Fatalf("PUT http_headers = %#v, want the configured value", body["http_headers"])
	}
	if got := headerJSON(t, saved.HTTPHeaders); got["X-Api-Key"] != "new" {
		t.Fatalf("state http_headers = %v, want the configured value, not the mask", got)
	}
}

func TestHTTPHeadersRemovedFromConfigClearsWithEmptyObject(t *testing.T) {
	body, saved := runHeaderUpdate(t,
		jsontypes.NewNormalizedValue(`{"X-Api-Key":"old"}`),
		jsontypes.NewNormalizedNull(),
		`{}`)
	raw, present := body["http_headers"]
	if !present {
		t.Fatalf("PUT must send http_headers={} to clear, got it omitted")
	}
	if m, ok := raw.(map[string]any); !ok || len(m) != 0 {
		t.Fatalf("PUT http_headers = %#v, want {}", raw)
	}
	if !saved.HTTPHeaders.IsNull() {
		t.Fatalf("state http_headers = %s, want null", saved.HTTPHeaders.ValueString())
	}
}

func TestHTTPHeadersNeverSetStaysOmitted(t *testing.T) {
	body, _ := runHeaderUpdate(t, jsontypes.NewNormalizedNull(), jsontypes.NewNormalizedNull(), `null`)
	if _, present := body["http_headers"]; present {
		t.Fatalf("PUT must omit http_headers when never set, got %#v", body["http_headers"])
	}
}
