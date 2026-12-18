package move

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// SpeedWindow is one violation window (anti_cheat_rules.speed_windows).
type SpeedWindow struct {
	Window     num.Millis
	Count      int
	Disconnect bool // DISCONNECT; otherwise SIGNAL
}

// GuardRules are the movement checks of anti_cheat_rules.
type GuardRules struct {
	Budget BudgetRules
	// Lag is lag_threshold_ms.
	Lag num.Millis
	// Correction is client_correction_m in millimetres.
	Correction int64
	// Windows are the speed windows.
	Windows []SpeedWindow
	// PathMaxPoints is path_max_points (DEC-2026-129).
	PathMaxPoints int
	// History is how many tick positions the guard keeps: a round trip of
	// two Lag at tick_hz, both ends included.
	History int
	// SignalModel is signal_model_version, stamped on cheat signals.
	SignalModel int64
	// Slide is path_check.slide_* (the wall-slide path check).
	Slide SlideRules
}

// SlideRules are the wall-slide path check's limits (path_check.slide_*,
// 总指挥 2026-12-18).
type SlideRules struct {
	// Tolerance is how far (mm) a slide may end from the claim.
	Tolerance int64
	// Steps bounds the Slide calls (a step stops at a convex corner).
	Steps int
	// Detour is how much longer (mm) than the straight line the slide may be.
	Detour int64
}

// GuardRulesFrom converts the bound anti_cheat_rules for a loop running at
// tickHz.
func GuardRulesFrom(ac bind.AntiCheat, tickHz int64) (GuardRules, error) {
	if tickHz < 1 || ac.LagThreshold < 1 || ac.MoveBucketWindow < 1 || ac.MoveTolerance < 1 || ac.PathMaxPoints < 1 {
		return GuardRules{}, fmt.Errorf("move: anti_cheat_rules incomplete (tick_hz %d, lag %d, window %d, tolerance %d, path max %d)",
			tickHz, ac.LagThreshold, ac.MoveBucketWindow, ac.MoveTolerance, ac.PathMaxPoints)
	}
	if err := checkSlide(ac); err != nil {
		return GuardRules{}, err
	}
	r := GuardRules{
		Budget:        BudgetRules{Tolerance: ac.MoveTolerance, Window: ac.MoveBucketWindow, Slack: int64(ac.MoveBucketSlack)},
		Lag:           ac.LagThreshold,
		Correction:    int64(ac.ClientCorrection),
		PathMaxPoints: int(ac.PathMaxPoints),
		History:       int((2*int64(ac.LagThreshold)*tickHz+999)/1000) + 1,
		SignalModel:   ac.SignalModelVersion,
		Slide: SlideRules{Tolerance: int64(ac.PathSlideTolerance), Steps: int(ac.PathSlideMaxSteps),
			Detour: int64(ac.PathSlideDetour)},
	}
	for _, w := range ac.SpeedWindows {
		if w.Window < 1 || w.RejectCount < 1 {
			return GuardRules{}, fmt.Errorf("move: speed window %+v", w)
		}
		r.Windows = append(r.Windows, SpeedWindow{Window: w.Window, Count: int(w.RejectCount), Disconnect: w.Action == "DISCONNECT"})
	}
	return r, nil
}

// The bounds of path_check.slide_*, the same as the schema's maxima
// (data/schema/govern/anti_cheat_rules.schema.yaml): a sanity check for a
// configuration that skipped the schema, not gameplay values.
const (
	maxSlideTolerance = 50 // mm
	maxSlideSteps     = 8
	maxSlideDetour    = 500 // mm
)

// checkSlide refuses path_check.slide_* out of range.
func checkSlide(ac bind.AntiCheat) error {
	if ac.PathSlideMaxSteps < 1 || ac.PathSlideMaxSteps > maxSlideSteps ||
		ac.PathSlideTolerance < 0 || ac.PathSlideTolerance > maxSlideTolerance ||
		ac.PathSlideDetour < 0 || ac.PathSlideDetour > maxSlideDetour {
		return fmt.Errorf("move: path_check.slide_* out of range (tolerance %d mm, steps %d, detour %d mm)",
			ac.PathSlideTolerance, ac.PathSlideMaxSteps, ac.PathSlideDetour)
	}
	return nil
}

// window is one speed window's recent violation times, a ring.
type window struct {
	times      []num.Millis
	head, n    int
	lastSignal num.Millis
	signalled  bool
}

// windows are a guard's speed windows.
type windows struct {
	list []window
	cut  bool // disconnect already requested
}

func newWindows(r *GuardRules) windows {
	w := windows{list: make([]window, len(r.Windows))}
	for i, rule := range r.Windows {
		w.list[i].times = make([]num.Millis, rule.Count)
	}
	return w
}

// count enters a violation at now into every window and reports what a
// window reaching its count asks for: a signal at most once per window
// span, a disconnect once.
func (ws *windows) count(r *GuardRules, now num.Millis) (signal, disconnect bool) {
	for i := range ws.list {
		w, rule := &ws.list[i], r.Windows[i]
		w.times[w.head] = now
		w.head = (w.head + 1) % len(w.times)
		w.n = min(w.n+1, len(w.times))
		// Full ring: the oldest of the last Count violations is at head.
		if w.n < rule.Count || now-w.times[w.head] >= rule.Window {
			continue
		}
		switch {
		case rule.Disconnect:
			if !ws.cut {
				ws.cut, disconnect = true, true
			}
		case !w.signalled || now-w.lastSignal >= rule.Window:
			w.signalled, w.lastSignal, signal = true, now, true
		}
	}
	return signal, disconnect
}
