package rangecase

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// castCmd is a cast the character submitted.
type castCmd struct {
	tick   uint64
	skill  string
	target uint64
}

// slot is one entity the range's inputs added, in ID order: a range scene
// gives entity IDs one by one (world/entity.Table), after whatever its map
// put in first.
type slot struct {
	op    string // opJoin, opDummy or opSpawn
	input int
	char  int64
}

// session is a record read for one caster.
type session struct {
	rec    *record
	char   int64
	me     uint64 // the caster's entity
	preset uint64 // entities the map added before the first input
	slots  []slot
	hits   []*pb.SettlementDetail // the caster's damage, in settlement order
	casts  []castCmd              // the casts that settled, in order
}

// isDamage reports a settlement a case can select (direct hits and
// periodic ticks).
func isDamage(d *pb.SettlementDetail) bool {
	return d.GetKind() == pb.SettlementKind_SETTLEMENT_KIND_DAMAGE || d.GetKind() == pb.SettlementKind_SETTLEMENT_KIND_DOT
}

// readSession finds the caster, the entity IDs and the settled casts from
// since (unix ms, 0 for the whole record).
func readSession(r *record, details []*pb.SettlementDetail, since int64) (*session, error) {
	s := &session{rec: r}
	all, err := s.findCaster(details)
	if err != nil {
		return nil, err
	}
	if err := s.allocate(); err != nil {
		return nil, err
	}
	s.pairCasts(all, details, since)
	if len(s.casts) == 0 {
		return nil, invalid("no cast of the character settled in the window: nothing to save")
	}
	return s, nil
}

// findCaster takes the only character that entered the range and its
// entity: the source of its first settled skill. It returns every cast
// the character submitted.
func (s *session) findCaster(details []*pb.SettlementDetail) ([]castCmd, error) {
	var chars []int64
	for i := range s.rec.Inputs {
		if in := &s.rec.Inputs[i]; in.Op == opJoin && !slices.Contains(chars, in.Character) {
			chars = append(chars, in.Character)
		}
	}
	if len(chars) != 1 {
		return nil, invalid("%d characters entered the range; a case has one caster", len(chars))
	}
	s.char = chars[0]
	casts := s.castsOf(s.char)
	for _, d := range details {
		if !isDamage(d) {
			continue
		}
		for _, c := range casts {
			if c.skill == d.GetSkillId() && c.tick <= d.GetTick() {
				s.me = d.GetSourceEntityId()
				return casts, nil
			}
		}
	}
	return nil, invalid("no settlement of the character's casts is kept: cast on a target, then save")
}

// castsOf lists character c's skill submissions.
func (s *session) castsOf(c int64) []castCmd {
	var out []castCmd
	for i := range s.rec.Inputs {
		in := &s.rec.Inputs[i]
		if in.Character != c {
			continue
		}
		if sub := in.envelope().GetSkillSubmit(); sub != nil {
			out = append(out, castCmd{tick: in.Tick, skill: sub.GetSkillId(), target: sub.GetTargetEntityId()})
		}
	}
	return out
}

// allocate lists the entities the inputs added and fixes the map's preset
// count from the caster's entity (its latest entry).
func (s *session) allocate() error {
	mine := -1
	for i := range s.rec.Inputs {
		in := &s.rec.Inputs[i]
		switch in.Op {
		case opJoin:
			if in.Character == s.char {
				mine = len(s.slots)
			}
			s.slots = append(s.slots, slot{op: opJoin, input: i, char: in.Character})
		case opDummy:
			s.slots = append(s.slots, slot{op: opDummy, input: i})
		case opSpawn:
			req, err := decode(in, &pb.SpawnMonsterRequest{})
			if err != nil {
				return err
			}
			for range req.GetCount() {
				s.slots = append(s.slots, slot{op: opSpawn, input: i})
			}
		}
	}
	if mine < 0 || s.me <= uint64(mine) {
		return invalid("caster entity %d does not match the record's entries", s.me)
	}
	s.preset = s.me - uint64(mine) - 1
	return nil
}

// pairCasts keeps the caster's hits from since and, for each cast that
// settled (its root's first hit), the latest earlier submission of that
// skill; submissions the kernel refused have no hit and drop out.
func (s *session) pairCasts(all []castCmd, details []*pb.SettlementDetail, since int64) {
	used := make([]bool, len(all))
	roots := map[uint64]bool{}
	for _, d := range details {
		if !isDamage(d) || d.GetSourceEntityId() != s.me || d.GetAtUnixMs() < since {
			continue
		}
		s.hits = append(s.hits, d)
		if roots[d.GetRootEventId()] {
			continue
		}
		roots[d.GetRootEventId()] = true
		for i := len(all) - 1; i >= 0; i-- {
			if !used[i] && all[i].skill == d.GetSkillId() && all[i].tick <= d.GetTick() {
				if at, _ := s.rec.at(all[i].tick); at >= since {
					used[i] = true
				}
				break
			}
		}
	}
	for i, c := range all {
		if used[i] {
			s.casts = append(s.casts, c)
		}
	}
}
