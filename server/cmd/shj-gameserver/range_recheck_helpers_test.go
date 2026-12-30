//go:build shjrange

package main

import (
	"github.com/nlmayday/shanghaijing/server/cmd/internal/botpolicy"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Helpers of the range recheck bot: the policy lives in botpolicy (shared
// with the dev host's shj-bot elite recheck, with its unit tests there).

const dodgeMarginMM = botpolicy.DodgeMarginMM

func dodgePoint(w combat.Shape, me geom.Pt, margin int64) (geom.Pt, bool) {
	return botpolicy.DodgePoint(w, me, margin)
}

func approachPoint(me, tgt geom.Pt, reach int64) geom.Pt {
	return botpolicy.ApproachPoint(me, tgt, reach)
}

func nextSkill(bar []string, readyAt, heldUntil map[string]int64, now int64) string {
	return botpolicy.NextSkill(bar, readyAt, heldUntil, now)
}

func medianMs(ds []int64) int64 { return botpolicy.MedianMs(ds) }

func isqrt(v int64) int64 { return botpolicy.Isqrt(v) }

func angleTo(a, b geom.Pt) uint32 { return botpolicy.AngleTo(a, b) }

func shapeOf(w *pb.WarningShape) combat.Shape { return botpolicy.ShapeOf(w) }
