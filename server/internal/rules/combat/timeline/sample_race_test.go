//go:build race

package timeline

// ttkSeedLimit caps TestBasicDuelMeanTTK under -race at a 1,000-seed smoke
// run with the same 3% tolerance. Each seed is one single-goroutine duel, so
// -race finds nothing more in 10,000 of them, and the full run took about a
// minute of the race step under load. The full 10,000 seeds of the fixture
// run without -race (sample_norace_test.go; make check runs internal/rules
// without -race too, check-go-norace).
const ttkSeedLimit = 1_000
