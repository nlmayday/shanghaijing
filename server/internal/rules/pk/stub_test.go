package pk

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// fixedValuer is the test stub P0-A12 will use in place of econ.
type fixedValuer struct{ v int64 }

func (f fixedValuer) MinQualifyingSoulValuation(build.Grade, build.RealmID) (int64, error) {
	return f.v, nil
}

var _ QualifyingSoulValuer = fixedValuer{}
