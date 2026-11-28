package schema

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// P0-D06: the reference walker finds every object, parameter, column and
// state-machine reference in a row, with the field path and the target the
// schema declares (data/README.md §6).

const refsSchema = `$schema: https://json-schema.org/draft/2020-12/schema
$ref: ../_common/meta.schema.yaml
type: object
properties:
  skill_id: {$ref: ../_common/types.schema.yaml#/$defs/object_id, x-target: skill/skills}
  skill_ids: {$ref: ../_common/types.schema.yaml#/$defs/object_ids, x-target: skill/skills}
  owner:
    oneOf:
      - {type: "null"}
      - {$ref: ../_common/types.schema.yaml#/$defs/object_id}
    x-target: class/classes
  currency: {const: SPIRIT_STONE, x-target: eco/currencies, x-target-key: currency_id}
  pool:
    type: array
    items:
      type: object
      properties:
        species_id: {$ref: ../_common/types.schema.yaml#/$defs/object_id, x-target: soul/soul_species}
        weight: {$ref: ../_common/types.schema.yaml#/$defs/weight}
  window_ms_ref: {$ref: ../_common/types.schema.yaml#/$defs/param_ref}
  steps_fp_ref:
    type: array
    items: {$ref: ../_common/types.schema.yaml#/$defs/param_ref}
  k_ref: {$ref: ../_common/types.schema.yaml#/$defs/col_ref}
  state_machine_ref: {$ref: ../_common/types.schema.yaml#/$defs/state_machine_ref}
  costs:
    type: object
    additionalProperties: {$ref: ../_common/types.schema.yaml#/$defs/param_ref}
unevaluatedProperties: false
`

func refsTable(t *testing.T) *Table {
	t.Helper()
	reg, err := Load(fixtureDir(t, map[string]string{"refs.schema.yaml": refsSchema}))
	if err != nil {
		t.Fatal(err)
	}
	tb, ok := reg.Table("fx/refs")
	if !ok {
		t.Fatal("fx/refs not loaded")
	}
	return tb
}

func refsRow(t *testing.T) map[string]any {
	t.Helper()
	doc, err := yamlx.Parse([]byte(`
skill_id: s1
skill_ids: [s2, s3]
owner: null
currency: SPIRIT_STONE
pool:
  - {species_id: tiger, weight: 3}
window_ms_ref: param:FX-A-V1/window
steps_fp_ref: [param:FX-A-V1/step.a, param:FX-A-V1/step.b]
k_ref: col:realm/realm_nodes/K
state_machine_ref: TECH-DOMAIN-001§7.1
costs: {fan: param:FX-A-V1/cost.fan}
`))
	if err != nil {
		t.Fatal(err)
	}
	return doc.(map[string]any)
}

func TestRefsFindsEveryKind(t *testing.T) {
	got := refsTable(t).Refs(refsRow(t))
	want := []Ref{
		{Path: "/costs/fan", Field: "costs", Kind: RefParam, Value: "param:FX-A-V1/cost.fan"},
		{Path: "/currency", Field: "currency", Kind: RefObject, Target: "eco/currencies", TargetKey: "currency_id", Value: "SPIRIT_STONE"},
		{Path: "/k_ref", Field: "k_ref", Kind: RefColumn, Value: "col:realm/realm_nodes/K"},
		{Path: "/pool/0/species_id", Field: "species_id", Kind: RefObject, Target: "soul/soul_species", Value: "tiger"},
		{Path: "/skill_id", Field: "skill_id", Kind: RefObject, Target: "skill/skills", Value: "s1"},
		{Path: "/skill_ids/0", Field: "skill_ids", Kind: RefObject, Target: "skill/skills", Value: "s2"},
		{Path: "/skill_ids/1", Field: "skill_ids", Kind: RefObject, Target: "skill/skills", Value: "s3"},
		{Path: "/state_machine_ref", Field: "state_machine_ref", Kind: RefStateMachine, Value: "TECH-DOMAIN-001§7.1"},
		{Path: "/steps_fp_ref/0", Field: "steps_fp_ref", Kind: RefParam, Value: "param:FX-A-V1/step.a"},
		{Path: "/steps_fp_ref/1", Field: "steps_fp_ref", Kind: RefParam, Value: "param:FX-A-V1/step.b"},
		{Path: "/window_ms_ref", Field: "window_ms_ref", Kind: RefParam, Value: "param:FX-A-V1/window"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Refs:\n got %+v\nwant %+v", got, want)
	}
}

func TestRefsSkipsNullAndMissing(t *testing.T) {
	row := refsRow(t)
	delete(row, "skill_ids")
	for _, r := range refsTable(t).Refs(row) {
		if r.Field == "owner" || r.Field == "skill_ids" {
			t.Fatalf("unexpected ref %+v", r)
		}
	}
}

func TestFieldTypeOfRefName(t *testing.T) {
	cases := map[string]string{
		"window_ms_ref":            "_ms",
		"rate_bps_ref":             "_bps",
		"steps_fp_ref":             "_fp",
		"damage_ratio_fp_ref":      "_ratio_fp",
		"cap_ref":                  "",
		"settlement_tick_ref":      "",
		"pending_claim_ttl":        "_ttl",
		"base_move_speed_mm_s_ref": "_mm_s",
	}
	for name, want := range cases {
		if got := SuffixType(name); got != want {
			t.Errorf("SuffixType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestHasColumn(t *testing.T) {
	tb := refsTable(t)
	for _, c := range []string{"skill_id", "id", "status", "pool"} {
		if !tb.HasColumn(c) {
			t.Errorf("HasColumn(%q) = false", c)
		}
	}
	if tb.HasColumn("nope") {
		t.Error("HasColumn(nope) = true")
	}
}
