// Package rangecase turns a test-range session into a case file
// ("保存为用例", TR-25, P1-D17; docs/architecture/test-range.md §4): the
// range's input record (world ExportRangeRecord, P1-A20) gives the
// configuration hash, the loadout the character entered with, the
// dummies and monsters placed, the GM controls and the casts; the kept
// settlement details (GetSettlementDetails) are the observed results.
//
// The case reproduces what combattest can reproduce: one caster standing
// still (teleports are fine, walking is refused), dummy and monster
// targets, casts that settled (refused casts drop out), invulnerability
// and cooldown clears. Every caster hit becomes an "equals the formula
// library" expectation; an optional band around the observed damage per
// second pins the numbers (it is left out, with a warning, when worn gear,
// GM attribute overrides or forced randomness make the observation
// unreproducible headless).
package rangecase

import (
	"encoding/json"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Operations of the record (world/replay.go, record version 1).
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
	opManual     = "manual"
	opRandom     = "random"
)

// recordVersion is the record format this package reads.
const recordVersion = 1

// record mirrors the exported range record (JSON).
type record struct {
	Version        int     `json:"version"`
	ConfigHash     string  `json:"config_hash"`
	FormulaVersion string  `json:"formula_version"`
	MapID          string  `json:"map_id"`
	Instance       string  `json:"instance"`
	TickAt         []int64 `json:"tick_at"`
	Inputs         []input `json:"inputs"`
	Truncated      bool    `json:"truncated"`
}

type input struct {
	Tick      uint64 `json:"tick"`
	Post      bool   `json:"post,omitempty"`
	Op        string `json:"op"`
	Character int64  `json:"character,omitempty"`
	Entity    uint64 `json:"entity,omitempty"`
	Msg       []byte `json:"msg,omitempty"`
	Join      *join  `json:"join,omitempty"`
}

// join is the part of a joining character's state a case uses.
type join struct {
	Loadout struct {
		Class  string          `json:"Class"`
		Manual string          `json:"Manual"`
		Node   int             `json:"Node"`
		Bar    []string        `json:"Bar"`
		Gear   json.RawMessage `json:"Gear,omitempty"`
	} `json:"loadout"`
	State struct {
		PosXMM int32 `json:"PosXMM"`
		PosYMM int32 `json:"PosYMM"`
	} `json:"state"`
	GM bool `json:"gm"`
}

// wornGear reports whether the joining character wore any equipment.
func (j *join) wornGear() bool {
	if len(j.Loadout.Gear) == 0 {
		return false
	}
	var g struct {
		Pieces []json.RawMessage `json:"Pieces"`
	}
	return json.Unmarshal(j.Loadout.Gear, &g) != nil || len(g.Pieces) > 0
}

// parseRecord decodes and checks a record.
func parseRecord(b []byte) (*record, error) {
	var r record
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, invalid("range record: %v", err)
	}
	switch {
	case r.Version != recordVersion:
		return nil, invalid("range record version %d, this server reads %d", r.Version, recordVersion)
	case r.Truncated:
		return nil, invalid("range record is truncated: reopen the range and record a shorter session")
	}
	return &r, nil
}

// at is the time of tick seq (ticks are numbered from 1 without gaps).
func (r *record) at(seq uint64) (int64, bool) {
	if seq == 0 || seq > uint64(len(r.TickAt)) {
		return 0, false
	}
	return r.TickAt[seq-1], true
}

// tickMillis is one tick of the recorded loop (0 with fewer than two
// ticks).
func (r *record) tickMillis() int64 {
	if len(r.TickAt) < 2 {
		return 0
	}
	return r.TickAt[1] - r.TickAt[0]
}

// envelope decodes a command input; nil when it is not one.
func (in *input) envelope() *pb.Envelope {
	if in.Op != opCommand {
		return nil
	}
	env := &pb.Envelope{}
	if proto.Unmarshal(in.Msg, env) != nil {
		return nil
	}
	return env
}

func decode[M proto.Message](in *input, m M) (M, error) {
	if err := proto.Unmarshal(in.Msg, m); err != nil {
		return m, invalid("range record input %s at tick %d: %v", in.Op, in.Tick, err)
	}
	return m, nil
}

func invalid(format string, args ...any) error {
	return port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, format, args...)
}
