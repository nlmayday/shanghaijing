package main

import (
	"fmt"
	"hash/fnv"
	"slices"
	"sort"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ch1Event is a fact the recorder counts.
type ch1Event struct {
	at     time.Time
	kill   string // monster template the bot killed
	cult   int64
	source pb.SourceClass
	death  bool
	// killDur is the time from the bot's first damage to the kill (timed
	// only when that first damage was seen).
	killDur time.Duration
	timed   bool
	// hits are the damage the bot took in the last deathWindow (deaths).
	hits []ch1Hit
	// approach is the time from going for the target to the first damage;
	// chase and away are, within the kill time, the time spent closing in
	// and on something else; attackers are the distinct entities that hit
	// the bot during the kill time.
	approach, chase, away time.Duration
	attackers             int
	// stone is a pushed quest-sourced wallet gain of currency (side quest
	// rewards delivered without a hand-in).
	stone    int64
	currency string
}

// deathWindow is how far back a death's damage sources are collected.
const deathWindow = 10 * time.Second

// ch1Hit is damage the bot took.
type ch1Hit struct {
	at       time.Time
	template string
	skill    string
	hp       int64
}

// ch1Warning is a hostile telegraph the bot stands in.
type ch1Warning struct {
	shape    *pb.WarningShape
	commitAt int64 // server Unix ms
	caster   uint64
	heavy    bool
}

// ch1Reply is a server answer to one of the bot's requests.
type ch1Reply struct {
	requestID string
	op        string
	ok        bool
	code      pb.ErrorCode
	grants    []string // what a successful command handed out (ref_id×amount)
	// cult is the cultivation among the grants: the grant line without a
	// ref_id (items and currencies carry theirs).
	cult int64
	// byRef sums the other grant lines per ref_id (items, currencies).
	byRef map[string]int64
}

// ch1State is what the chapter suite tracks beyond worldState: the
// tutorial step, the quest tracker, cultivation, the entities' templates
// and NPC IDs, the bag, and the answers to its requests. All of it is the
// server's; the bot judges nothing itself.
type ch1State struct {
	self      uint64
	tutorial  *pb.TutorialStep
	quests    map[string]*pb.QuestTrack
	node      uint32
	cult      int64
	cultReq   int64
	tmpl      map[uint64]string
	rank      map[uint64]pb.MonsterRank
	npcEntity map[string]uint64
	items     map[string]*pb.ItemInstanceView
	equipped  []string
	skills    map[string]*pb.SkillDisplay
	inCombat  bool
	leavesAt  int64 // server Unix ms the combat state ends (0: unknown)
	hpMax     int64
	hitBy     uint64               // the last entity that damaged the bot
	hitAt     time.Time            // and when
	hurt      []ch1Hit             // damage taken in the last deathWindow
	firstHit  map[uint64]time.Time // when the bot first damaged each target
	menus     []*pb.NpcServiceMenu
	replies   []ch1Reply
	warnings  []ch1Warning
	events    []ch1Event
	mapChange string
	drops     map[string]*pb.GroundDrop
	pickupMm  int64 // WorldSnapshot.pickup_range_mm
	stacks    map[string]*pb.StackView
	shop      *pb.ShopView // the last shop view, until the bot uses it
	wallets   map[string]*pb.WalletView
	// viewWarns are asset view anomalies for the bot to log (the state
	// has no logger).
	viewWarns []string
	// combatExits counts the server's "out of combat" states (SelfCombatState
	// with in_combat false).
	combatExits int
	// slots are the item and stack IDs each container's last view listed.
	slots map[pb.ContainerKind]map[string]bool
	// acc is the kill attribution per target the bot has damaged; engaged
	// is when the bot first went for each target.
	acc     map[uint64]*killAccT
	engaged map[uint64]time.Time
	// side quest facts (ch1_side_state.go): ordered groups' done markers
	// (InteractReceipt.group), personal units (ENTITY_FLAG_PERSONAL), the
	// running observe channel and its outcomes, quests the tracker
	// dropped, and wallet entries already seen.
	groups                     map[string][]string
	personal                   map[uint64]bool
	observing                  uint64
	observeDone, observeBroken int
	removed                    []string
	walletSeen                 map[int64]bool
}

func newCh1State() *ch1State {
	return &ch1State{quests: map[string]*pb.QuestTrack{}, tmpl: map[uint64]string{}, rank: map[uint64]pb.MonsterRank{},
		npcEntity: map[string]uint64{}, items: map[string]*pb.ItemInstanceView{}, skills: map[string]*pb.SkillDisplay{},
		drops: map[string]*pb.GroundDrop{}, firstHit: map[uint64]time.Time{}, stacks: map[string]*pb.StackView{},
		wallets: map[string]*pb.WalletView{}, slots: map[pb.ContainerKind]map[string]bool{}, acc: map[uint64]*killAccT{}, engaged: map[uint64]time.Time{},
		groups: map[string][]string{}, personal: map[uint64]bool{}, walletSeen: map[int64]bool{}}
}

// questList is the tracker in track order.
func (c *ch1State) questList() []*pb.QuestTrack {
	out := make([]*pb.QuestTrack, 0, len(c.quests))
	for _, q := range c.quests {
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GetTrackOrder() != out[j].GetTrackOrder() {
			return out[i].GetTrackOrder() < out[j].GetTrackOrder()
		}
		return out[i].GetQuestId() < out[j].GetQuestId()
	})
	return out
}

// signature changes whenever the character makes progress.
func (c *ch1State) signature() uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%d|%d|", c.tutorial.GetStepId(), c.node, c.cult)
	for _, q := range c.questList() {
		fmt.Fprintf(h, "%s:%d;", q.GetQuestId(), q.GetState())
		for _, o := range q.GetObjectives() {
			fmt.Fprintf(h, "%s=%d,", o.GetObjectiveId(), o.GetCurrent())
		}
	}
	return h.Sum64()
}

// apply is the session's onFrame hook.
func (c *ch1State) apply(m inbound) {
	switch p := m.env.GetPayload().(type) {
	case *pb.Envelope_WorldSnapshot:
		c.applySnapshot(p.WorldSnapshot)
	case *pb.Envelope_WorldTickUpdate:
		c.applyTick(p.WorldTickUpdate, m.at)
	case *pb.Envelope_NpcServiceMenu:
		c.menus = append(c.menus, p.NpcServiceMenu)
	case *pb.Envelope_InteractReceipt:
		r := p.InteractReceipt
		c.applyGroup(r.GetGroup())
		c.replies = append(c.replies, ch1Reply{requestID: m.env.GetRequestId(), op: "INTERACT " + r.GetMarkerId(), ok: r.GetAccepted(), code: r.GetErrorCode()})
	case *pb.Envelope_AssetCommandResult:
		r := p.AssetCommandResult
		c.applyViews(r.GetViews())
		for _, w := range r.GetViews().GetWalletEntries() { // the result's grants count them
			c.walletSeen[w.GetEntryId()] = true
		}
		var grants []string
		var cult int64
		byRef := map[string]int64{}
		for _, g := range r.GetGrants() {
			grants = append(grants, fmt.Sprintf("%s×%d", g.GetRefId(), g.GetAmount()))
			if g.GetRefId() == "" {
				cult += g.GetAmount()
			} else {
				byRef[g.GetRefId()] += g.GetAmount()
			}
		}
		c.replies = append(c.replies, ch1Reply{requestID: r.GetRequestId(), op: r.GetOperation().String(),
			ok: r.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS, code: r.GetErrorCode(), grants: grants, cult: cult, byRef: byRef})
	case *pb.Envelope_AssetViewSync:
		c.applyViews(p.AssetViewSync)
		c.applyWalletEntries(p.AssetViewSync, m.at)
	case *pb.Envelope_Error:
		c.replies = append(c.replies, ch1Reply{requestID: m.env.GetRequestId(), op: "ERROR", code: p.Error.GetCode()})
	case *pb.Envelope_ShopView:
		c.shop = p.ShopView
	case *pb.Envelope_MapTransferNotice:
		c.mapChange = p.MapTransferNotice.GetTargetMapId()
	}
}

func (c *ch1State) applySnapshot(w *pb.WorldSnapshot) {
	self := w.GetSelf()
	c.self, c.node, c.hpMax = self.GetEntityId(), self.GetRealmNode(), self.GetHpMax()
	c.tutorial = self.GetTutorial().GetStep()
	c.quests = map[string]*pb.QuestTrack{}
	for _, q := range self.GetQuests() {
		c.quests[q.GetQuestId()] = q
	}
	if cs := self.GetCultivation(); cs != nil {
		c.setCultivation(cs)
	}
	c.setSkills(self.GetSkills(), self.GetEquippedSkillIds())
	c.inCombat, c.leavesAt = self.GetInCombat(), self.GetLeavesCombatAtUnixMs()
	c.warnings = nil
	c.groups, c.observing = map[string][]string{}, 0 // group and observe state live only on the map
	c.pickupMm = int64(w.GetPickupRangeMm())
	c.drops = map[string]*pb.GroundDrop{}
	for _, g := range w.GetGroundDrops() {
		c.drops[g.GetDropId()] = g
	}
	for _, e := range w.GetVisible() {
		c.enter(e)
	}
}

func (c *ch1State) setCultivation(cs *pb.CultivationState) {
	c.cult, c.cultReq = cs.GetCultivation(), cs.GetCultivationRequired()
	if cs.GetRealmNode() > 0 {
		c.node = cs.GetRealmNode()
	}
}

func (c *ch1State) setSkills(sk []*pb.SkillDisplay, equipped []string) {
	c.skills = map[string]*pb.SkillDisplay{}
	for _, s := range sk {
		c.skills[s.GetSkillId()] = s
	}
	c.equipped = append([]string(nil), equipped...)
}

func (c *ch1State) enter(e *pb.EntityAppearance) {
	id := e.GetRef().GetEntityId()
	if e.GetTemplateId() != "" {
		c.tmpl[id] = e.GetTemplateId()
	}
	c.rank[id] = e.GetRank()
	c.notePersonal(e)
	if e.GetNpcId() != "" {
		c.npcEntity[e.GetNpcId()] = id
	}
}

func (c *ch1State) applyTick(u *pb.WorldTickUpdate, at time.Time) {
	for _, e := range u.GetEntered() {
		c.enter(e)
	}
	for _, ev := range u.GetEvents() {
		c.applyEvent(ev, at)
	}
}

func (c *ch1State) applyEvent(ev *pb.WorldEvent, at time.Time) {
	if c.applyChannel(ev) {
		return
	}
	switch e := ev.GetEvent().(type) {
	case *pb.WorldEvent_QuestTrackerUpdate:
		c.applyTracker(e.QuestTrackerUpdate)
	case *pb.WorldEvent_TutorialStepUpdate:
		c.tutorial = e.TutorialStepUpdate.GetStep()
	case *pb.WorldEvent_CultivationChanged:
		c.setCultivation(e.CultivationChanged.GetState())
		if d := e.CultivationChanged.GetDelta(); d != 0 {
			c.events = append(c.events, ch1Event{at: at, cult: d, source: e.CultivationChanged.GetSourceClass()})
		}
	case *pb.WorldEvent_RealmNodeChanged:
		c.node = e.RealmNodeChanged.GetToNode()
		if st := e.RealmNodeChanged.GetState(); st != nil {
			c.setCultivation(st)
		}
	case *pb.WorldEvent_SelfSkillsChanged:
		c.setSkills(e.SelfSkillsChanged.GetSkills(), e.SelfSkillsChanged.GetEquippedSkillIds())
	case *pb.WorldEvent_SelfCombatState:
		c.inCombat, c.leavesAt = e.SelfCombatState.GetInCombat(), e.SelfCombatState.GetLeavesCombatAtUnixMs()
		if !c.inCombat {
			c.combatExits++
		}
	case *pb.WorldEvent_EntityDied:
		d := e.EntityDied
		if d.GetEntityId() == c.self && c.self != 0 {
			c.events = append(c.events, ch1Event{at: at, death: true, hits: c.recentHits(at)})
			c.hurt = nil
		} else if d.GetKillerEntityId() == c.self && c.self != 0 {
			c.events = append(c.events, c.killEvent(d.GetEntityId(), at))
		}
		c.forget(d.GetEntityId())
	case *pb.WorldEvent_CastStarted:
		c.applyCast(e.CastStarted)
	case *pb.WorldEvent_GroundDropUpsert:
		c.drops[e.GroundDropUpsert.GetDropId()] = e.GroundDropUpsert
	case *pb.WorldEvent_GroundDropRemoved:
		delete(c.drops, e.GroundDropRemoved.GetDropId())
	case *pb.WorldEvent_ResourceSync:
		if e.ResourceSync.GetEntityId() == c.self && e.ResourceSync.GetHpMax() > 0 {
			c.hpMax = e.ResourceSync.GetHpMax()
		}
	case *pb.WorldEvent_DamageDealt:
		d := e.DamageDealt
		if d.GetTargetEntityId() == c.self && c.self != 0 && d.GetSourceEntityId() != c.self {
			c.hitBy, c.hitAt = d.GetSourceEntityId(), at
			for id := range c.firstHit {
				c.killAcc(id).attackers[d.GetSourceEntityId()] = true
			}
			c.hurt = append(c.recentHits(at), ch1Hit{at: at, template: c.templateOf(d.GetSourceEntityId()), skill: d.GetSkillId(), hp: d.GetHpDamage()})
		} else if d.GetSourceEntityId() == c.self && c.self != 0 && d.GetTargetEntityId() != c.self {
			if _, ok := c.firstHit[d.GetTargetEntityId()]; !ok {
				c.firstHit[d.GetTargetEntityId()] = at
			}
		}
	}
}

// recentHits are the damage taken within deathWindow before at.
func (c *ch1State) recentHits(at time.Time) []ch1Hit {
	var out []ch1Hit
	for _, h := range c.hurt {
		if at.Sub(h.at) <= deathWindow {
			out = append(out, h)
		}
	}
	return out
}

func (c *ch1State) templateOf(id uint64) string {
	if t := c.tmpl[id]; t != "" {
		return t
	}
	return "?"
}

// applyCast keeps hostile telegraphs (monster casts with a warning area)
// until their commit point; the bot steps out of those it stands in.
func (c *ch1State) applyCast(cs *pb.CastStarted) {
	if cs.GetCasterEntityId() == c.self || cs.GetWarning() == nil {
		return
	}
	if c.tmpl[cs.GetCasterEntityId()] == "" { // only monsters carry a template
		return
	}
	c.warnings = append(c.warnings, ch1Warning{shape: cs.GetWarning(), commitAt: cs.GetCommitAtUnixMs(),
		caster: cs.GetCasterEntityId(), heavy: cs.GetHeavy()})
}

// applyViews keeps the asset cache (the AssetViewSync contract, 总指挥
// 2026-12-27): full = true replaces whole only the kinds kinds_included
// lists and keeps the rest; full = false overwrites by ID and keeps
// whatever it does not carry (no wallets, or only wallet_entries, leaves
// the balance). A full view without kinds_included is queued as a
// warning and its kinds are not replaced. A container view (in a full or
// an incremental view) lists all its occupied slots, so an item that
// leaves its container without a removed_item_ids entry (a used-up stack:
// ITEM_USE answers with the bag only) is dropped by applySlots.
func (c *ch1State) applyViews(v *pb.AssetViewSync) {
	if v == nil {
		return
	}
	if v.GetFull() && len(v.GetKindsIncluded()) == 0 {
		c.viewWarns = append(c.viewWarns, "整份资产视图（full=true）没带 kinds_included：按增量处理，缓存不清空")
	}
	if v.GetFull() && slices.Contains(v.GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS) {
		c.items = map[string]*pb.ItemInstanceView{}
		c.stacks = map[string]*pb.StackView{}
		c.slots = map[pb.ContainerKind]map[string]bool{}
	}
	defer c.applySlots(v.GetContainers())
	if v.GetFull() && slices.Contains(v.GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS) {
		c.wallets = map[string]*pb.WalletView{}
	}
	for _, it := range v.GetItems() {
		c.items[it.GetInstanceId()] = it
	}
	for _, st := range v.GetStacks() {
		c.stacks[st.GetStackId()] = st
	}
	for _, w := range v.GetWallets() {
		c.wallets[w.GetCurrencyId()] = w
	}
	for _, id := range v.GetRemovedItemIds() {
		delete(c.items, id)
		delete(c.stacks, id)
	}
}

// applySlots takes each listed container's occupied slots as the truth:
// an ID the container held before, no longer lists and no other known
// container holds has left the visible containers.
func (c *ch1State) applySlots(containers []*pb.ContainerView) {
	var gone []string
	for _, cv := range containers {
		now := map[string]bool{}
		for _, s := range cv.GetSlots() {
			now[s.GetItemId()] = true
		}
		for id := range c.slots[cv.GetKind()] {
			if !now[id] {
				gone = append(gone, id)
			}
		}
		c.slots[cv.GetKind()] = now
	}
	for _, id := range gone {
		if !c.inSomeContainer(id) {
			delete(c.items, id)
			delete(c.stacks, id)
		}
	}
}

func (c *ch1State) inSomeContainer(id string) bool {
	for _, ids := range c.slots {
		if ids[id] {
			return true
		}
	}
	return false
}

// ownDrop is the bot's own ground drop nearest to p (the tutorial weapon
// lies on the ground until picked up, ISS-331), or nil.
func (c *ch1State) ownDrop(p geom.Pt) *pb.GroundDrop {
	var best *pb.GroundDrop
	for _, g := range c.drops {
		if !g.GetOwnedByYou() {
			continue
		}
		if best == nil || geom.Dist2(toPt(g.GetPosition()), p) < geom.Dist2(toPt(best.GetPosition()), p) {
			best = g
		}
	}
	return best
}

// inCombatAt reports the combat state at server time nowMs.
func (c *ch1State) inCombatAt(nowMs int64) bool {
	return c.inCombat && (c.leavesAt == 0 || c.leavesAt > nowMs)
}

// takeEvents hands the recorder the facts since the last call.
func (c *ch1State) takeEvents() []ch1Event {
	ev := c.events
	c.events = nil
	return ev
}

// killAccT is the attribution of one kill in progress.
type killAccT struct {
	chase, away time.Duration
	attackers   map[uint64]bool
}

// killAcc is target id's attribution, created on first use.
func (c *ch1State) killAcc(id uint64) *killAccT {
	a := c.acc[id]
	if a == nil {
		a = &killAccT{attackers: map[uint64]bool{}}
		c.acc[id] = a
	}
	return a
}

// killEvent is the bot's kill of id at with its timing and attribution.
func (c *ch1State) killEvent(id uint64, at time.Time) ch1Event {
	ev := ch1Event{at: at, kill: c.templateOf(id)}
	t0, hit := c.firstHit[id]
	if hit {
		ev.killDur, ev.timed = at.Sub(t0), true
	}
	if a := c.acc[id]; a != nil {
		ev.chase, ev.away, ev.attackers = a.chase, a.away, len(a.attackers)
	}
	if e, ok := c.engaged[id]; ok && hit && t0.After(e) {
		ev.approach = t0.Sub(e)
	}
	return ev
}

// forget drops what was tracked about a dead entity.
func (c *ch1State) forget(id uint64) {
	delete(c.firstHit, id)
	delete(c.acc, id)
	delete(c.engaged, id)
	delete(c.personal, id)
}
