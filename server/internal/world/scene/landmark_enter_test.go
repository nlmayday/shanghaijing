package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ISS-362（总指挥裁定 2026-12-27）：“发现”与“进入”分开。永久发现记录仍只在第一次走进时请求一次；此后每次
// 从半径外走到半径内（边沿）都算一次进入，但只有内存里的任务日志表明该角色有挂在这个地标上的 TRIGGERABLE
// 任务时，才在循环外交出一次 VISIT_LANDMARK（经 quest.Book 自动接取），否则什么也不做。站在里面不重复；
// 在里面放弃任务后，要走出再走进才重新接取。夹具形状同 SQ107：前置 mq103，接取触发 lm_qh_duanwei。

const duanwei = "lm_qh_duanwei"

type enterRig struct {
	*castRig
	discovered *[]scene.DiscoverRequest
	facts      *[]scene.QuestFact
	version    int64
}

func newEnterRig(t *testing.T) *enterRig {
	t.Helper()
	var got []scene.DiscoverRequest
	var facts []scene.QuestFact
	r := newRecallRig(t, func(c *scene.Config) {
		c.Waystones = []scene.Waystone{{ID: duanwei, Center: waystoneAt, RadiusMM: 3000, Plain: true}}
		c.Discover = func(d scene.DiscoverRequest) { got = append(got, d) }
		c.Quests = &scene.QuestConfig{Record: func(f scene.QuestFact) { facts = append(facts, f) }}
	})
	return &enterRig{castRig: r, discovered: &got, facts: &facts}
}

// log hands the loop a newer quest log: with sq107 TRIGGERABLE on 断尾石
// (mq103 completed, sq107 not accepted) when triggerable, without it
// otherwise (mq103 still open, or sq107 accepted).
func (r *enterRig) log(triggerable bool) {
	r.version++
	l := port.QuestLog{Version: r.version}
	if triggerable {
		l.Triggers = []port.QuestWatch{{Kind: port.QuestVisitLandmark, Ref: duanwei}}
	}
	r.n++
	r.sc.QuestsLoaded(zone.Tick{Seq: r.n, At: r.at()}, 9, l, nil)
}

// in walks into 断尾石's circle from the west, out walks out east, back
// walks in again from the east.
func (r *enterRig) in()   { walk(r.castRig, r.nextSeq(), 0, 30) }
func (r *enterRig) out()  { walk(r.castRig, r.nextSeq(), 0, 40) }
func (r *enterRig) back() { walk(r.castRig, r.nextSeq(), 180_000, 40) }

func (r *enterRig) nextSeq() uint32 { r.seq++; return r.seq }

// stop stops the player where it is (inside the circle after back) and
// checks it stays there.
func (r *enterRig) stop(t *testing.T) {
	t.Helper()
	p := r.pl.Move.Pos()
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: r.nextSeq(),
		ReportedPosition: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}}}})
	if !geom.InCircle(waystoneAt, 3000, r.pl.Move.Pos()) {
		t.Fatalf("stopped outside the circle at %v", r.pl.Move.Pos())
	}
}

func (r *enterRig) wantInside(t *testing.T) {
	t.Helper()
	if !geom.InCircle(waystoneAt, 3000, r.pl.Move.Pos()) {
		t.Fatalf("left the circle: at %v", r.pl.Move.Pos())
	}
}

func (r *enterRig) wantCounts(t *testing.T, discoveries, facts int) {
	t.Helper()
	if len(*r.discovered) != discoveries || len(*r.facts) != facts {
		t.Fatalf("discoveries %+v (want %d), entry facts %+v (want %d) at %v", *r.discovered, discoveries,
			*r.facts, facts, r.pl.Move.Pos())
	}
}

func TestLandmarkReEntryInTheSameStayTriggersTheAccept(t *testing.T) {
	r := newEnterRig(t)
	r.log(false) // mq103 in progress: its first step walks to 断尾石
	r.in()
	r.wantCounts(t, 1, 0) // the discovery (its transaction records the visit itself)
	r.out()
	r.log(true) // mq103 completed in the same stay: sq107 TRIGGERABLE on 断尾石
	r.back()
	r.wantCounts(t, 1, 1)
	f := (*r.facts)[0]
	want := scene.DiscoverRequest{Character: 9, Waystone: duanwei, Plain: true}.RequestID()
	if f.Character != 9 || f.Kind != port.QuestVisitLandmark || f.Ref != duanwei || f.Map != "w01" || f.RootID != want {
		t.Fatalf("entry fact %+v, want root %q", f, want)
	}
}

func TestStandingInsideTheLandmarkPostsNothingMore(t *testing.T) {
	r := newEnterRig(t)
	r.in()
	r.out()
	r.log(true)
	r.back()
	r.stop(t)
	r.wantCounts(t, 1, 1)
	r.ticks(200)
	r.log(true) // a newer log while inside, still TRIGGERABLE (the accept is in flight)
	r.ticks(50)
	r.wantInside(t)
	r.wantCounts(t, 1, 1)
}

func TestEnteringWithoutATriggerableQuestPostsNothing(t *testing.T) {
	r := newEnterRig(t)
	r.log(false)
	r.in()
	r.out()
	r.back()
	r.out()
	r.back()
	r.wantCounts(t, 1, 0)
}

func TestAbandonInsideNeedsAWalkOutBeforeAcceptingAgain(t *testing.T) {
	r := newEnterRig(t)
	r.in()
	r.out()
	r.log(true)
	r.back()
	r.stop(t)
	r.wantCounts(t, 1, 1)
	r.log(false) // sq107 accepted
	r.ticks(10)
	r.log(true) // abandoned while standing inside: TRIGGERABLE again
	r.ticks(100)
	r.wantInside(t)
	r.wantCounts(t, 1, 1)
	r.out()
	r.back()
	r.wantCounts(t, 1, 2)
}

// The first walk-in of a stay with a TRIGGERABLE quest already loaded asks
// for the discovery only: the world records the visit after that
// transaction (travel.go), so no second fact is posted.
func TestFirstWalkInLeavesTheVisitToTheDiscovery(t *testing.T) {
	r := newEnterRig(t)
	r.log(true)
	r.in()
	r.wantCounts(t, 1, 0)
}

// A dead player crossing in (a corpse placed or knocked inside) enters
// nothing.
func TestDeadPlayerEntersNothing(t *testing.T) {
	r := newEnterRig(t)
	r.in()
	r.out()
	r.log(true)
	r.pl.Alive = false
	r.back()
	r.wantCounts(t, 1, 0)
}

// ISS-362 补（总指挥 2026-12-27）：“走到地标”的 ACTIVE 目标（VISIT_LANDMARK watch）同样按进入边沿计数；
// 接取或目标激活时人已站在圈内，在新日志到达时直接计数一次，不按 tick 查。

// logWatching hands the loop a newer log with (watching) or without an
// unfinished objective that walks to 断尾石.
func (r *enterRig) logWatching(watching bool) {
	r.version++
	l := port.QuestLog{Version: r.version}
	if watching {
		l.Watches = []port.QuestWatch{{Kind: port.QuestVisitLandmark, Ref: duanwei}}
	}
	r.n++
	r.sc.QuestsLoaded(zone.Tick{Seq: r.n, At: r.at()}, 9, l, nil)
}

func TestVisitObjectiveAcceptedAfterPassingCountsOnReEntry(t *testing.T) {
	r := newEnterRig(t)
	r.logWatching(false)
	r.in() // passed 断尾石 before the quest: the discovery only
	r.out()
	r.logWatching(true) // the "go to 断尾石" objective accepted outside the circle
	r.wantCounts(t, 1, 0)
	r.back()
	r.wantCounts(t, 1, 1)
	f := (*r.facts)[0]
	if f.Kind != port.QuestVisitLandmark || f.Ref != duanwei ||
		f.RootID != (scene.DiscoverRequest{Character: 9, Waystone: duanwei, Plain: true}).RequestID() {
		t.Fatalf("visit fact %+v", f)
	}
}

func TestVisitObjectiveActivatedInsideCountsOnceAtOnce(t *testing.T) {
	r := newEnterRig(t)
	r.logWatching(false)
	r.in()
	r.out()
	r.back()
	r.stop(t)
	r.wantCounts(t, 1, 0)
	r.logWatching(true) // accepted (or the objective unlocked) while standing inside
	r.wantCounts(t, 1, 1)
	r.logWatching(true) // a newer log still waiting (the record is in flight)
	r.ticks(200)
	r.wantInside(t)
	r.wantCounts(t, 1, 1)
}

// A newer log whose landmark objective was already waiting is not a new
// activation: standing inside counts nothing more.
func TestVisitObjectiveAlreadyWaitingCountsNothingInside(t *testing.T) {
	r := newEnterRig(t)
	r.logWatching(true)
	r.in() // first walk-in: the discovery records the visit itself
	r.stop(t)
	r.logWatching(true)
	r.ticks(50)
	r.wantCounts(t, 1, 0)
}

// Outside every circle a new objective counts nothing.
func TestVisitObjectiveActivatedOutsideCountsNothing(t *testing.T) {
	r := newEnterRig(t)
	r.ticks(2)
	r.logWatching(true)
	r.ticks(5)
	r.wantCounts(t, 0, 0)
}
