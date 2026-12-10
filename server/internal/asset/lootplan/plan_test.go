package lootplan

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
)

// The draw sequence table is fixed (CONTRACT.md §2): the soul range is
// reserved even though P2 generates no souls, so dropping or adding the soul
// step never moves the equipment, material or spirit stone draws.
func TestSeqTableFixed(t *testing.T) {
	want := []struct {
		name      string
		got, want uint64
	}{
		{"stride", SeqStride, 100},
		{"equipment", SeqEquipment, 1_000},
		{"soul", SeqSoul, 100_000},
		{"material", SeqMaterial, 200_000},
		{"spirit stone", SeqSpiritStone, 300_000},
		{"essence", SeqEssence, 400_000},
	}
	for _, w := range want {
		if w.got != w.want {
			t.Errorf("%s base = %d, want %d", w.name, w.got, w.want)
		}
	}
	// The contract constants are the formula library's, not a copy.
	if SeqEquipment != loot.SeqEquipment || SeqSoul != loot.SeqSoul || SeqMaterial != loot.SeqMaterial ||
		SeqSpiritStone != loot.SeqSpiritStone || SeqEssence != loot.SeqEssence || SeqStride != loot.SeqStride {
		t.Fatal("lootplan sequence table differs from rules/loot")
	}
}

func TestKindOfSeq(t *testing.T) {
	cases := []struct {
		seq  uint64
		want RollKind
		ok   bool
	}{
		{0, "", false},
		{999, "", false},
		{SeqEquipment, RollEquipment, true},
		{SeqEquipment + 3*SeqStride + 7, RollEquipment, true},
		{SeqSoul - 1, RollEquipment, true},
		{SeqSoul, RollSoul, true},
		{SeqMaterial, RollMaterial, true},
		{SeqMaterial + 1, RollMaterial, true},
		{SeqSpiritStone, RollSpiritStone, true},
		{SeqEssence, RollEssence, true},
		{SeqEssence + 100_000, "", false},
	}
	for _, c := range cases {
		got, ok := KindOfSeq(c.seq)
		if got != c.want || ok != c.ok {
			t.Errorf("KindOfSeq(%d) = %q,%v; want %q,%v", c.seq, got, ok, c.want, c.ok)
		}
	}
}

func TestDeathEventID(t *testing.T) {
	d := DeathEventID(7301234567890)
	if d.String() != "7301234567890" {
		t.Fatalf("String = %q", d.String())
	}
	if d.RootEvent() != "drop:7301234567890" {
		t.Fatalf("RootEvent = %q", d.RootEvent())
	}
	if err := instance.ValidRootEvent(d.RootEvent()); err != nil {
		t.Fatalf("root event rejected by the instance kernel: %v", err)
	}
	back, err := ParseDeathEventID(d.String())
	if err != nil || back != d {
		t.Fatalf("Parse(%q) = %d, %v", d.String(), back, err)
	}
	for _, bad := range []string{"", "0", "-1", "+1", "01", "abc", "1.5", " 1", "9223372036854775808"} {
		if _, err := ParseDeathEventID(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func validPlan() Plan {
	d := DeathEventID(42)
	owner := Owner{Kind: OwnerCharacter, CharacterID: 9001}
	equipDrop := Drop{
		DropID: 501, DrawSeq: SeqEquipment, Kind: RollEquipment,
		Item: instance.Item{
			ID: 601, Kind: instance.KindEquipment, TemplateID: "eq_qingqiu_sword", Amount: 1,
			Binding: instance.Unbound, RootEventID: d.RootEvent(),
			Source: instance.Source{Class: "NATURAL", EventID: d.String(), MapID: "qingqiu", Region: "outer",
				MonsterTemplateID: "mon_fox"},
			Place: instance.AtRef(instance.LocGround, 501, 0),
		},
		Equipment: &instance.Equipment{ItemLevel: 3, Node: 1, SlotID: "weapon", QualityID: "fan",
			AptitudeBandID: "mid", AptitudeMicro: 1_000_000, RuleVersion: "item-v1", SeedBranch: "gen:77"},
		PosXMM: 1000, PosYMM: 2000, Owner: owner,
		ProtectedUntilUnixMs: 1_010_000, ExpiresAtUnixMs: 1_120_000,
	}
	matDrop := Drop{
		DropID: 502, DrawSeq: SeqMaterial, Kind: RollMaterial,
		Item: instance.Item{
			ID: 602, Kind: instance.KindStack, TemplateID: "mat_lianqi", Amount: 1,
			Binding: instance.Unbound, RootEventID: d.RootEvent(),
			Source: instance.Source{Class: "NATURAL", EventID: d.String(), MapID: "qingqiu", Region: "outer",
				MonsterTemplateID: "mon_fox"},
			Place: instance.AtRef(instance.LocGround, 502, 0),
		},
		PosXMM: 1000, PosYMM: 2000, Owner: owner,
		ProtectedUntilUnixMs: 1_010_000, ExpiresAtUnixMs: 1_060_000,
	}
	return Plan{
		DeathEvent:     d,
		KilledAtUnixMs: 1_000_000,
		Source: Source{MapID: "qingqiu", MapInstance: "qingqiu#1", Region: "outer", MonsterTemplateID: "mon_fox",
			MonsterEntityID: 77, Tier: "normal", LootProfileID: "normal", Node: 1, PosXMM: 1000, PosYMM: 2000},
		SeedVersion:    CurrentSeedVersion(),
		ConfigHash:     "cfg-1",
		FormulaVersion: "loot-v1",
		GenEventIDs:    []uint64{77},
		Attribution: Attribution{Rule: RuleFirstHit, Owner: owner,
			Participants: []Participant{{CharacterID: 9001, Qualified: true}}, Eligible: []int64{9001}},
		Grants: []Grant{{CharacterID: 9001, CurrencyID: "SPIRIT_STONE", SpiritStone: 2, Cultivation: 10}},
		Drops:  []Drop{equipDrop, matDrop},
		Rolls: []RollAudit{
			{DrawSeq: SeqEquipment, Kind: RollEquipment, Roll: loot.Roll{PoolID: loot.PoolEquipment},
				ResultItemID: 601, RecipientCharacterID: 9001, DropID: 501},
			{DrawSeq: SeqSoul, Kind: RollSoul, Roll: loot.Roll{PoolID: loot.PoolSoul}},
			{DrawSeq: SeqMaterial, Kind: RollMaterial, Roll: loot.Roll{PoolID: loot.PoolMaterial},
				ResultItemID: 602, RecipientCharacterID: 9001, DropID: 502},
			{DrawSeq: SeqSpiritStone, Kind: RollSpiritStone, Roll: loot.Roll{PoolID: loot.PoolStone},
				RecipientCharacterID: 9001},
		},
	}
}

func TestValidateAcceptsValidPlan(t *testing.T) {
	if err := validPlan().Validate(); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	// A death with nothing to settle (no eligible participant) is still a
	// plan: it records the death once.
	p := validPlan()
	p.Attribution = Attribution{Rule: RuleFirstHit, Owner: Owner{Kind: OwnerNone}}
	p.Grants, p.Drops, p.Rolls = nil, nil, nil
	if err := p.Validate(); err != nil {
		t.Fatalf("empty plan rejected: %v", err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name string
		mut  func(p *Plan)
		want error
	}{
		{"no death event", func(p *Plan) { p.DeathEvent = 0 }, ErrInvalidPlan},
		{"no kill time", func(p *Plan) { p.KilledAtUnixMs = 0 }, ErrInvalidPlan},
		{"no map", func(p *Plan) { p.Source.MapID = "" }, ErrInvalidPlan},
		{"no map instance", func(p *Plan) { p.Source.MapInstance = "" }, ErrInvalidPlan},
		{"no monster", func(p *Plan) { p.Source.MonsterTemplateID = "" }, ErrInvalidPlan},
		{"no tier", func(p *Plan) { p.Source.Tier = "" }, ErrInvalidPlan},
		{"bad node", func(p *Plan) { p.Source.Node = 0 }, ErrInvalidPlan},
		{"no seed version", func(p *Plan) { p.SeedVersion = "" }, ErrInvalidPlan},
		{"no config hash", func(p *Plan) { p.ConfigHash = "" }, ErrInvalidPlan},
		{"no formula version", func(p *Plan) { p.FormulaVersion = "" }, ErrInvalidPlan},
		{"unknown rule", func(p *Plan) { p.Attribution.Rule = "LAST_HIT" }, ErrInvalidPlan},
		{"owner character without id", func(p *Plan) { p.Attribution.Owner.CharacterID = 0 }, ErrInvalidPlan},
		{"owner none with id", func(p *Plan) { p.Attribution.Owner = Owner{Kind: OwnerNone, CharacterID: 1} }, ErrInvalidPlan},
		{"owner party without party", func(p *Plan) { p.Attribution.Owner = Owner{Kind: OwnerParty} }, ErrInvalidPlan},
		{"grant without character", func(p *Plan) { p.Grants[0].CharacterID = 0 }, ErrInvalidPlan},
		{"negative stone", func(p *Plan) { p.Grants[0].SpiritStone = -1 }, ErrInvalidPlan},
		{"negative cultivation", func(p *Plan) { p.Grants[0].Cultivation = -1 }, ErrInvalidPlan},
		{"stone without currency", func(p *Plan) { p.Grants[0].CurrencyID = "" }, ErrInvalidPlan},
		{"duplicate grant", func(p *Plan) { p.Grants = append(p.Grants, p.Grants[0]) }, ErrInvalidPlan},
		{"soul drop", func(p *Plan) {
			p.Drops[0].Kind = RollSoul
			p.Drops[0].DrawSeq = SeqSoul
		}, ErrSoulReserved},
		{"drop seq of another kind", func(p *Plan) { p.Drops[1].DrawSeq = SeqEquipment + SeqStride }, ErrInvalidPlan},
		{"duplicate draw seq", func(p *Plan) {
			p.Drops[1] = p.Drops[0]
			p.Drops[1].DropID, p.Drops[1].Item.ID = 503, 603
			p.Drops[1].Item.Place.RefID = 503
		}, ErrInvalidPlan},
		{"duplicate drop id", func(p *Plan) {
			p.Drops[1].DropID = 501
			p.Drops[1].Item.Place.RefID = 501
		}, ErrInvalidPlan},
		{"duplicate item id", func(p *Plan) { p.Drops[1].Item.ID = 601 }, ErrInvalidPlan},
		{"no drop id", func(p *Plan) { p.Drops[0].DropID = 0 }, ErrInvalidPlan},
		{"root event of another death", func(p *Plan) { p.Drops[0].Item.RootEventID = DeathEventID(43).RootEvent() }, ErrInvalidPlan},
		{"source event of another death", func(p *Plan) { p.Drops[0].Item.Source.EventID = "43" }, ErrInvalidPlan},
		{"no source class", func(p *Plan) { p.Drops[0].Item.Source.Class = "" }, ErrInvalidPlan},
		{"not on the ground", func(p *Plan) { p.Drops[0].Item.Place = instance.Place{Location: instance.LocBag} }, ErrInvalidPlan},
		{"ground ref is not the drop", func(p *Plan) { p.Drops[0].Item.Place.RefID = 999 }, ErrInvalidPlan},
		{"ground drop with an owner", func(p *Plan) { p.Drops[0].Item.Place.OwnerChar = 9001 }, ErrInvalidPlan},
		{"equipment without generation input", func(p *Plan) { p.Drops[0].Equipment = nil }, ErrInvalidPlan},
		{"equipment as a stack", func(p *Plan) { p.Drops[0].Item.Kind = instance.KindStack }, ErrInvalidPlan},
		{"material with generation input", func(p *Plan) { p.Drops[1].Equipment = &instance.Equipment{} }, ErrInvalidPlan},
		{"no amount", func(p *Plan) { p.Drops[1].Item.Amount = 0 }, ErrInvalidPlan},
		{"expires before the kill", func(p *Plan) { p.Drops[0].ExpiresAtUnixMs = p.KilledAtUnixMs }, ErrInvalidPlan},
		{"protection after expiry", func(p *Plan) { p.Drops[0].ProtectedUntilUnixMs = p.Drops[0].ExpiresAtUnixMs + 1 }, ErrInvalidPlan},
		{"protection without owner", func(p *Plan) { p.Drops[0].Owner = Owner{Kind: OwnerNone} }, ErrInvalidPlan},
		{"negative vendor liability", func(p *Plan) { p.Drops[0].VendorLiability = -1 }, ErrInvalidPlan},
		{"roll seq of another kind", func(p *Plan) { p.Rolls[0].DrawSeq = SeqMaterial }, ErrInvalidPlan},
		{"duplicate roll seq", func(p *Plan) { p.Rolls[1] = p.Rolls[0] }, ErrInvalidPlan},
		{"essence roll in P2", func(p *Plan) {
			p.Rolls = append(p.Rolls, RollAudit{DrawSeq: SeqEssence, Kind: RollEssence})
		}, ErrInvalidPlan},
		{"roll names a drop not in the plan", func(p *Plan) { p.Rolls[0].DropID = 999 }, ErrInvalidPlan},
	}
	for _, c := range cases {
		p := validPlan()
		c.mut(&p)
		err := p.Validate()
		if !errors.Is(err, c.want) {
			t.Errorf("%s: Validate() = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestHash(t *testing.T) {
	a, err := validPlan().Hash()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := validPlan().Hash()
	if a == "" || a != b {
		t.Fatalf("hash not stable: %q vs %q", a, b)
	}
	p := validPlan()
	p.PlanHash = "anything"
	if c, _ := p.Hash(); c != a {
		t.Fatal("Hash must ignore PlanHash")
	}
	p = validPlan()
	p.Grants[0].SpiritStone++
	if c, _ := p.Hash(); c == a {
		t.Fatal("Hash ignores a changed grant")
	}
}
