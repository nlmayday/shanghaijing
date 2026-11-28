package combat

import "time"

// Elapsed is a fixture: time.Now in a test file is not scanned.
func Elapsed() time.Duration { return time.Since(time.Now()) }
