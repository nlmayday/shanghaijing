//go:build !race

package scene_test

import "testing"

// P1-A13 完成标准: the three normal bands of w01 run for one hour of fake
// time with no pool over its limit or budget and no leaked entity.
func TestW01BandsOneHour(t *testing.T) { runBands(t, 3_600_000) }
