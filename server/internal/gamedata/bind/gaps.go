package bind

import (
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// SkillUnvalidated binds skill.Params, tolerating parameters the data line
// has not entered yet (ErrMissingParam); for checks that read the skill
// table and budget ranges only.
func SkillUnvalidated(src Source) (skill.Params, error) {
	p, err := bindSkill(&bctx{src: src})
	if errors.Is(err, ErrMissingParam) {
		err = nil
	}
	return p, err
}

// EconTrade binds the parts of econ.Params the configuration carries
// (realms, taxes, valuation, vendor price, normal-monster baseline) without
// validating, for callers that only use those parts (CFG-CHK-007's vendor
// edge, the workbench's valuation and tax views). It also returns the gaps.
func EconTrade(src Source) (econ.Params, []string, error) {
	c := &bctx{src: src}
	p, err := econPartial(c)
	return p, c.gaps, err
}

// BudgetExceptions is the skill budget exception register
// (SKILL-SKILLS-V1 budget.exceptions; 02_requirements/04 §4.3).
func BudgetExceptions(b Bundle) []skill.BudgetException { return b.SkillExceptions }

// SkillExceptionsOf reads the exception register straight from src, also
// while the skill binding itself waits for data.
func SkillExceptionsOf(src Source) []skill.BudgetException { return skillExceptions(src) }
