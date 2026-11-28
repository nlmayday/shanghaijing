package gateway

import "time"

// Stamp is a fixture outside the gameplay dirs; it is not scanned.
func Stamp() time.Time { return time.Now() }
