package econ

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
)

// Valuer implements the interface pk declares (P0-S04); the assertion lives in
// a test so econ itself does not import pk.
var _ pk.QualifyingSoulValuer = Valuer{}
