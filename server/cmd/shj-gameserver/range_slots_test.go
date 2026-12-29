//go:build shjrange

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Range-only class and slot settings (总指挥 2026-12-29, for the frontend's
// acceptance screenshots): SHJ_RANGE_CLASS picks any configured class even
// when it is not open this phase, SetTestRealmNode is served through the
// range forward, and SHJ_RANGE_ALL_SLOTS / POST /range/v1/open-all-slots
// open every skill bar slot.

// lastSlotNode is the lowest node at which every bar slot is open, read
// from the configuration in env.
func lastSlotNode(t *testing.T, env map[string]string) build.Node {
	t.Helper()
	s, err := loadRangeSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := loadConfig(s)
	if err != nil {
		t.Fatal(err)
	}
	b := bind.Bind(snap)
	if !b.Skill.OK() || len(b.Skill.Params.SlotUnlockNodes) == 0 {
		t.Fatalf("skill params: %v", b.Skill.Err)
	}
	node, err := allSlotsNode(snap)
	if err != nil {
		t.Fatal(err)
	}
	// The node opens every slot and unlocks every class active skill, so
	// it is at least the last slot node and qmj_s2's own unlock node.
	slots := b.Skill.Params.SlotUnlockNodes
	if node < slots[len(slots)-1] {
		t.Fatalf("all-slots node %d is below the last slot node %d", node, slots[len(slots)-1])
	}
	for _, c := range b.Skill.Params.Skills {
		if c.SkillID == "qmj_s2" && node < c.UnlockNode {
			t.Fatalf("all-slots node %d is below qmj_s2's unlock node %d", node, c.UnlockNode)
		}
	}
	return node
}

// A class that is not open this phase is created for the range test
// character.
func TestRangeAnyClassCreatesTheTestCharacter(t *testing.T) {
	for _, class := range []string{"wly", "zyw", "bcd"} {
		env := rangeEnv(t)
		env[envRangeClass] = class
		a, _ := startRangeT(t, env)
		_, snap := enterRange(t, a.game.String())
		if got := snap.GetSelf().GetClassId(); got != class {
			t.Errorf("class %s: entered as %q", class, got)
		}
	}
}

// A failed range character creation stops the process with an error that
// names the class and the reason, and with the setup-failure exit code the
// supervisor holds on.
func TestRangeSetupFailureIsClearAndExitsForGood(t *testing.T) {
	env := rangeEnv(t)
	env[envRangeClass] = "nope"
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	err := startRange(ctx, getenvOf(env), io.Discard, nil)
	if err == nil {
		t.Fatal("range with an unknown class started")
	}
	for _, want := range []string{"nope", envRangeClass, "unknown class"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
	if got := exitCodeFor(err); got != exitSetupFailed {
		t.Errorf("exit code %d, want %d", got, exitSetupFailed)
	}
	if got := exitCodeFor(errors.New("serve: boom")); got != 1 {
		t.Errorf("runtime error exit code %d, want 1", got)
	}
}

// tools/range/supervise.sh: a server that exits with the setup-failure code
// is not started again (the supervisor holds for make range-restart); any
// other exit restarts it.
func TestRangeSupervisorHoldsOnSetupFailure(t *testing.T) {
	for _, c := range []struct{ code, minStarts, maxStarts int }{{exitSetupFailed, 1, 1}, {0, 2, 1000}} {
		dir := t.TempDir()
		count := filepath.Join(dir, "starts")
		script := "set -u\nrun_dir=" + dir + "\nsource " + filepath.Join("..", "..", "..", "tools", "range", "supervise.sh") + "\n" +
			"range_build() { return 0; }\n" +
			"range_launch() { echo x >>" + count + "; exit " + strconv.Itoa(c.code) + "; }\n" +
			"range_banner() { :; }\n" +
			"( sleep 2; touch \"${run_dir}/stop\"; kill \"$(cat \"${run_dir}/server.pid\")\" 2>/dev/null ) &\n" +
			"range_supervise\n"
		out, err := exec.Command("bash", "-c", script).CombinedOutput()
		if err != nil {
			t.Fatalf("exit %d: %v\n%s", c.code, err, out)
		}
		b, _ := os.ReadFile(count)
		if n := strings.Count(string(b), "x"); n < c.minStarts || n > c.maxStarts {
			t.Errorf("server exits %d: started %d times, want %d..%d\n%s", c.code, n, c.minStarts, c.maxStarts, out)
		}
	}
}

// SetTestRealmNode works through the range forward (GM headers and audit
// as the other forwarded routes), and a bad node is refused.
func TestRangeForwardsSetTestRealmNode(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	game := a.game.String()
	_, snap := enterRange(t, game)
	char := snap.GetSelf().GetCharacterId()
	body := func(rid string, node int) string {
		return `{"characterId":"` + char + `","requestId":"` + rid + `","node":` + strconv.Itoa(node) + `}`
	}
	code, reply := postJSON(t, game, rangeGMPath+"SetTestRealmNode", body("n1", 3))
	var resp struct {
		FromNode, ToNode  uint32
		ProgressRefreshed bool
	}
	if code != 200 || json.Unmarshal([]byte(reply), &resp) != nil || resp.ToNode != 3 || !resp.ProgressRefreshed {
		t.Fatalf("set node 3: %d %s", code, reply)
	}
	if code, reply := postJSON(t, game, rangeGMPath+"SetTestRealmNode", body("n2", 9999)); code < 400 || code >= 500 {
		t.Errorf("node 9999: %d %s, want a 4xx refusal", code, reply)
	}
	if code, reply := postJSON(t, game, rangeGMPath+"SetTestRealmNode", `{"characterId":"x"}`); code != 400 {
		t.Errorf("bad request: %d %s", code, reply)
	}
}

// All slots open: with SHJ_RANGE_ALL_SLOTS the character starts at the
// lowest node that opens every bar slot (from the configuration), and a
// bar with qmj_s2 is equipped; without it the same bar is not.
func TestRangeAllSlotsOpenEquipsQmjS2(t *testing.T) {
	base := rangeEnv(t)
	node := lastSlotNode(t, base)
	g := g1Of(t, base, "qmj", node)
	bar := slices.Clone(g.Bar)
	if !slices.Contains(bar, "qmj_s2") {
		bar[len(bar)-1] = "qmj_s2" // the last slot holds the finisher
	}
	t.Logf("all-slots node %d, manual %s, bar %v", node, g.Manual, bar)
	run := func(allSlots bool) *pb.SelfState {
		env := rangeEnv(t)
		env[envRangeManual], env[envRangeBar] = string(g.Manual), barEnv(bar)
		if allSlots {
			env[envRangeAllSlots] = "1"
		}
		a, _ := startRangeT(t, env)
		_, snap := enterRange(t, a.game.String())
		return snap.GetSelf()
	}
	on := run(true)
	if on.GetRealmNode() != uint32(node) || !slices.Contains(on.GetEquippedSkillIds(), "qmj_s2") {
		t.Errorf("all slots: node %d equipped %v, want node %d with qmj_s2", on.GetRealmNode(), on.GetEquippedSkillIds(), node)
	}
	// The client shows a slot open when the realm node reaches its unlock
	// node (SelfState.slot_unlock_nodes); every one is open at the node.
	for i, n := range on.GetSlotUnlockNodes() {
		if n > on.GetRealmNode() {
			t.Errorf("all slots: slot %d unlocks at node %d, above the character's node %d", i+1, n, on.GetRealmNode())
		}
	}
	// Without the option the character is at the initial node and the
	// higher slots are still locked on the client (the dev world's debug
	// unlock lets the saved bar through, so the node is the observable).
	off := run(false)
	locked := 0
	for _, n := range off.GetSlotUnlockNodes() {
		if n > off.GetRealmNode() {
			locked++
		}
	}
	if off.GetRealmNode() >= uint32(node) || locked == 0 {
		t.Errorf("without all slots: node %d, %d locked slots; want a node below %d with locked slots", off.GetRealmNode(), locked, node)
	}
}

// POST /range/v1/open-all-slots moves the character to that node.
func TestRangeOpenAllSlotsRoute(t *testing.T) {
	env := rangeEnv(t)
	node := lastSlotNode(t, env)
	a, _ := startRangeT(t, env)
	game := a.game.String()
	code, reply := postJSON(t, game, rangeOpenSlotsPath, `{}`)
	var resp struct{ Node uint32 }
	if code != 200 || json.Unmarshal([]byte(reply), &resp) != nil || resp.Node != uint32(node) {
		t.Fatalf("open-all-slots: %d %s, want node %d", code, reply, node)
	}
	_, snap := enterRange(t, game)
	if snap.GetSelf().GetRealmNode() != uint32(node) {
		t.Errorf("entered at node %d, want %d", snap.GetSelf().GetRealmNode(), node)
	}
}
