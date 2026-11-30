package zone_test

import (
	"encoding/binary"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var (
	repoData = filepath.Join("..", "..", "..", "..", "data")
	epoch    = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
)

// formalRuntime binds WORLD-RUNTIME-V1 from the repository configuration.
func formalRuntime(t testing.TB) bind.WorldRuntime {
	t.Helper()
	runtimeOnce.Do(func() {
		reg, err := schema.Load(filepath.Join(repoData, "schema"))
		if err != nil {
			runtimeErr = err
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}
		snap, err := l.Load(filepath.Join(repoData, "config"))
		if err != nil {
			runtimeErr = err
			return
		}
		runtime, runtimeErr = bind.BindWorldRuntime(snap)
	})
	if runtimeErr != nil {
		t.Fatal(runtimeErr)
	}
	return runtime
}

var (
	runtimeOnce sync.Once
	runtime     bind.WorldRuntime
	runtimeErr  error
)

// recorder is a Stepper that writes every call as a fixed-width record:
// tick seq, tick time, phase, and for commands the character and envelope
// seq. The byte log is the zone's observable output.
type recorder struct {
	log   []byte
	ticks []zone.Tick
	cmds  []port.Command
	// hook runs at the start of each non-command phase (tests use it to
	// make a tick slow by advancing the fake clock).
	hook func(t zone.Tick, p zone.Phase)
}

func (r *recorder) put(t zone.Tick, p zone.Phase, c port.CharacterID, seq uint64) {
	var b [33]byte
	binary.BigEndian.PutUint64(b[0:], t.Seq)
	binary.BigEndian.PutUint64(b[8:], uint64(t.At))
	b[16] = byte(p)
	binary.BigEndian.PutUint64(b[17:], uint64(c))
	binary.BigEndian.PutUint64(b[25:], seq)
	r.log = append(r.log, b[:]...)
}

func (r *recorder) Command(t zone.Tick, cmd *port.Command) {
	r.cmds = append(r.cmds, *cmd)
	r.put(t, zone.PhaseCommands, cmd.Character, cmd.Envelope.GetSeq())
}

func (r *recorder) Phase(t zone.Tick, p zone.Phase) {
	if r.hook != nil {
		r.hook(t, p)
	}
	if p == zone.PhaseMovement {
		r.ticks = append(r.ticks, t)
	}
	r.put(t, p, 0, 0)
}

func cmd(c port.CharacterID, seq uint64) port.Command {
	return port.Command{Character: c, Envelope: &pb.Envelope{Seq: seq}}
}

// manualClock is a lock-free clock for the benchmark (the loop goroutine is
// the only reader and writer there).
type manualClock struct{ now time.Time }

func (m *manualClock) Now() time.Time { return m.now }

// nopStepper is an empty map.
type nopStepper struct{}

func (nopStepper) Command(zone.Tick, *port.Command) {}
func (nopStepper) Phase(zone.Tick, zone.Phase)      {}
