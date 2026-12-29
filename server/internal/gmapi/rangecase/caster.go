package rangecase

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// caster is the character's state over the casts.
type caster struct {
	class, manual string
	node          int
	bar           []string
	x, y          int64
	gear          bool // wore equipment (not in a P1 case loadout)
	attrs         bool // GM attribute override (not in a case)
	invulnerable  bool
	noCooldown    bool // cooldowns cleared between the casts
}

// readCaster replays the GM operations and commands on the caster from its
// latest entry to its last settled cast. Walking (a move intent after the
// last teleport before the first cast), teleporting or leaving during the
// casts make the session unsavable: a case places the caster once.
func (s *session) readCaster() (*caster, error) {
	first, last := s.casts[0].tick, s.casts[len(s.casts)-1].tick
	entry := s.entryInput()
	j := s.rec.Inputs[entry].Join
	c := &caster{class: j.Loadout.Class, manual: j.Loadout.Manual, node: j.Loadout.Node, bar: j.Loadout.Bar,
		x: int64(j.State.PosXMM), y: int64(j.State.PosYMM), gear: j.wornGear()}
	moved := false
	for i := entry + 1; i < len(s.rec.Inputs); i++ {
		in := &s.rec.Inputs[i]
		if in.Tick > last {
			break
		}
		during := in.Tick >= first
		if in.Character == s.char {
			if err := c.command(in, &moved); err != nil {
				return nil, err
			}
			continue
		}
		if in.Entity != s.me {
			continue
		}
		if err := c.operation(in, during, &moved); err != nil {
			return nil, err
		}
	}
	if moved {
		return nil, invalid("the character walked before or during the casts: place it with a teleport, then cast without moving")
	}
	return c, nil
}

// entryInput is the input index of the caster's latest entry.
func (s *session) entryInput() int {
	for i := len(s.slots) - 1; i >= 0; i-- {
		if sl := s.slots[i]; sl.op == opJoin && sl.char == s.char {
			return sl.input
		}
	}
	return 0
}

// command reads one of the character's own inputs.
func (c *caster) command(in *input, moved *bool) error {
	switch {
	case in.Op == opLeave:
		return invalid("the character left the range during the casts")
	case in.envelope().GetMoveIntent() != nil:
		*moved = true
	}
	return nil
}

// operation reads a GM operation on the caster.
func (c *caster) operation(in *input, during bool, moved *bool) error {
	switch in.Op {
	case opTeleport:
		if during {
			return invalid("the character was teleported during the casts")
		}
		req, err := decode(in, &pb.TeleportRequest{})
		if err != nil {
			return err
		}
		c.x, c.y, *moved = int64(req.GetPosition().GetXMm()), int64(req.GetPosition().GetYMm()), false
	case opInvincible:
		req, err := decode(in, &pb.SetInvincibleRequest{})
		if err != nil {
			return err
		}
		c.invulnerable = c.invulnerable || req.GetEnabled()
	case opCooldowns:
		c.noCooldown = c.noCooldown || during
	case opManual:
		req, err := decode(in, &pb.SwitchManualRequest{})
		if err != nil {
			return err
		}
		c.manual = req.GetManualId()
	case opAttrs:
		c.attrs = true
	}
	return nil
}
