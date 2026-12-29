//go:build shjrange

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
)

// postJSON posts body to the range's player listener and returns the
// status and the reply.
func postJSON(t *testing.T, game, path, body string) (int, string) {
	t.Helper()
	res, err := http.Post("http://"+game+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return res.StatusCode, string(b)
}

// P1-D16: the ops range page reaches the GM routes of the test
// character's own range through /range/v1/gm/<method> (the range adds the
// GM key and the character's session, so the browser never holds the key)
// and learns the character and its range from /range/v1/session.
func TestRangeGMForward(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	game := a.game.String()
	w, snap := enterRange(t, game)
	castOnDummy(t, w, dummyIn(t, snap), rangeDefaultSkill(t))

	code, body := postJSON(t, game, rangeSessionPath, `{}`)
	var sess rangeSession
	if code != http.StatusOK || json.Unmarshal([]byte(body), &sess) != nil || sess.MapInstanceID == "" || sess.CharacterID == "" {
		t.Fatalf("session: %d %s", code, body)
	}
	inst := `{"mapInstanceId":"` + sess.MapInstanceID + `"}`
	for _, c := range []struct{ method, body, want string }{
		{"GetSettlementDetails", inst, `"hpDamage"`},
		{"ExportRangeRecord", inst, `"record"`},
		{"SetRangeTime", `{"mapInstanceId":"` + sess.MapInstanceID + `","paused":true}`, `"paused":true`},
		{"SetRangeTime", `{"mapInstanceId":"` + sess.MapInstanceID + `","paused":false}`, `"speedBps"`},
		{"GetAttributeSources", `{"target":{"characterId":"` + sess.CharacterID + `"}}`, `"stats"`},
	} {
		if code, body := postJSON(t, game, rangeGMPath+c.method, c.body); code != http.StatusOK || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.method, code, body)
		}
	}
	if code, _ := postJSON(t, game, rangeGMPath+"NoSuchMethod", `{}`); code != http.StatusNotFound {
		t.Errorf("unknown method: %d", code)
	}
	// The GM listener itself still needs the key.
	if code, _ := postJSON(t, a.gm.String(), gmapi.DebugRoutePrefix+"SetRangeTime", inst); code != http.StatusUnauthorized {
		t.Errorf("GM listener without key: %d", code)
	}
	res, err := http.Get("http://" + game + rangeGMPath + "SetRangeTime")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", res.StatusCode)
	}
}

// P1-D16 (TR-25): the page's "replay case" runs a case file through
// RunRangeCase, the same headless run as make check-cases.
func TestRangeRunCase(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	game := a.game.String()
	y, err := os.ReadFile(filepath.Join(dataDir, "..", "server", "internal", "content", "skill", "qingming", "testdata", "qmj_a3_dummy.testcase.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	req, _ := json.Marshal(gmapi.RunCaseRequest{CaseYAML: string(y)})
	code, body := postJSON(t, game, rangeGMPath+gmapi.RunRangeCaseMethod, string(req))
	var res gmapi.RunCaseResponse
	if code != http.StatusOK || json.Unmarshal([]byte(body), &res) != nil || res.Verdict == "FAIL" || res.ID == "" {
		t.Fatalf("run case: %d %s", code, body)
	}
	broken := strings.Replace(string(y), "skill_id: qmj_a3", "skill_id: no_such_skill", 1)
	req, _ = json.Marshal(gmapi.RunCaseRequest{CaseYAML: broken})
	code, body = postJSON(t, game, rangeGMPath+gmapi.RunRangeCaseMethod, string(req))
	if code != http.StatusOK || json.Unmarshal([]byte(body), &res) != nil || res.Verdict != "FAIL" {
		t.Fatalf("broken case: %d %s", code, body)
	}
}
