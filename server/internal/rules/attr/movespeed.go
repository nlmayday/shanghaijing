package attr

import "github.com/nlmayday/shanghaijing/server/internal/rules/num"

// MinMoveSpeedBonus is the lowest MOVE_SPEED_BONUS: −100%, where the
// effective move speed reaches 0. A slow is a negative bonus source
// (DEC-2026-092; 05 §2.1 比例属性来源可以为负，负的加成即削减), so the
// bonus is the one stat whose value may go below zero.
const MinMoveSpeedBonus = -num.BPSScale

// statFloor is the lowest value of a stat after its caps: the cap row's
// minimum (0 when the row sets none), never below zero except for
// MOVE_SPEED_BONUS, which floors at MinMoveSpeedBonus unless its row sets a
// minimum.
func statFloor(i StatIndex, rowMin int64) int64 {
	if i.ID() == StatMoveSpeedBonus {
		if rowMin == 0 {
			return MinMoveSpeedBonus
		}
		return max(rowMin, MinMoveSpeedBonus)
	}
	return max(rowMin, 0)
}

// moveSpeedIndex is MOVE_SPEED's ordinal.
var moveSpeedIndex, _ = StatMoveSpeed.Index()

// EffectiveMoveSpeed is the move speed after the move speed bonus
// (02_requirements/05 §2.1: MOVE_SPEED_BONUS 作用于基础移动速度):
// MOVE_SPEED × (1 + MOVE_SPEED_BONUS), floored, never below zero, then
// capped by the layer's MOVE_SPEED cap (cap.move_speed.*, the 8 m/s ground
// cap of §10.2; DEC-2026-129①) when the snapshot carries one.
func EffectiveMoveSpeed(s Snapshot) int64 {
	speed, _ := s.Get(StatMoveSpeed)
	bonus, _ := s.Get(StatMoveSpeedBonus)
	v, err := num.MulDiv(speed, num.BPSScale+max(bonus, MinMoveSpeedBonus), num.BPSScale, num.Floor)
	if err != nil {
		return 0
	}
	if s.MoveSpeedCap > 0 {
		v = min(v, s.MoveSpeedCap)
	}
	return max(v, 0)
}
