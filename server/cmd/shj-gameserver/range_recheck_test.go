//go:build shjrange

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/sim"
)

// Range rechecks that waited for the dev host's GM key (总指挥 2026-12-29:
// the local range replaces it for these): P2-A10 qmj against the elite with
// real movement (ISS-375) and the P2-F04 万灵同契 and 风缚场 checks. They
// run for minutes in real time, so they wait for SHJ_RANGE_RECHECK=1:
//
//	cd server && SHJ_RANGE_RECHECK=1 go test -tags shjrange ./cmd/shj-gameserver \
//	  -run 'TestRangeRecheck(A10|F04)' -v -count=1 -timeout 30m
const envRecheck = "SHJ_RANGE_RECHECK"

func needRecheck(t *testing.T) {
	t.Helper()
	if os.Getenv(envRecheck) == "" {
		t.Skip("range recheck: set " + envRecheck + "=1")
	}
}

// g1Of is the kill-time sim's G1 player of class at node on the
// configuration in env.
func g1Of(t *testing.T, env map[string]string, class build.ClassID, node build.Node) sim.G1Setup {
	t.Helper()
	s, err := loadRangeSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := loadConfig(s)
	if err != nil {
		t.Fatal(err)
	}
	e, err := sim.NewCombatEnv(snap, bind.Bind(snap))
	if err != nil {
		t.Fatal(err)
	}
	g, err := sim.G1RangeSetup(e, class, node)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("config %s; G1 %s node %d: manual %s, bar %v", snap.Hash(), class, node, g.Manual, g.Bar)
	return g
}

func barEnv(bar []build.SkillID) string {
	s := make([]string, len(bar))
	for i, b := range bar {
		s[i] = string(b)
	}
	return strings.Join(s, ",")
}

// editRow edits one row of a table in a copy of the configuration (made on
// the first edit) and points env at the copy; the repository's files never
// change. Used for range setup the GM interface has no command for.
func editRow(t *testing.T, env map[string]string, table, id, old, repl string) {
	t.Helper()
	if env["recheck.copied"] == "" {
		cfg := filepath.Join(t.TempDir(), "config")
		copyDir(t, env["SHJ_CONFIG_DIR"], cfg)
		env["SHJ_CONFIG_DIR"], env["recheck.copied"] = cfg, "1"
	}
	file := filepath.Join(env["SHJ_CONFIG_DIR"], table)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "\n- id: "+id+"\n")
	if i < 0 {
		t.Fatalf("no %s row in %s", id, table)
	}
	j := strings.Index(s[i+1:], "\n- id: ")
	if j < 0 {
		j = len(s) - i - 1
	}
	row := s[i : i+1+j]
	edited := strings.Replace(row, old, repl, 1)
	if edited == row {
		t.Fatalf("%s row of %s has no %q", id, table, old)
	}
	if err := os.WriteFile(file, []byte(s[:i]+edited+s[i+1+j:]), 0o644); err != nil {
		t.Fatal(err)
	}
}

// spawnNode sets the monster's node_lo to node in the copy, so the range's
// GM spawn (which builds at node_lo) builds it as a pool at that spawn
// node does (spawn.Template.At). The monster's numbers come from the same
// formula at that node.
func spawnNode(t *testing.T, env map[string]string, monster, node string) {
	t.Helper()
	editRow(t, env, filepath.Join("monster", "monster_templates.yaml"), monster, "node_lo: 1\n", "node_lo: "+node+"\n")
}

// openClass makes the class creatable in the copy (the range character is
// created through the account interface, which refuses classes not open
// this phase).
func openClass(t *testing.T, env map[string]string, class string) {
	t.Helper()
	editRow(t, env, filepath.Join("class", "classes.yaml"), class, "creatable_this_phase: false", "creatable_this_phase: true")
}

func skillDisplay(b *rbot, id string) *pb.SkillDisplay {
	for _, s := range b.snap.GetSelf().GetSkills() {
		if s.GetSkillId() == id {
			return s
		}
	}
	return nil
}

func dummyOf(b *rbot) uint64 {
	for _, e := range b.snap.GetVisible() {
		if e.GetRef().GetKind() == pb.EntityKind_ENTITY_KIND_DUMMY {
			return e.GetRef().GetEntityId()
		}
	}
	b.t.Fatal("no dummy")
	return 0
}

// setRuler gives the character the G1 ruler equipment as GM attribute
// sources (the same fixed permanent sources the sim wears) and logs the
// range panel against the sim's.
func setRuler(t *testing.T, r *rangeProc, b *rbot, g sim.G1Setup) {
	t.Helper()
	w, by := gmOf(r, b.char)
	req := &pb.SetAttributesRequest{ReplaceAll: true,
		Target: &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: b.char}}}
	for _, s := range g.Ruler {
		req.Overrides = append(req.Overrides, &pb.StatEntry{StatId: string(s.Stat), Value: s.Raw})
	}
	res, err := w.SetAttributes(context.Background(), by, req)
	if err != nil {
		t.Fatal(err)
	}
	same, diff := 0, []string{}
	for _, st := range res.GetStats() {
		want, ok := g.Panel.Stats[statID(st.GetStatId())]
		switch {
		case !ok:
		case want.Effective == st.GetValue():
			same++
		default:
			diff = append(diff, st.GetStatId()+" range "+itoa(st.GetValue())+" sim "+itoa(want.Effective))
		}
	}
	t.Logf("G1 ruler set (%d sources); panel: %d stats equal to the sim, %d differ %v", len(req.Overrides), same, len(diff), diff)
}
