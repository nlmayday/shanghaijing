// Package forge holds enhancement, inheritance, crafting, reforging,
// salvage and binding propagation (02_requirements/07 §11–§14;
// 02_requirements/22).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-B07–B09 implement them. Craft decides the product grade (RNG_GEN step
// item.GenStepGrade) and then calls item.Generate, the same entry point loot
// feeds. Every production result carries the formula version and the key
// fields of asset.instance.transformed and craft.process.completed
// (06_data/03 §5).
package forge

import (
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// ProcessType is asset.instance.transformed process_type.
type ProcessType string

// Production processes.
const (
	ProcessEnhance ProcessType = "ENHANCE"
	ProcessInherit ProcessType = "INHERIT"
	ProcessReforge ProcessType = "REFORGE"
	ProcessCraft   ProcessType = "CRAFT"
	ProcessSalvage ProcessType = "SALVAGE"
)

// MaterialAmount is a quantity of one material with its binding.
type MaterialAmount struct {
	Material build.MaterialID
	Qty      int64
	Binding  bool
}

// Costs are what a process consumes.
type Costs struct {
	Materials   []MaterialAmount
	SpiritStone int64
}

// ProcessResult fills asset.instance.transformed (process_type, inputs,
// output, costs, formula_version) and craft.process.completed (recipe,
// input_ids, output_ids, rng_proof).
type ProcessResult struct {
	FormulaVersion  string
	ProcessType     ProcessType
	RequestID       id.ID  // process_request_id, from the caller
	Recipe          string // craft recipe ID; empty for other processes
	Inputs          []build.EquipmentInstance
	Outputs         []build.EquipmentInstance // new states of inputs and new products
	MaterialOutputs []MaterialAmount
	Costs           Costs
	RejectReason    string // non-empty when the request is refused; nothing changes
	RNGProof        []contract.RollStep
}

// EnhanceInput enhances one instance by Levels.
type EnhanceInput struct {
	RequestID id.ID
	Target    build.EquipmentInstance
	Levels    int
	Supply    []MaterialAmount // materials offered, binding matters
}

// InheritInput moves enhancement from Source to Target.
type InheritInput struct {
	RequestID id.ID
	Source    build.EquipmentInstance
	Target    build.EquipmentInstance
}

// ReforgeInput rerolls Target's affixes using Sacrifice.
type ReforgeInput struct {
	RequestID  id.ID
	GenEventID uint64
	Target     build.EquipmentInstance
	Sacrifice  build.EquipmentInstance
	LockSlot   int // affix position to lock on first reforge, 1-based
}

// CraftInput combines Inputs into one product.
type CraftInput struct {
	RequestID  id.ID
	GenEventID uint64
	Inputs     []build.EquipmentInstance
	Source     build.SourceInfo
}

// SalvageInput breaks down Target.
type SalvageInput struct {
	RequestID id.ID
	Target    build.EquipmentInstance
}

// Inherit transfers enhancement investment (P0-B08).
func Inherit(p Params, in InheritInput) (ProcessResult, error) {
	return ProcessResult{}, contract.NotImplemented("forge.Inherit")
}

// Reforge rerolls affixes with the item generation tables (P0-B09).
func Reforge(p Params, ip item.Params, in ReforgeInput, s contract.Streams) (ProcessResult, error) {
	return ProcessResult{}, contract.NotImplemented("forge.Reforge")
}

// Craft decides the product grade, then calls item.Generate (P0-B09).
func Craft(p Params, ip item.Params, in CraftInput, s contract.Streams) (ProcessResult, error) {
	return ProcessResult{}, contract.NotImplemented("forge.Craft")
}

// Salvage breaks an instance into materials (P0-B09).
func Salvage(p Params, in SalvageInput) (ProcessResult, error) {
	return ProcessResult{}, contract.NotImplemented("forge.Salvage")
}
