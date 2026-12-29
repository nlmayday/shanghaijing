package port

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/internal/domain/reward/grantkey"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Quest event kinds the world reports or watches (P2-B13; the quest
// domain's Kind values).
const (
	QuestKill          = "KILL"
	QuestInteract      = "INTERACT"
	QuestVisitRegion   = "VISIT_REGION"
	QuestVisitLandmark = "VISIT_LANDMARK"
	QuestMechanic      = "MECHANIC"
	QuestCollect       = "COLLECT"
	QuestChoice        = "CHOICE"
)

// MechanicHeavyHitDodged is the mechanic event of dodging a heavy hit: in
// a heavy cast's warning at its windup start, outside it at the commit
// (P2-S07e, ISS-329; objectives.mechanic_event_id of MQ105 and SQ106).
// Only a monster's heavy cast counts, never another player's (ISS-369④).
const MechanicHeavyHitDodged = "mech_heavy_hit_dodged"

// CultivationGrantKey is the name_key of the cultivation line in
// AssetCommandResult.grants (domain/reward writes it with the amount the
// realm credit committed; the scene reads it to push CultivationChanged).
const CultivationGrantKey = grantkey.Cultivation

// QuestLog is a character's quest log as the world shows it (P2-B13):
// the in-progress quests (SelfState.quests, QuestTrackerUpdate), the
// events their unfinished objectives wait for and the NPC menu quests.
// Version rises with every committed change: a map loop applies a log
// only when it is newer than the one it holds.
type QuestLog struct {
	Version int64
	Tracks  []*pb.QuestTrack
	Watches []QuestWatch
	Offers  []QuestOffer
	// Triggers are the entries (kind QuestVisitLandmark or
	// QuestVisitRegion, and the reference) that accept one of the
	// character's TRIGGERABLE quests (P2-B20, ISS-362): a map loop asks the
	// book about an entry only when it is listed here.
	Triggers []QuestWatch
}

// Triggered reports whether entering (kind, ref) accepts a TRIGGERABLE
// quest of the log.
func (l QuestLog) Triggered(kind, ref string) bool {
	for _, w := range l.Triggers {
		if w.Kind == kind && w.Ref == ref {
			return true
		}
	}
	return false
}

// Watching reports whether an unfinished objective waits for (kind, ref).
func (l QuestLog) Watching(kind, ref string) bool {
	for _, w := range l.Watches {
		if w.Kind == kind && w.Ref == ref {
			return true
		}
	}
	return false
}

// QuestWatch is one (kind, reference) an objective waits for. Progress is
// the objective's committed count (an escort resumes from it, P2-A18b).
type QuestWatch struct {
	Kind     string
	Ref      string
	Progress int64
}

// Progress is the committed count of the unfinished objective waiting for
// (kind, ref); the highest when several do, 0 when none.
func (l QuestLog) Progress(kind, ref string) int64 {
	var n int64
	for _, w := range l.Watches {
		if w.Kind == kind && w.Ref == ref {
			n = max(n, w.Progress)
		}
	}
	return n
}

// QuestOffer is one NPC menu quest of the NPC with configured id NPC.
type QuestOffer struct {
	NPC   string
	Entry *pb.NpcQuestEntry
}

// QuestEvent is a committed world fact for the quest objectives that no
// asset transaction carries (a landmark discovery, later interactions,
// mechanics and regions). RootEventID makes it idempotent per objective.
type QuestEvent struct {
	Character   CharacterID
	Kind        string
	Ref         string
	MapID       string
	Amount      int64
	RootEventID string
}

// Quests is the B line's quest book as the world uses it (declared here,
// the adapter over domain/quest is wired in cmd/shj-gameserver). The
// world calls it outside every map loop. Any error is a dependency
// failure.
type Quests interface {
	QuestLog(ctx context.Context, c CharacterID) (QuestLog, error)
	// RecordQuestEvent counts ev in its own transaction; changed reports
	// whether an objective moved.
	RecordQuestEvent(ctx context.Context, ev QuestEvent) (changed bool, err error)
}

// NoQuests is the Quests of a world without the quest book: empty logs,
// nothing counted.
type NoQuests struct{}

var _ Quests = NoQuests{}

// QuestLog implements Quests.
func (NoQuests) QuestLog(context.Context, CharacterID) (QuestLog, error) { return QuestLog{}, nil }

// RecordQuestEvent implements Quests.
func (NoQuests) RecordQuestEvent(context.Context, QuestEvent) (bool, error) { return false, nil }
