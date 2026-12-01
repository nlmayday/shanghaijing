package resolve

// Random control of a test range (TR-21, P1-A20). It is an input of the
// settlement, never an outcome: a fixed seed replaces the combat event ID
// the RNG_COMBAT streams are seeded with (the hit sequence and use tags
// stay, so a draw is still decided by (seed, hit, tag) alone), and a forced
// crit answers the crit roll of a hit that can crit without drawing. The
// formula library is unchanged and every multiplier stays its own; the
// detail records the control and that it was in force. Only the scene of a
// test range sets a control (scene.SetRandomControl refuses elsewhere).

// Crit is the crit control.
type Crit int

// Crit controls.
const (
	// CritNatural draws the crit roll (no control).
	CritNatural Crit = iota
	// CritAlways makes every hit that can crit a crit.
	CritAlways
	// CritNever makes no hit crit.
	CritNever
)

// Control is a test range's random control; the zero value controls
// nothing.
type Control struct {
	// Seed, when not 0, is the combat event ID of every settlement's
	// RNG_COMBAT streams.
	Seed uint64
	Crit Crit
}

// SetControl sets the random control of the settlements to come.
func (r *Resolver) SetControl(c Control) { r.ctl = c }

// Control is the random control in force.
func (r *Resolver) Control() Control { return r.ctl }

// rngEvent is the event ID the streams of a settlement of event ev are
// seeded with.
func (r *Resolver) rngEvent(ev uint64) uint64 {
	if r.ctl.Seed != 0 {
		return r.ctl.Seed
	}
	return ev
}

// critForce is the forced crit answer for a hit (0: draw). A hit that
// cannot crit is never made one.
func (r *Resolver) critForce(canCrit bool) int8 {
	switch {
	case r.ctl.Crit == CritAlways && canCrit:
		return 1
	case r.ctl.Crit == CritNever, r.ctl.Crit == CritAlways:
		return -1
	}
	return 0
}

// stamp records the control on d.
func (r *Resolver) stamp(d *Detail, rngEvent uint64) {
	d.RNGEvent, d.Control, d.Forced = rngEvent, r.ctl, r.ctl != Control{}
}
