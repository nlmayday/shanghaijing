//go:build !race

package geom_test

// cornerGridStep is the 0.5 mm start-point grid of
// TestSlideAtCliffCornersNeverEndsInside (slide units). -race runs a 1 mm
// smoke grid (sample_race_test.go).
const cornerGridStep = 500
