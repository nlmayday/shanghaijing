package entity

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// AutoAttack is a player's sustained basic attack (AutoAttack intent,
// DEC-2026-148①, P1-S07): while On the scene starts the basic attack on
// Target whenever the attack interval allows it.
type AutoAttack struct {
	On     bool
	Target ID
}

// BufferedCast is one skill submission held by the input buffer (P1-S07):
// it arrived within the buffer window before the caster was ready and is
// tried again at Due. Request carries the client's request ID for the
// refusal reply should the retry fail.
type BufferedCast struct {
	Active    bool
	Due       num.Millis
	RequestID string
	Seq       uint32
	Skill     build.SkillID
	Target    ID
	Point     geom.Pt
	HasPoint  bool
	Facing    uint32
	HasFacing bool
}
