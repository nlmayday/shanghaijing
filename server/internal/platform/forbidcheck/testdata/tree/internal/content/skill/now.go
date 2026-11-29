package skill

import "time"

// Stamp is a fixture violation: behaviour modules are gameplay code (P1-S06).
func Stamp() int64 { return time.Now().UnixMilli() }
