package combat

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// Every timed effect of the kernel is a half-open interval [start, end): it
// holds from its start up to, not including, its absolute end. Statuses,
// DOTs and shields expire at ExpiresAt ≤ t (EndStatuses, ExpireShields), and
// windows opened by an event (受击窗口) use the same predicate, so a hit at
// the very instant a window closes falls outside it (DEC-2026-103).

// Expired reports whether an absolute end has been reached at t.
func Expired(end, t num.Millis) bool { return end <= t }

// InWindow reports whether t falls in the window [start, start+length).
func InWindow(start, length, t num.Millis) bool { return t >= start && !Expired(start+length, t) }
