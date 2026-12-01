package world

import (
	"context"
	"encoding/json"
	"sync"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Input records of test ranges and their offline replay (architecture §7
// 确定性与重放, P1-A20). A range records, from the moment it opens, every
// input that changes its world: each tick's time, each player command
// (the envelope as received), each GM operation on it with its request,
// and each character that enters or leaves with the state it brings. A
// range starts empty, so the record plus the configuration (hash and
// formula version written in it) is the fight's whole initial state; the
// combat randomness is seeded from event IDs (or the recorded fixed seed),
// so replaying the inputs in a fresh range scene gives the same events and
// settlements, one by one. Open maps record nothing.

const (
	// recordVersion is the record format version.
	recordVersion = 1
	// Bounds of one record (engineering sizes): about an hour of a 20 Hz
	// range and a busy session's inputs. Past them the record stops and is
	// marked truncated; a truncated record does not replay.
	maxRecordTicks  = 72_000
	maxRecordInputs = 200_000
)

// Operations of a record.
const (
	opCommand    = "cmd"
	opJoin       = "join"
	opLeave      = "leave"
	opSpawn      = "spawn"
	opDummy      = "dummy"
	opAttrs      = "attrs"
	opTeleport   = "teleport"
	opCooldowns  = "cooldowns"
	opInvincible = "invincible"
	opUnlock     = "unlock"
	opManual     = "manual"
	opRandom     = "random"
	opEndGM      = "end_gm"
)

// rangeRecord is the exported record (JSON).
type rangeRecord struct {
	Version        int    `json:"version"`
	ConfigHash     string `json:"config_hash"`
	FormulaVersion string `json:"formula_version"`
	MapID          string `json:"map_id"`
	Instance       string `json:"instance"`
	// TickAt is the time of tick i+1 (ticks are numbered from 1 without
	// gaps).
	TickAt    []int64    `json:"tick_at"`
	Inputs    []recInput `json:"inputs"`
	Truncated bool       `json:"truncated"`
}

// recInput is one input. Tick is the tick it ran in; Post marks an input
// that ran after that tick's phases (a GM task of a paused range).
type recInput struct {
	Tick      uint64 `json:"tick"`
	Post      bool   `json:"post,omitempty"`
	Op        string `json:"op"`
	Character int64  `json:"character,omitempty"`
	Conn      string `json:"conn,omitempty"`
	Session   string `json:"session,omitempty"`
	Operator  string `json:"operator,omitempty"`
	Entity    uint64 `json:"entity,omitempty"`
	// Msg is the envelope of a command or the GM request (proto binary).
	Msg   []byte     `json:"msg,omitempty"`
	Join  *joinInput `json:"join,omitempty"`
	Force bool       `json:"force,omitempty"`
}

// joinInput is a character entering the range with what it brings.
type joinInput struct {
	Profile entity.Profile      `json:"profile"`
	Loadout entity.Loadout      `json:"loadout"`
	State   port.CharacterState `json:"state"`
	GM      bool                `json:"gm"`
	Reason  pb.SnapshotReason   `json:"reason"`
}

// recorder records one range. The loop writes; an export reads under the
// mutex.
type recorder struct {
	mu     sync.Mutex
	rec    rangeRecord
	phased uint64 // the latest tick whose phases ran
}

func newRecorder(rt *Runtime, mapID port.MapID, id port.MapInstanceID) *recorder {
	return &recorder{rec: rangeRecord{Version: recordVersion, ConfigHash: rt.bundle.Combat.Params.ConfigHash,
		FormulaVersion: rt.bundle.Combat.Params.FormulaVersion, MapID: string(mapID), Instance: string(id)}}
}

// tick records a tick's time when its phases begin.
func (r *recorder) tick(t zone.Tick) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.phased = t.Seq
	if r.rec.Truncated {
		return
	}
	if len(r.rec.TickAt) >= maxRecordTicks || uint64(len(r.rec.TickAt))+1 != t.Seq {
		r.rec.Truncated = true
		return
	}
	r.rec.TickAt = append(r.rec.TickAt, int64(t.At))
}

// add records an input of tick t.
func (r *recorder) add(t zone.Tick, in recInput) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rec.Truncated {
		return
	}
	if len(r.rec.Inputs) >= maxRecordInputs {
		r.rec.Truncated = true
		return
	}
	in.Tick, in.Post = t.Seq, t.Seq <= r.phased
	r.rec.Inputs = append(r.rec.Inputs, in)
}

// gm records a GM operation with its request.
func (r *recorder) gm(t zone.Tick, op string, by port.GMCaller, ent entity.ID, req proto.Message) {
	if r == nil {
		return
	}
	in := recInput{Op: op, Session: by.SessionID, Operator: by.Operator, Entity: uint64(ent)}
	if req != nil {
		b, err := proto.Marshal(req)
		if err != nil {
			r.mu.Lock()
			r.rec.Truncated = true // an input that cannot be kept breaks the record
			r.mu.Unlock()
			return
		}
		in.Msg = b
	}
	r.add(t, in)
}

// export encodes the record into the reply.
func (r *recorder) export() (*pb.ExportRangeRecordResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := json.Marshal(&r.rec)
	if err != nil {
		return nil, err
	}
	return &pb.ExportRangeRecordResponse{Record: b, ConfigHash: r.rec.ConfigHash, FormulaVersion: r.rec.FormulaVersion,
		Inputs: uint64(len(r.rec.Inputs)), Truncated: r.rec.Truncated}, nil
}

// recStepper is a range scene as its loop's stepper: commands and tick
// times go to the recorder on their way in.
type recStepper struct {
	zone.Stepper
	census zone.Census
	rec    *recorder
}

func (s *recStepper) Command(t zone.Tick, cmd *port.Command) {
	if b, err := proto.Marshal(cmd.Envelope); err == nil {
		s.rec.add(t, recInput{Op: opCommand, Character: int64(cmd.Character), Conn: string(cmd.Conn), Msg: b})
	} else {
		s.rec.mu.Lock()
		s.rec.rec.Truncated = true
		s.rec.mu.Unlock()
	}
	s.Stepper.Command(t, cmd)
}

func (s *recStepper) Phase(t zone.Tick, p zone.Phase) {
	if p == zone.PhaseMovement {
		s.rec.tick(t)
	}
	s.Stepper.Phase(t, p)
}

// Population implements zone.Census.
func (s *recStepper) Population() (players, monsters int) { return s.census.Population() }

// ExportRangeRecord exports the caller's range's input record.
func (s *Service) ExportRangeRecord(_ context.Context, by port.GMCaller, req *pb.ExportRangeRecordRequest) (*pb.ExportRangeRecordResponse, error) {
	in, err := s.rangeOf(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	in.rng.touch()
	res, err := in.rec.export()
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "export record: %v", err)
	}
	return res, nil
}

// tickAt is tick seq's recorded time.
func (r *rangeRecord) tickAt(seq uint64) num.Millis {
	if seq == 0 || seq > uint64(len(r.TickAt)) {
		return 0
	}
	return num.Millis(r.TickAt[seq-1])
}
