package testdata

import "time"

// Stamp is a fixture: nested testdata is not scanned.
func Stamp() time.Time { return time.Now() }
