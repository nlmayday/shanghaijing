package cast

import (
	"maps"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// WithEntry returns a copy of b whose entry id is changed by f (tests
// probe contract shapes the formal table does not have).
func (b *Book) WithEntry(id build.SkillID, f func(*Entry)) *Book {
	out := *b
	out.entries = maps.Clone(b.entries)
	e := *out.entries[id]
	f(&e)
	out.entries[id] = &e
	return &out
}
