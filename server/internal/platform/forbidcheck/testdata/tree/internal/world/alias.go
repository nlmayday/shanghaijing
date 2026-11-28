package world

import t "time"

// Tick is a fixture violation: aliased time import.
func Tick() int64 { return t.Now().UnixMilli() }
