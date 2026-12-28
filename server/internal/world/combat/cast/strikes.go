package cast

// HandlerRepeatStrikes is the handler key of a skill's repeated strikes
// (万灵同契 wly_q2_strikes, 02_requirements/04 §8.2): a read-only row
// whose flat_value is the strike count, read by the skill's content module
// (P2-F04).
const HandlerRepeatStrikes = "repeat_strikes_on_status"

// perStrikeCoefficient gives a repeated-strike skill its row's per-strike
// coefficient back: the timeline contract multiplies it by the strike
// count to fold the strikes into one hit (bind.TimelineKit.Contract), while
// the live kernel settles each strike on its own through the module.
func perStrikeCoefficient(e *Entry, effects map[string]*EffectDef) {
	for _, id := range e.Effects {
		if d, ok := effects[id]; ok && d.Handler == HandlerRepeatStrikes {
			e.Contract.Coefficient = e.HitCoefficient
			return
		}
	}
}
