//go:build race

package scene_test

// Under -race the weak-network walk runs one seed.
var weakSeeds = []uint64{0x9e3779b97f4a7c15}
