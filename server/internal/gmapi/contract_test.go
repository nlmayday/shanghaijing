package gmapi

import (
	"github.com/nlmayday/shanghaijing/server/internal/world"
)

// The world runtime implements the GM debug interface (P1-S04). The check
// lives here because world may not import gmapi.
var _ WorldDebugger = (*world.Service)(nil)
