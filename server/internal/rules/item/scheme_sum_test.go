package item

import "testing"

// Every aptitude weight scheme is a full distribution in basis points:
// 02_requirements/22 §4.1 gives the crafted scheme as 80/15/4.5/0.5/0 %
// (ISS-103 ⑤ found it entered as 49 instead of 50).
func TestAptitudeSchemesSumToFullScale(t *testing.T) {
	p := loadParams(t)
	for name, w := range p.AptitudeSchemes {
		var sum uint64
		for _, x := range w {
			sum += x
		}
		if sum != 10000 {
			t.Errorf("scheme %s sums to %d, want 10000", name, sum)
		}
	}
}
