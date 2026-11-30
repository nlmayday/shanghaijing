//go:build !race

package aoi_test

// bruteTicks is the length of the grid-versus-pairwise walk: the full
// 1000 ticks of P1-A06 outside -race (make check runs it in the non-race step).
const bruteTicks = 1000
