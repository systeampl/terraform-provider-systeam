package check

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
