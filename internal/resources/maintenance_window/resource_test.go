package maintenance_window

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/systeampl/syschecks-go/models"
)

func TestMapKeepsConfiguredTimeWhenSameInstant(t *testing.T) {
	state := MaintenanceWindowModel{
		StartTime: types.StringValue("2026-03-15T03:00:00+01:00"),
		EndTime:   types.StringValue("2026-03-15T04:00:00"),
	}
	mw := &models.MaintenanceWindowResponse{StartTime: "2026-03-15T02:00:00Z", EndTime: "2026-03-15T04:00:00Z"}

	mapMaintenanceWindowToState(mw, &state)

	if got := state.StartTime.ValueString(); got != "2026-03-15T03:00:00+01:00" {
		t.Errorf("start_time: same instant must keep the configured string, got %q", got)
	}
	if got := state.EndTime.ValueString(); got != "2026-03-15T04:00:00" {
		t.Errorf("end_time: naive value means UTC and must keep the configured string, got %q", got)
	}
}

func TestMapTakesAPITimeWhenInstantDiffers(t *testing.T) {
	state := MaintenanceWindowModel{
		StartTime: types.StringValue("2026-03-15T02:00:00Z"),
		EndTime:   types.StringNull(),
	}
	mw := &models.MaintenanceWindowResponse{StartTime: "2026-03-15T05:00:00Z", EndTime: "2026-03-15T06:00:00Z"}

	mapMaintenanceWindowToState(mw, &state)

	if got := state.StartTime.ValueString(); got != "2026-03-15T05:00:00Z" {
		t.Errorf("start_time: drift must surface, got %q", got)
	}
	if got := state.EndTime.ValueString(); got != "2026-03-15T06:00:00Z" {
		t.Errorf("end_time: null prior takes the API value, got %q", got)
	}
}
