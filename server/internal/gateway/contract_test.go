package gateway

import (
	"github.com/nlmayday/shanghaijing/server/internal/world"
)

// The world runtime implements the gateway's interfaces (P1-S04). The check
// lives here because world may not import gateway.
var (
	_ CommandRouter = (*world.Service)(nil)
	_ WorldSessions = (*world.Service)(nil)
)
