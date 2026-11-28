package market

import "time"

// Age is a fixture violation: time.Since reads the wall clock.
func Age(at time.Time) time.Duration { return time.Since(at) }
