package matrix

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
)

// legacyFingerprint is the digest of every 8×8 near-start duel of the
// standard builds over seeds 1–3, taken on the kernel before P1-A21 gave it
// positions. A scenario without Space is the P0 kernel: P1-A21's regression
// requirement is that its event logs and results stay byte for byte the
// same, so this digest must never change through position work. It is
// retaken only for a ruled change of the rules themselves: P2-F03 (总指挥
// 2026-12-30) lets 蚀骨引 go from one 毒蚀 layer (timeline MinStacks 3 → 1;
// was 943fa9892cbad933e820f06e5695fb3538c101a10871fc19a632b4bef11cf0ca,
// which the old formal_manuals.json still reproduces). P2-F03b (总指挥
// 2026-12-30) gives 还阳印's shield duration_ms 5000 (placeholder): only the
// shield's ExpiresAt in the logged target state changes, no damage, heal,
// end, duration or breakdown of any duel (was
// 3c90425aa09d23c7bf9617b37c72cb35d94c7784873eddf024618edbf6e1ffea).
const legacyFingerprint = "4e3d9bfd63c68c5dfc6f00973c254d009813999a904cc544b9d705bd8e53bdb0"

// fingerprintEvent writes the fields of an event that existed before
// P1-A21 (fields added later stay zero in a scenario without Space and are
// left out, so the digest only sees the old content).
func fingerprintEvent(h hash.Hash, e timeline.Event) {
	line := fmt.Sprintf("%d|%d|%s|%s|%s|%s|%s|%+v|%+v|%+v|%+v|%+v\n", e.At, e.Seq, e.Kind, e.Source, e.Target, e.Skill, e.Note,
		e.Hit, e.Damage, e.Heal, e.Shield, e.Control)
	_, _ = io.WriteString(h, laterZeroFields.Replace(line))
}

// laterZeroFields are the zero values of combat fields added after the
// digest was taken (P2-A06 damage sharing): a scenario without sharing
// prints them as zero, and they are cut out so the digest sees the old
// content only.
var laterZeroFields = strings.NewReplacer(" Transfer:false", "", " Transferred:0", "", " TransferBPS:0", "")

func fingerprintResult(h hash.Hash, r timeline.Result) {
	for _, e := range r.Events {
		fingerprintEvent(h, e)
	}
	fmt.Fprintf(h, "end %s %d %d %s\n", r.EndReason, r.Duration, r.WinnerSide, r.ReplayID)
	for _, b := range r.Breakdown {
		fmt.Fprintf(h, "bd %s %d %d %d %d %v %+v\n", b.CombatantID, b.TotalDamage, b.TotalHealing, b.ResourceSpent, b.ControlApplied, b.DamageBySource, b.Metrics)
	}
}

func TestLegacyNearStartUnchanged(t *testing.T) {
	d := newDuelRig(t)
	ms := []build.ManualID{"SHA", "QING", "JIN", "XUE", "DU", "HUI", "QI", "FENG"}
	h := sha256.New()
	for _, x := range ms {
		for _, y := range ms {
			for seed := uint64(1); seed <= 3; seed++ {
				fingerprintResult(h, d.run(t, d.side(t, x, "a", 0), d.side(t, y, "b", 1), seed))
			}
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != legacyFingerprint {
		t.Fatalf("near-start duels changed: digest %s, want %s (P1-A21 regression: a scenario without Space must stay byte for byte the same)", got, legacyFingerprint)
	}
}
