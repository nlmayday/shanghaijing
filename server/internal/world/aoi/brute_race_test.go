//go:build race

package aoi_test

// Under -race the grid-versus-pairwise walk is a 100-tick smoke sample.
const bruteTicks = 100
