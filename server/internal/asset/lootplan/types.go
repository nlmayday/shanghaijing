package lootplan

import (
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// OwnerKind is the owner of a death or a ground drop (kill_settlements and
// ground_drops owner_kind).
type OwnerKind string

// Owner kinds. Parties open in P4; the shape exists now so later phases
// add no field.
const (
	OwnerNone      OwnerKind = "NONE"
	OwnerCharacter OwnerKind = "CHARACTER"
	OwnerParty     OwnerKind = "PARTY"
)

// Owner is who a death or a drop belongs to: exactly the ID its kind needs.
type Owner struct {
	Kind        OwnerKind
	CharacterID int64 // CHARACTER only
	PartyID     int64 // PARTY only
}

// AttributionRule is the ownership strategy of a death, the value of
// loot/loot_profiles.ownership (CONTRACT.md §6). A12a implements FIRST_HIT
// (normal, rare, elite); A12b adds CONTRIBUTION (bosses) behind the same
// world/loot.Attributor interface.
type AttributionRule string

// Attribution rules.
const (
	RuleFirstHit     AttributionRule = "FIRST_HIT"
	RuleContribution AttributionRule = "CONTRIBUTION"
)

// Participant is one character's frozen share of a fight
// (10 §8 step 1, §13.3 participants). FIRST_HIT fills the action times;
// CONTRIBUTION fills the four parts and the normalised total.
type Participant struct {
	CharacterID       int64
	PartyID           int64 // 0 outside a party
	FirstActionUnixMs int64
	LastActionUnixMs  int64
	Damage            int64
	Healing           int64
	Tanking           int64
	Mechanic          int64
	ContributionBPS   int64 // normalised total contribution, basis points (CONTRIBUTION only)
	MechanicMark      bool  // independent qualification by a key mechanic (10 §7)
	Qualified         bool  // passed the rule's reward qualification (10 §8 step 2)
}

// Attribution is the frozen ownership and contribution snapshot of a death
// (kill_settlements participants, qualification, owner).
type Attribution struct {
	Rule         AttributionRule
	Owner        Owner
	Participants []Participant
	// Eligible are the qualified character IDs, ascending (shared pools are
	// split among them; draw counts never multiply with them).
	Eligible []int64
}

// Source is where the death happened (10 §13.3 source).
type Source struct {
	MapID       string
	MapInstance string // the map loop (open-world line or private instance)
	Region      string
	// MonsterTemplateID and MonsterEntityID: the monster row and its
	// runtime entity (GroundDrop.source_entity_id).
	MonsterTemplateID string
	MonsterEntityID   uint64
	Tier              string // loot.Tier
	LootProfileID     string
	Node              int // strength node of the monster, ≥ 1
	PosXMM, PosYMM    int32
	// GMSpawned: a GM session spawned the monster (ISS-411②). The whole
	// settlement is a test one whoever killed it: its drops are
	// test-marked and only test accounts' characters get stone,
	// cultivation and kill progress. Omitted from the hash when false, so
	// natural deaths hash as before.
	GMSpawned bool `json:",omitempty"`
}

// Grant is one recipient's direct yield: spirit stone into the wallet and
// cultivation (10 §8 step 3; P2-B06). Spirit stone already carries the
// normal-monster equipment discount applied by rules/loot (CONTRACT.md §5).
type Grant struct {
	CharacterID int64
	CurrencyID  string // wallet currency of SpiritStone; required when SpiritStone > 0
	SpiritStone int64
	Cultivation int64
}

// Drop is one instance the settlement creates on the ground. Item is the
// full items row as instance.Create takes it (07 §15.1 fields through
// Item and Equipment): Place is GROUND with RefID = DropID and no owner,
// RootEventID is the death's root event, Source.EventID the death event ID.
type Drop struct {
	DropID    int64
	DrawSeq   uint64 // base sequence of the draw that produced it
	Kind      RollKind
	Item      instance.Item
	Equipment *instance.Equipment // EQUIPMENT only
	// Position, owner and the absolute protection and ground expiries, all
	// computed from the kill time so replays give the same plan.
	PosXMM, PosYMM       int32
	Owner                Owner
	ProtectedUntilUnixMs int64 // 0: no protection (owner NONE)
	ExpiresAtUnixMs      int64
	HighValue            bool
	// VendorLiability is the equipment's vendor sale liability accrued at
	// generation (master table §3 note; P2-B06); 0 for materials.
	VendorLiability int64
}

// RollAudit is one draw of the death (kill_loot_audit row; 10 §13.3
// roll_path, filters, result_instance_id, owner). Roll is rules/loot's
// record: Path is roll_path; EligibleRule and FilteredPoolHash are filters.
type RollAudit struct {
	DrawSeq              uint64
	Kind                 RollKind
	Roll                 loot.Roll
	ResultItemID         int64 // 0: the draw yielded no instance
	RecipientCharacterID int64
	DropID               int64 // 0: not a ground drop
}

// Plan is the kill settlement plan of one death (P2-S04 击杀结算提交,
// P2-S05): built by the map loop, committed by the asset kernel in one
// transaction keyed by DeathEvent. A retry resends the same plan.
type Plan struct {
	DeathEvent     DeathEventID
	KilledAtUnixMs int64
	Source         Source
	SeedVersion    string // CurrentSeedVersion()
	ConfigHash     string
	FormulaVersion string // rules/loot DeathResult.FormulaVersion
	// GenEventIDs are the instance generation event IDs taken from
	// platform/id at the death and consumed in draw order (RNG_GEN seeds).
	GenEventIDs []uint64
	Attribution Attribution
	Grants      []Grant
	Drops       []Drop
	Rolls       []RollAudit
	// PlanHash is Hash() of this plan, set by the world before submitting;
	// the kernel stores it and flags a replay whose hash differs.
	PlanHash string
}

// DropState is the ground drop state machine of 05_technology/02 §5.1.
type DropState string

// Drop states. PLANNED and CANCELLED live only in the map loop (an
// uncommitted plan writes nothing); the rest are ground_drops.state.
const (
	StatePlanned   DropState = "PLANNED"
	StateCreated   DropState = "CREATED"
	StateProtected DropState = "PROTECTED"
	StatePublic    DropState = "PUBLIC"
	StatePicked    DropState = "PICKED"
	StateExpired   DropState = "EXPIRED"
	StateCancelled DropState = "CANCELLED"
)

// DropStatus is a committed drop's current state.
type DropStatus struct {
	DropID int64
	ItemID int64
	State  DropState
}

// SettleResult is a committed settlement. Replayed: the death was already
// settled and this is the stored outcome; PlanMismatch: the resent plan's
// hash differs from the stored one (the kernel alerts, keeps the first).
// Drops gives every drop's state now, so a replay never respawns a drop
// that was picked or expired meanwhile. Cultivation is what each
// recipient's cultivation entry committed (a replay reads it back), by
// character ID.
type SettleResult struct {
	DeathEvent        DeathEventID
	Replayed          bool
	PlanMismatch      bool
	CommittedAtUnixMs int64
	Drops             []DropStatus
	Cultivation       []CultivationCredit
	// Wallet are the recipients' committed spirit stone ledger rows
	// (P2-C12b), in ledger order; a replay reads them back.
	Wallet []WalletCredit
}

// WalletCredit is one recipient's committed wallet ledger row as the
// client is told it (AssetViewSync.wallet_entries).
type WalletCredit struct {
	CharacterID int64
	Entry       *pb.WalletEntryView
}

// WalletOf are character's ledger rows in the result.
func (r SettleResult) WalletOf(character int64) []*pb.WalletEntryView {
	var out []*pb.WalletEntryView
	for _, w := range r.Wallet {
		if w.CharacterID == character {
			out = append(out, w.Entry)
		}
	}
	return out
}

// CultivationCredit is one recipient's committed cultivation entry
// (cultivation_entries, P2-B09c): Amount reached the character, Offered is
// the grant before a boundary or the last node cut it.
type CultivationCredit struct {
	CharacterID int64
	Amount      int64
	Offered     int64
}

// Capped reports whether a cap cut part or all of the grant.
func (c CultivationCredit) Capped() bool { return c.Offered > c.Amount }

// CultivationOf is character's committed credit (found false when the
// result has none for it).
func (r SettleResult) CultivationOf(character int64) (CultivationCredit, bool) {
	for _, c := range r.Cultivation {
		if c.CharacterID == character {
			return c, true
		}
	}
	return CultivationCredit{}, false
}

// PickupRequest is one drop of a PickupRequest frame, after the loop's
// world precheck (distance, alive, not channelling). The kernel checks
// state, expiry, ownership and bag space at commit time. Idempotency:
// (CharacterID, RequestID, DropID) — asset_requests sub_key = drop ID.
type PickupRequest struct {
	CharacterID int64
	PartyID     int64 // 0 outside a party (P4)
	RequestID   string
	DropID      int64
	Tick        uint64
	// ReceivedUnixMs: when the gateway received the frame (logs only).
	ReceivedUnixMs int64
	// Order are the frame's drop IDs in order, deduplicated, the drops the
	// loop refused included (PickupRequest.drop_ids). It is stored with
	// the drop's result so a query by request_id alone can lay out every
	// drop in this order (ISS-409); empty: not recorded. Not part of the
	// idempotency key or the request hash.
	Order []string
	// HandedAt: when the map loop handed the pickup out (platform clock),
	// the start of its queue and total latency stages (总指挥 2026-12-31).
	// Latency only: not part of the command, the key or the hash. Zero:
	// not timed.
	HandedAt time.Time
}

// ExpireRequest asks the kernel to destroy a drop whose ground expiry the
// map loop's timer reached. Idempotency: DropID (a resend returns the
// drop's terminal state).
type ExpireRequest struct {
	DropID          int64
	ExpiresAtUnixMs int64 // the expiry the loop scheduled; checked against the row
}

// ExpireResult is the drop's state after the call: EXPIRED (destroyed, now
// or earlier), PICKED (a pickup won the race, or an owner-only drop was
// claimed for its owner), or PROTECTED/PUBLIC when the commit time is
// still before the expiry (the loop reschedules).
type ExpireResult struct {
	DropID         int64
	State          DropState
	ClosedAtUnixMs int64
	// ClaimedBy is the owner an owner-only drop (the tutorial weapon,
	// ISS-331) was claimed for at its expiry by this call (bag or reward
	// stash): the loop refreshes that player's asset views. 0 otherwise.
	ClaimedBy int64
}

// Sources of a ground drop (ground_drops.source_kind, ISS-331).
const (
	// SourceKill: a kill settlement's drop (death event and draw).
	SourceKill = "KILL"
	// SourceTutorial: the forced tutorial's weapon dropped at the
	// player's feet: owned by that character for its whole ground life
	// (protected until its expiry) and claimed for it at its expiry
	// instead of being destroyed.
	SourceTutorial = "TUTORIAL"
)

// GroundDropRecord is a live drop as a restarting map loop loads it
// (PROTECTED or PUBLIC rows of its map instance), with what GroundDrop
// needs to show it.
type GroundDropRecord struct {
	DropID               int64
	DeathEvent           DeathEventID
	DrawSeq              uint64
	Kind                 RollKind
	ItemID               int64
	TemplateID           string
	QualityID            string
	Amount               int64
	Bound                bool
	MapID                string
	MapInstance          string
	PosXMM, PosYMM       int32
	Owner                Owner
	State                DropState
	ProtectedUntilUnixMs int64
	ExpiresAtUnixMs      int64
	HighValue            bool
	MonsterEntityID      uint64
}
