package oncall_schedule

import (
	"testing"

	"github.com/systeampl/syschecks-go/models"
)

func TestSchedulePendingParticipantNilUserIdAndRotationFields(t *testing.T) {
	uid := 10
	pendingID := 77
	rotStart := "2026-12-01T09:00:00Z"
	rotEnd := "2027-01-01T09:00:00Z"
	rotLen := 2
	rotUnit := "week"
	parts := []models.OncallScheduleParticipantResponse{
		{Id: 1, Position: 0, UserId: &uid},
		{Id: 2, Position: 1, UserId: nil, PendingMembershipId: &pendingID},
	}

	sched := &models.OncallScheduleResponse{
		Id:             5,
		Name:           "primary",
		OrganizationId: 93,
		Timezone:       "UTC",
		RotationType:   "WEEKLY",
		RotationStart:  &rotStart,
		RotationEnd:    &rotEnd,
		RotationLength: &rotLen,
		RotationUnit:   &rotUnit,
		IsActive:       true,
		Participants:   &parts,
	}

	var state OnCallScheduleModel
	mapScheduleToState(sched, &state)

	if state.RotationStart.ValueString() != rotStart || state.RotationEnd.ValueString() != rotEnd {
		t.Fatalf("rotation start/end mismatch: %v / %v", state.RotationStart, state.RotationEnd)
	}
	if state.RotationLength.ValueInt64() != 2 || state.RotationUnit.ValueString() != "week" {
		t.Fatalf("rotation length/unit mismatch: %v / %v", state.RotationLength, state.RotationUnit)
	}
	if len(state.Participants) != 2 {
		t.Fatalf("expected 2 participants, got %d", len(state.Participants))
	}
	if state.Participants[0].UserID.ValueInt64() != 10 || !state.Participants[0].PendingMembershipID.IsNull() {
		t.Fatalf("participant[0] mismatch: %+v", state.Participants[0])
	}
	if !state.Participants[1].UserID.IsNull() || state.Participants[1].PendingMembershipID.ValueInt64() != 77 {
		t.Fatalf("participant[1] pending invitee mismatch: %+v", state.Participants[1])
	}
}
