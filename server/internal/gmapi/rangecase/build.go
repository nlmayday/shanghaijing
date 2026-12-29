package rangecase

import (
	"fmt"
	"regexp"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
)

// Case file constants (data/schema/testcase).
const (
	// fileSuffix is a case file's suffix (shj-cfg check and shj-cases find
	// cases by it).
	fileSuffix = ".testcase.yaml"
	// bpOne is 100 % in basis points (the band option's unit).
	bpOne = 10000
)

// idPattern is the schema's id pattern (data/schema/testcase $defs.id).
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)

// Options name and shape the saved case.
type Options struct {
	ID   string // case id (schema id pattern)
	Note string
	// SinceUnixMs starts the window of casts and hits (0: the whole
	// record). Placed targets and the caster's entry before it still count.
	SinceUnixMs int64
	// DPSBandBP, when positive, adds a damage-per-second range per target:
	// the observed value ± this many basis points (below 10000).
	DPSBandBP int64
	// Seed is the case's combat seed (combattest folds it into event IDs;
	// 0 is the live streams).
	Seed uint64
}

// Result is a saved case.
type Result struct {
	YAML       []byte
	FileName   string
	ConfigHash string
	Warnings   []string
}

// Build turns a range record (ExportRangeRecord JSON) and its kept
// settlement details into a case file.
func Build(recordJSON []byte, details []*pb.SettlementDetail, opt Options) (Result, error) {
	if err := opt.check(); err != nil {
		return Result{}, err
	}
	r, err := parseRecord(recordJSON)
	if err != nil {
		return Result{}, err
	}
	s, err := readSession(r, details, opt.SinceUnixMs)
	if err != nil {
		return Result{}, err
	}
	c, err := s.readCaster()
	if err != nil {
		return Result{}, err
	}
	doc, warnings, err := s.document(c, opt)
	if err != nil {
		return Result{}, err
	}
	y, err := doc.marshal()
	if err != nil {
		return Result{}, fmt.Errorf("rangecase: encode: %w", err)
	}
	return Result{YAML: y, FileName: opt.ID + fileSuffix, ConfigHash: r.ConfigHash, Warnings: warnings}, nil
}

// CheckOptions checks a save request's case id, band and window start.
func CheckOptions(id string, bandBP, since int64) error {
	return Options{ID: id, DPSBandBP: bandBP, SinceUnixMs: since}.check()
}

func (o Options) check() error {
	switch {
	case !idPattern.MatchString(o.ID):
		return invalid("case id %q: lower-case letters, digits, '_', '.', '-', starting with a letter", o.ID)
	case o.DPSBandBP < 0 || o.DPSBandBP >= bpOne:
		return invalid("dps band %d bp: 0 (none) to %d", o.DPSBandBP, bpOne-1)
	case o.SinceUnixMs < 0:
		return invalid("since %d: not before 0", o.SinceUnixMs)
	}
	return nil
}

// document assembles the case.
func (s *session) document(c *caster, opt Options) (*caseDoc, []string, error) {
	targets, names, err := s.targets(c)
	if err != nil {
		return nil, nil, err
	}
	actions, end, err := s.script(names)
	if err != nil {
		return nil, nil, err
	}
	d := &caseDoc{Kind: "testcase", ID: opt.ID, Note: opt.Note, Seed: opt.Seed,
		Config: caseConfig{ConfigHash: s.rec.ConfigHash, FormulaVersion: s.rec.FormulaVersion, OnMismatch: "warn"},
		Arena:  caseArena{SceneType: "PVE", Targets: targets},
		Loadout: caseLoadout{Inline: inlineLoadout{Kind: "loadout", ID: opt.ID + ".loadout", TestMark: true,
			ClassID: c.class, Node: c.node, ManualID: c.manual, SkillBar: c.bar}},
		Controls: c.controls(), Script: caseScript{Actions: actions}}
	if !idPattern.MatchString(d.Loadout.Inline.ID) || c.class == "" || c.manual == "" || c.node <= 0 {
		return nil, nil, invalid("the character's loadout (class %q, manual %q, node %d) is incomplete", c.class, c.manual, c.node)
	}
	d.Expect = s.formulaExpectations(names)
	warnings := s.warnings(c)
	if opt.DPSBandBP > 0 {
		if len(warnings) > 0 {
			warnings = append(warnings, "dps band left out: the observation above is not reproducible headless")
		} else {
			d.Expect = append(d.Expect, s.bands(names, end, opt.DPSBandBP)...)
		}
	}
	return d, warnings, nil
}

// warnings lists what makes the observed numbers differ from a headless
// run of the case.
func (s *session) warnings(c *caster) []string {
	var w []string
	if c.gear {
		w = append(w, "the character wore equipment; case loadouts carry no equipment before TR-07 (P2)")
	}
	if c.attrs {
		w = append(w, "GM attribute overrides on the character are not part of a case")
	}
	for _, h := range s.hits {
		if h.GetForced() {
			w = append(w, "hits under a fixed seed or forced crit: combattest replays with its own streams")
			break
		}
	}
	return w
}

// controls are the case's TR-22 switches.
func (c *caster) controls() *caseControls {
	if !c.invulnerable && !c.noCooldown {
		return nil
	}
	return &caseControls{Invulnerable: c.invulnerable, NoCooldown: c.noCooldown}
}

// distance is the straight distance in millimetres (floor of the root).
func distance(ax, ay, bx, by int64) int64 {
	dx, dy := bx-ax, by-ay
	return combat.Isqrt(dx*dx + dy*dy)
}
