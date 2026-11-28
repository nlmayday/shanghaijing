package world

import "time"

// Cooldown is a fixture: durations are allowed.
func Cooldown(at time.Time, d time.Duration) time.Time { return at.Add(d) }
