package zone

// Engineering constants of the test range debugging tools (P1-A20: time
// control, settlement details, input records). They size and bound the
// tools; none of them is a gameplay number, so they stay in code and not in
// data/config (coordinator's ruling on P1-A20). All of them live here, the
// one package both the range clock (this package) and the range services
// (package world) can read.
const (
	// MinSpeedBps and MaxSpeedBps bound a range clock's speed in basis
	// points (10000 = 1×): below 0.1× a tick takes over half a second of
	// wall time, above 8× a 20 Hz loop runs 160 ticks a second and stops
	// being watchable.
	MinSpeedBps = 1_000
	MaxSpeedBps = 80_000

	// RangeDetailKeep is how many recent settlement details a range keeps
	// (about a minute of a busy range); a full ring drops its older half.
	RangeDetailKeep = 4096

	// RangeRecordMaxTicks and RangeRecordMaxInputs bound one input record:
	// about an hour of a 20 Hz range and a busy session's inputs. Past them
	// the record stops and is marked truncated; a truncated record does not
	// replay.
	RangeRecordMaxTicks  = 72_000
	RangeRecordMaxInputs = 200_000
)
