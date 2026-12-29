//go:build !race

package timeline

// ttkSeedLimit does not cap TestBasicDuelMeanTTK without -race: every seed
// of the fixture (10,000) runs. -race runs a smoke size (sample_race_test.go).
const ttkSeedLimit = 1 << 62
