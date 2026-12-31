package main

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/botpolicy"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"google.golang.org/protobuf/proto"
)

// actor is one bot of the hunt-and-loot script and the asset suites
// (P2-D11): the session, the asset cache the chapter suite keeps
// (ch1State: bag, warehouse, wallets, ground drops, NPC entities, shop
// view), the mover, the class's cast plan, and every answer to its asset
// commands and queries by request_id.
type actor struct {
	e   *env
	d   *lootData
	s   *session
	c   *ch1State
	br  *brain
	log *slog.Logger

	bagCap   uint32
	fullSeen int // full asset views received
	viewAt   time.Time
	// wantViews: a pickup succeeded; its result view lacks the derived
	// fields, so the next think step asks for full views.
	wantViews bool
	results   map[string][]*pb.AssetCommandResult
	queries   map[string][]*pb.AssetResultQueryReply
	preview   *pb.ShopSellPreview
	mp        int64

	plan       botpolicy.Plan
	planAt     time.Time
	castSkill  map[string]string // cast request_id -> skill
	heldUntil  map[string]int64  // skill -> world ms it is held back to
	loadoutAt  time.Time
	unreachLog time.Time
}

// Actor tuning (test-tool values).
const (
	viewRequestGap = 5 * time.Second // between two full asset view requests
	planRefresh    = 5 * time.Second // the cast plan is rebuilt this often
	answerQuiet    = 2 * time.Second // replays: answers have stopped this long
)

func newActor(e *env, d *lootData, s *session, log *slog.Logger) *actor {
	a := &actor{e: e, d: d, s: s, c: newCh1State(), br: newBrain("route", false, e.nv, s.cfg.seed, 0), log: log,
		results: map[string][]*pb.AssetCommandResult{}, queries: map[string][]*pb.AssetResultQueryReply{},
		castSkill: map[string]string{}, heldUntil: map[string]int64{}}
	a.br.basicInterval = e.basicInterval[s.st.classID]
	s.onFrame = a.onFrame
	s.safeZone = e.safeZoneFn()
	return a
}

func (a *actor) onFrame(m inbound) {
	a.c.apply(m)
	switch p := m.env.GetPayload().(type) {
	case *pb.Envelope_WorldSnapshot:
		a.mp = p.WorldSnapshot.GetSelf().GetMp()
		if a.br.basicInterval == 0 {
			a.br.basicInterval = a.e.basicInterval[p.WorldSnapshot.GetSelf().GetClassId()]
		}
	case *pb.Envelope_WorldTickUpdate:
		a.onEvents(p.WorldTickUpdate.GetEvents())
	case *pb.Envelope_AssetCommandResult:
		r := p.AssetCommandResult
		if r.GetRequestId() == "" { // keyed by the envelope's request_id
			r = proto.Clone(r).(*pb.AssetCommandResult)
			r.RequestId = m.env.GetRequestId()
		}
		a.noteResult(r)
	case *pb.Envelope_AssetViewSync:
		a.noteViews(p.AssetViewSync)
	case *pb.Envelope_AssetResultQueryReply:
		q := p.AssetResultQueryReply
		a.queries[q.GetRequestId()] = append(a.queries[q.GetRequestId()], q)
	case *pb.Envelope_ShopSellPreview:
		a.preview = p.ShopSellPreview
	case *pb.Envelope_Error:
		if sk, ok := a.castSkill[m.env.GetRequestId()]; ok {
			a.heldUntil[sk] = a.s.serverNowMs() + skillBackoff.Milliseconds()
		}
	}
}

func (a *actor) onEvents(evs []*pb.WorldEvent) {
	for _, ev := range evs {
		if d := ev.GetEntityDied(); d != nil && d.GetKillerEntityId() == a.s.st.self && a.s.st.self != 0 {
			a.s.stats.count("loot.kill")
		}
		if g := ev.GetGroundDropUpsert(); g != nil {
			a.s.stats.count("loot.drop_seen")
			if g.GetOwnedByYou() {
				a.s.stats.count("loot.drop_own")
			}
		}
		if r := ev.GetResourceSync(); r != nil && r.GetEntityId() == a.s.st.self && r.GetMpMax() > 0 {
			a.mp = r.GetMp() // only the private sync carries MP (world_combat.proto)
		}
	}
}

// noteResult keeps an asset command's answer by request_id; a successful
// pickup asks for fresh views.
func (a *actor) noteResult(r *pb.AssetCommandResult) {
	a.results[r.GetRequestId()] = append(a.results[r.GetRequestId()], r)
	a.noteViews(r.GetViews())
	if r.GetOperation() == pb.AssetOperation_ASSET_OPERATION_PICKUP && r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS {
		a.wantViews = true
	}
}

func (a *actor) noteViews(v *pb.AssetViewSync) {
	if v == nil {
		return
	}
	if v.GetFull() {
		a.fullSeen++
	}
	for _, cv := range v.GetContainers() {
		if cv.GetKind() == pb.ContainerKind_CONTAINER_KIND_BAG {
			a.bagCap = cv.GetCapacity()
		}
	}
}

// bagUsed is the number of occupied bag slots in the last bag view.
func (a *actor) bagUsed() uint32 { return uint32(len(a.c.slots[pb.ContainerKind_CONTAINER_KIND_BAG])) }

func (a *actor) bagFull() bool { return bagFull(a.bagCap, a.bagUsed()) }

// requestViews asks for every asset view (paced by viewRequestGap unless
// forced).
func (a *actor) requestViews(now time.Time, force bool) {
	if !force && now.Sub(a.viewAt) < viewRequestGap {
		return
	}
	a.viewAt = now
	a.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{}}})
}

// step is one think step of a scripted run: it returns true when done.
type step func(now time.Time) bool

// run handles frames and calls st every think step until it is done, the
// connection closes, ctx ends or the timeout passes.
func (a *actor) run(ctx context.Context, timeout time.Duration, st step) error {
	t := time.NewTicker(thinkEvery)
	defer t.Stop()
	end := time.Now().Add(timeout)
	seen := len(a.s.corrections)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-a.s.c.in:
			a.s.handle(m)
		case <-a.s.c.closed:
			a.s.drain()
			return fmt.Errorf("%w: %v (notice %s)", errConnClosed, a.s.c.closeErr(), a.s.disconnected)
		case now := <-t.C:
			if len(a.s.corrections) != seen {
				seen = len(a.s.corrections)
				a.br.correct(a.s, now)
			}
			if st(now) {
				return nil
			}
			if now.After(end) {
				return fmt.Errorf("timeout after %v", timeout)
			}
		}
	}
}

// loadViews requests the full asset views and waits for them.
func (a *actor) loadViews(ctx context.Context) error {
	want := a.fullSeen + 1
	a.requestViews(time.Now(), true)
	return a.run(ctx, 15*time.Second, func(time.Time) bool { return a.fullSeen >= want })
}

// awaitResult waits for the first answer to request rid.
func (a *actor) awaitResult(ctx context.Context, rid string, timeout time.Duration) (*pb.AssetCommandResult, error) {
	if err := a.run(ctx, timeout, func(time.Time) bool { return len(a.results[rid]) > 0 }); err != nil {
		return nil, fmt.Errorf("等结果 %s：%w", rid, err)
	}
	return a.results[rid][0], nil
}

// query asks for the result of rid and waits for the reply.
func (a *actor) query(ctx context.Context, rid string) (*pb.AssetResultQueryReply, error) {
	n := len(a.queries[rid])
	a.s.c.send(queryEnvelope(rid))
	if err := a.run(ctx, 15*time.Second, func(time.Time) bool { return len(a.queries[rid]) > n }); err != nil {
		return nil, fmt.Errorf("查询 %s：%w", rid, err)
	}
	return a.queries[rid][n], nil
}

// npcAt is the entity and position of npc when in view, else its stand.
func (a *actor) npcAt(st lootStand) (uint64, geom.Pt) {
	ent := a.c.npcEntity[st.npc]
	if v := a.s.st.entities[ent]; ent != 0 && v != nil {
		return ent, v.pos
	}
	return 0, st.pos
}

// goNear walks to within reach of p; true once there.
func (a *actor) goNear(p geom.Pt, within int64, now time.Time) bool {
	mv := &a.br.mv
	if geom.Dist2(a.s.st.pos, p) <= within*within {
		mv.halt(a.s)
		return true
	}
	if mv.moving {
		if geom.Dist2(mv.goal, p) <= within*within {
			mv.advance(a.s, now)
			return false
		}
		mv.halt(a.s)
	}
	for _, q := range approachPoints(p, within) {
		if a.e.nv.m.Standable(q) && mv.start(a.s, a.e.nv, q, now) {
			return false
		}
	}
	if now.Sub(a.unreachLog) > unreachableNote {
		a.unreachLog = now
		a.s.stats.count("warn.unreachable")
		a.log.Debug("目标不可达", "goal", ptM(p), "pos", ptM(a.s.st.pos))
	}
	return false
}

// ---- fighting

// refreshPlan rebuilds the class's cast plan from the server's skills.
func (a *actor) refreshPlan(now time.Time) {
	if now.Sub(a.planAt) < planRefresh {
		return
	}
	a.planAt = now
	infos := make([]botpolicy.SkillInfo, 0, len(a.c.skills))
	for _, d := range a.c.skills {
		infos = append(infos, botpolicy.SkillInfoOf(d))
	}
	p, err := botpolicy.ClassPlan(a.s.st.classID, infos, a.c.equipped, a.s.st.basicSkill)
	if err != nil {
		a.s.stats.count("warn.no_class_plan")
		p = botpolicy.Plan{Class: a.s.st.classID}
	}
	a.plan = p
}

// attack casts on monster id the class plan's next skill, or the basic
// attack when the plan has nothing castable.
func (a *actor) attack(id uint64, now time.Time) {
	m := a.s.castTarget(id)
	if m == nil {
		a.br.target = 0 // gone, dead or refused: no cast, the caller picks another
		return
	}
	a.refreshPlan(now)
	if len(a.s.pendingCast) > 0 {
		a.br.attack(a.s, id) // clears unanswered casts
		return
	}
	if a.s.serverNowMs() < a.s.st.lockEnd+castMarginMs {
		return // in recovery: nothing goes out, the server would buffer it
	}
	st := botpolicy.CastState{Now: a.s.serverNowMs(), ReadyAt: a.s.st.readyAt, HeldUntil: a.heldUntil, MP: a.mp,
		HPPct: 100, DistMm: botpolicy.Isqrt(geom.Dist2(a.s.st.pos, m.pos)), Skills: map[string]botpolicy.SkillInfo{}}
	if a.c.hpMax > 0 {
		st.HPPct = a.s.st.hp * 100 / a.c.hpMax
	}
	for id, d := range a.c.skills {
		st.Skills[id] = botpolicy.SkillInfoOf(d)
	}
	skill, onSelf := a.plan.Next(st)
	if skill == "" || now.Before(a.s.retryAt) {
		a.br.attack(a.s, id)
		return
	}
	target, at := id, m.pos
	if onSelf {
		target, at = a.s.st.self, a.s.st.pos
	} else if !withinCastReach(a.s.st.pos, m.pos, a.skillRange(skill)) {
		a.br.attack(a.s, id) // the skill would be refused out of range: basic attack instead
		return
	}
	if !a.s.st.skillReady(skill, a.s.serverNowMs()) {
		return
	}
	a.cast(skill, target, at)
}

// skillRange is the range in mm of a skill the bot knows, 0 when unknown.
func (a *actor) skillRange(skill string) int64 {
	if d := a.c.skills[skill]; d != nil {
		return int64(d.GetRangeMm())
	}
	if skill == a.s.st.basicSkill {
		return a.s.st.basicRange
	}
	return 0
}

func (a *actor) cast(skill string, target uint64, at geom.Pt) {
	s := a.s
	s.castSeq++
	s.pendingCast[s.castSeq] = time.Now()
	rid := requestID()
	s.castReq[rid] = s.castSeq
	s.noteCast(rid, s.newCastCtx(castPathActor, skill, target, a.skillRange(skill)))
	a.castSkill[rid] = skill
	s.stats.count("cast.plan." + skill)
	s.c.send(&pb.Envelope{RequestId: rid, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: s.castSeq, SkillId: skill, TargetEntityId: target, TargetPosition: vec(at), Facing: &pb.Direction{AngleMdeg: facing(s.st.pos, at)}}}})
}

// fixLoadout fills empty active slots with unlocked skills, as a player
// does when a node unlocks one (at most once per loadoutGap).
func (a *actor) fixLoadout(now time.Time) {
	if now.Sub(a.loadoutAt) < loadoutGap || len(a.c.equipped) == 0 {
		return
	}
	a.loadoutAt = now
	next, changed := fillLoadout(a.c.equipped, a.c.skills, a.s.st.basicSkill)
	if changed {
		a.s.sendAsset(&pb.AssetCommand{Operation: pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET,
			Body: &pb.AssetCommand_SkillLoadoutSet{SkillLoadoutSet: &pb.SkillLoadoutSet{EquippedSkillIds: next}}})
	}
}

// ---- asset facts

// wearable is a bag piece the character can wear in a slot nothing
// occupies (classes and node as the server lists them), or nil.
func (a *actor) wearable() *pb.ItemInstanceView {
	worn := map[string]bool{}
	for _, it := range a.c.items {
		if it.GetLocation() == pb.ItemLocation_ITEM_LOCATION_EQUIPPED {
			worn[it.GetSlotId()] = true
		}
	}
	var best *pb.ItemInstanceView
	for _, it := range a.c.items {
		if it.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || it.GetItemClass() != pb.ItemClass_ITEM_CLASS_EQUIPMENT ||
			it.GetSlotId() == "" || worn[it.GetSlotId()] ||
			it.GetPendingRequestId() != "" || max(it.GetRequiredRealmNode(), it.GetNode()) > a.c.node ||
			(len(it.GetAllowedClassIds()) > 0 && !slices.Contains(it.GetAllowedClassIds(), a.s.st.classID)) {
			continue
		}
		if best == nil || it.GetInstanceId() < best.GetInstanceId() {
			best = it
		}
	}
	return best
}

// holdings is what the suites compare before and after a command: the
// spirit stone balance, the bag's item count (instances plus stack
// amounts, quest container included) and each item's location.
type holdings struct {
	wallet int64
	bag    int64
	loc    map[string]pb.ItemLocation
}

func (a *actor) holdings() holdings {
	h := holdings{loc: map[string]pb.ItemLocation{}}
	if w, ok := a.c.wallets[a.d.stoneWallet]; ok {
		h.wallet = w.GetBalance()
	}
	inBag := func(l pb.ItemLocation) bool { return l == pb.ItemLocation_ITEM_LOCATION_BAG }
	for id, it := range a.c.items {
		h.loc[id] = it.GetLocation()
		if inBag(it.GetLocation()) {
			h.bag++
		}
	}
	for id, st := range a.c.stacks {
		h.loc[id] = st.GetLocation()
		if inBag(st.GetLocation()) {
			h.bag += st.GetAmount()
		}
	}
	return h
}

func (h holdings) minus(b holdings) assetDelta {
	return assetDelta{wallet: h.wallet - b.wallet, items: h.bag - b.bag}
}
