//go:build !race

package scene_test

// Outside -race the weak-network walk runs several seeds (make check runs
// world in the race step, so this larger sample runs in plain go test).
var weakSeeds = []uint64{0x9e3779b97f4a7c15, 1, 2, 3, 0x1234567, 0xdeadbeef, 77777, 0xc0ffee}
