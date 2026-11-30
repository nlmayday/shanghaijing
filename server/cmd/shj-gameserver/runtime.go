package main

import (
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
)

// Engineering runtime configuration of the process. None of these is a
// gameplay value (AGENTS.md §4 keeps those in data/config); the account and
// gateway suggestions come from the B-line assembly notes (D.md 他方请求,
// P1-B03 and the ISS-150 ruling).
const (
	// hashWait is how long a login queues for an Argon2id slot (B: 2 s).
	hashWait = 2 * time.Second
	// sendQueue is the per-connection outbound queue (B: 256).
	sendQueue = 256
	// writeTimeout bounds one downstream write (B: 10 s).
	writeTimeout = 10 * time.Second

	// gmSessionIdle ends an idle GM debug session; gmLogRetention is how
	// many streamed combat log entries damage per second keeps;
	// gmSweepInterval is how often idle sessions are swept.
	gmSessionIdle   = 30 * time.Minute
	gmLogRetention  = 20_000
	gmSweepInterval = time.Minute

	// Telemetry queue lengths (TELEMETRY drops past its queue, the other
	// classes are refused past theirs).
	telemetryQueue = 8192
	criticalQueue  = 2048

	// shutdownGrace bounds each shutdown phase: HTTP shutdown, the drain of
	// the characters in the world, the final telemetry flush.
	shutdownGrace = 15 * time.Second

	// HTTP server timeouts of the player and GM listeners.
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 120 * time.Second
)

// saveRetry is the world-state save retry policy (P1-B09 "失败重试并告警").
var saveRetry = persist.SaveRetry{Attempts: 3, Backoff: 200 * time.Millisecond}
