package combat

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

type rngStream = rng.Stream

// extendParams fills the parameters later tasks add (heal, control, triggers).
func extendParams(t testing.TB, p *Params) { t.Helper() }
