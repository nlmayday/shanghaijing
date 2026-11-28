package bind

// BudgetNote is one budget account of 02_requirements/00 §3.2 as the reward
// ledger report shows it, including the accounts econ.Params does not model
// (BUD-ACHIEVE, BUD-COMP; DEC-2026-085). A cap whose Set flag is false is
// not set: BUD-COMP is outside the natural budget, and no account has an
// equipment cap (ISS-114).
type BudgetNote struct {
	ID                string
	Natural           bool // counted in the natural budget
	StoneCapSet       bool
	StoneCapR         int64
	MaterialCapSet    bool
	MaterialCapMilli  int64
	EquipmentCapSet   bool
	EquipmentCapMilli int64
	ResourceBudget    string // account a resource need draws on (BUD-ACHIEVE → BUD-SOCIAL)
}

// BudgetNotes lists the budget accounts of ECO-REWARD-LEDGER-V1 in key order.
func BudgetNotes(src Source) ([]BudgetNote, error) {
	r, err := newSetReader(&bctx{src: src}, ledgerSet)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var names []string
	for _, n := range append(r.names("budget.", ".stone_cap_r"), r.names("budget.", ".natural_budget")...) {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	out := make([]BudgetNote, 0, len(names))
	for _, n := range names {
		out = append(out, budgetNote(r, n))
	}
	return out, r.err()
}

func budgetNote(r *setReader, name string) BudgetNote {
	key := "budget." + name
	n := BudgetNote{ID: budgetPrefix + machineID(name), Natural: true}
	if cult, ok := r.ps.Params[key+".cultivation_account"]; ok {
		n.ID = string(budgetID(name, asString(cult.Value)))
	}
	if _, ok := r.ps.Params[key+".natural_budget"]; ok {
		n.Natural = r.int(key+".natural_budget") != 0
	}
	if _, n.StoneCapSet = r.ps.Params[key+".stone_cap_r"]; n.StoneCapSet {
		n.StoneCapR = r.int(key + ".stone_cap_r")
	}
	if _, n.MaterialCapSet = r.ps.Params[key+".material_cap_milli"]; n.MaterialCapSet {
		n.MaterialCapMilli = r.int(key + ".material_cap_milli")
	}
	if _, n.EquipmentCapSet = r.ps.Params[key+".equipment_cap_milli"]; n.EquipmentCapSet {
		n.EquipmentCapMilli = r.int(key + ".equipment_cap_milli")
	}
	if rb, ok := r.ps.Params[key+".resource_budget"]; ok {
		n.ResourceBudget = budgetPrefix + machineID(asString(rb.Value))
	}
	return n
}
