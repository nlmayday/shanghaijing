//go:build race

package geom_test

// cornerGridStep is the start-point grid of TestSlideAtCliffCornersNeverEndsInside
// under -race: 1 mm instead of 0.5 mm (a quarter of the start points, the same
// 72 directions and five steps). Slide is a pure single-goroutine function, so
// -race finds nothing more on the finer grid, which took about half a minute
// of the race step under load. The 0.5 mm grid runs without -race
// (sample_norace_test.go; make check runs internal/rules without -race too).
const cornerGridStep = 1_000
