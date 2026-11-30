package gmapi

import (
	"github.com/nlmayday/shanghaijing/server/internal/world"
)

// The world runtime implements the GM debug interface (P1-S04). The check
// lives here because world may not import gmapi.
var _ WorldDebugger = (*world.Service)(nil)

// The optional GM session interfaces (P1-D07) are implemented by the world
// (P1-A16); Sweep and damage per second by character find them by type
// assertion, so losing them must fail the build rather than degrade quietly.
var (
	_ SessionEnder   = (*world.Service)(nil)
	_ TargetResolver = (*world.Service)(nil)
)
