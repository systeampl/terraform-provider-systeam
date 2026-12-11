package playbook

import (
	"context"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

func TestPlaybookStrictConditionsAndWaitAction(t *testing.T) {
	if !slices.Contains(validActionTypes, "wait") {
		t.Fatalf("validActionTypes missing 'wait'")
	}

	r := NewResource()
	var sresp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &sresp)
	isActiveAttr, ok := sresp.Schema.Attributes["is_active"].(schema.BoolAttribute)
	if !ok || !isActiveAttr.Optional || !isActiveAttr.Computed {
		t.Fatalf("is_active must be Optional+Computed so create can honor is_active=false")
	}

	valid := jsontypes.NewNormalizedValue(`{"logic":"AND","conditions":[{"field":"severity","operator":"equals","value":"critical"}]}`)
	pc, diags := playbookConditionsFromNormalized(valid)
	if diags.HasError() || pc == nil {
		t.Fatalf("valid trigger_conditions failed: %v", diags)
	}
	if pc.Logic == nil || *pc.Logic != "AND" || pc.Conditions == nil || len(*pc.Conditions) != 1 {
		t.Fatalf("decoded PlaybookConditions = %+v", pc)
	}

	// Legacy unknown-key shape must fail fast with a clear diagnostic.
	legacy := jsontypes.NewNormalizedValue(`{"severity":"critical"}`)
	_, legacyDiags := playbookConditionsFromNormalized(legacy)
	if !legacyDiags.HasError() {
		t.Fatalf("expected error diagnostic for unknown key 'severity' in trigger_conditions")
	}
}
