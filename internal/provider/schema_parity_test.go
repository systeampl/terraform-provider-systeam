package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

type pinnedSpecMeta struct {
	BackendSourceSHA string            `json:"backend_source_sha"`
	CuratedSHA256    string            `json:"curated_sha256"`
	ContractSHA256   string            `json:"contract_sha256"`
	ProviderVersion  string            `json:"provider_version"`
	UpstreamDeps     map[string]string `json:"upstream_deps"`
}

type pinnedContract struct {
	SchemaVersion    int                         `json:"schema_version"`
	BackendSourceSHA string                      `json:"backend_source_sha"`
	CuratedSHA256    string                      `json:"curated_sha256"`
	Resources        map[string]contractResource `json:"resources"`
}

type contractResource struct {
	OpenAPISchemas []string `json:"openapi_schemas"`
	WriteFields    []string `json:"write_fields"`
}

// schemaFieldAliases maps OpenAPI plural list field names to singular Terraform
// block/attribute names where HCL idiom uses singular repeated blocks/attrs.
var schemaFieldAliases = map[string]map[string]string{
	"systeam_escalation_policy": {
		"steps": "step",
	},
	"systeam_oncall_schedule": {
		"participants": "participant",
	},
	"systeam_playbook": {
		"steps": "step",
	},
}

// ignoredOpenAPIFields records any backend write field intentionally omitted
// from Terraform with a mandatory rationale. Keep empty unless genuinely N/A.
var ignoredOpenAPIFields = map[string]map[string]string{}

func TestSchemaParityAgainstPinnedContract(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	specRaw, err := os.ReadFile(filepath.Join(root, ".syschecks-spec.json"))
	if err != nil {
		t.Fatalf("read .syschecks-spec.json: %v", err)
	}
	var specMeta pinnedSpecMeta
	if err := json.Unmarshal(specRaw, &specMeta); err != nil {
		t.Fatalf("parse .syschecks-spec.json: %v", err)
	}

	contractRaw, err := os.ReadFile(filepath.Join(root, ".syschecks-contract.json"))
	if err != nil {
		t.Fatalf("read .syschecks-contract.json: %v", err)
	}
	sum := sha256.Sum256(contractRaw)
	gotSHA := hex.EncodeToString(sum[:])
	if gotSHA != specMeta.ContractSHA256 {
		t.Fatalf(".syschecks-contract.json sha256 = %s, want %s from .syschecks-spec.json", gotSHA, specMeta.ContractSHA256)
	}

	var contract pinnedContract
	if err := json.Unmarshal(contractRaw, &contract); err != nil {
		t.Fatalf("parse .syschecks-contract.json: %v", err)
	}
	if contract.BackendSourceSHA != specMeta.BackendSourceSHA || contract.CuratedSHA256 != specMeta.CuratedSHA256 {
		t.Fatalf("provenance mismatch between .syschecks-contract.json and .syschecks-spec.json")
	}

	ctx := context.Background()
	p := New()
	tfSchemas := map[string]map[string]bool{}
	for _, factory := range p.Resources(ctx) {
		r := factory()
		var meta resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "systeam"}, &meta)

		var sresp resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &sresp)
		if sresp.Diagnostics.HasError() {
			t.Fatalf("schema diagnostics for %s: %v", meta.TypeName, sresp.Diagnostics)
		}
		fields := map[string]bool{}
		for name := range sresp.Schema.Attributes {
			fields[name] = true
		}
		for name := range sresp.Schema.Blocks {
			fields[name] = true
		}
		tfSchemas[meta.TypeName] = fields
	}

	for tfType, specRes := range contract.Resources {
		tfFields, ok := tfSchemas[tfType]
		if !ok {
			t.Errorf("contract resource %s is not registered in provider", tfType)
			continue
		}
		aliases := schemaFieldAliases[tfType]
		ignored := ignoredOpenAPIFields[tfType]
		for _, apiField := range specRes.WriteFields {
			if tfFields[apiField] {
				continue
			}
			if alias, ok := aliases[apiField]; ok && tfFields[alias] {
				continue
			}
			if reason, ok := ignored[apiField]; ok && reason != "" {
				continue
			}
			t.Errorf("SCHEMA PARITY GAP: %s missing backend write field %q (add attribute or document in ignoredOpenAPIFields)", tfType, apiField)
		}
	}
}
