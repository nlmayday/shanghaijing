package world

import (
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
)

// logHub fans one instance's settlements out to combat log subscribers
// (P1-D07).
type logHub struct{}

func newLogHub() *logHub { return &logHub{} }

// publisher is the scene's DamageLog output for in.
func (h *logHub) publisher(in *instance) func(*resolve.Detail) { return nil }
