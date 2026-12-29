package gmapi

import (
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/rangecase"
	"github.com/nlmayday/shanghaijing/server/internal/world"
)

// SaveRangeCase (P1-D17) is served when the world keeps range records; the
// world must keep implementing them.
var _ rangecase.Source = (*world.Service)(nil)

// The range observation and control routes (P1-A20, P1-D16) are served
// when the world implements them; world.Service must keep doing so.
var _ RangeObserver = (*world.Service)(nil)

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
