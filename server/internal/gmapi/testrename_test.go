package gmapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// RenameTestCharacters (总指挥 2026-12-08).

func renameRules() TestRenameRules {
	return TestRenameRules{ReadablePrefixes: []string{"测试", "傀儡"}, NamePrefix: "测试", SuffixChars: 4,
		Pool: []rune("甲乙丙丁戊己庚辛壬癸子丑寅卯辰巳午未申酉戌亥东南西北春夏秋冬山水云风"), MaxAttempts: 16}
}

type fakeRenameStore struct {
	mu      sync.Mutex
	chars   []TestCharacter
	taken   map[string]bool
	renames []TestRename
	failOn  map[int64]error
}

func (f *fakeRenameStore) TestCharacters(context.Context) ([]TestCharacter, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]TestCharacter(nil), f.chars...), nil
}

func (f *fakeRenameStore) NameTaken(_ context.Context, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.taken[key], nil
}

func (f *fakeRenameStore) RenameTestCharacter(_ context.Context, r TestRename, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failOn[r.CharacterID]; err != nil {
		return err
	}
	f.renames = append(f.renames, r)
	for i := range f.chars {
		if f.chars[i].CharacterID == r.CharacterID {
			f.chars[i].DisplayName = r.NewName
		}
	}
	return nil
}

type fakeLeases map[int64]bool

func (f fakeLeases) CharacterLease(_ context.Context, id int64) (string, bool, error) {
	if f[id] {
		return "node:conn:1", true, nil
	}
	return "", false, nil
}

// fakeNames mirrors account/names for the cases these tests need: 2–8
// characters, no Latin letters or digits (CHARACTER_NAME_LATIN_DIGIT, 2051).
type fakeNames struct{}

func (fakeNames) NormalizeName(name string) (string, error) {
	if n := utf8.RuneCountInString(name); n < 2 || n > 8 {
		return "", port.Errorf(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LENGTH, "length %d", n)
	}
	for _, r := range name {
		if unicode.IsDigit(r) || unicode.Is(unicode.Latin, r) {
			return "", port.Errorf(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT, "latin or digit")
		}
	}
	return name, nil
}

type renameFixture struct {
	*fixture
	store  *fakeRenameStore
	leases fakeLeases
}

func newRenameFixture(t *testing.T, rules TestRenameRules, chars ...TestCharacter) *renameFixture {
	t.Helper()
	rf := &renameFixture{store: &fakeRenameStore{chars: chars, taken: map[string]bool{}, failOn: map[int64]error{}}, leases: fakeLeases{}}
	rf.fixture = newFixture(t, func(c *DebugConfig) {
		c.TestRename = &TestRenameConfig{Rules: rules, Store: rf.store, Leases: rf.leases, Names: fakeNames{}}
	})
	return rf
}

func testChar(acct, id int64, name string) TestCharacter {
	return TestCharacter{AccountID: acct, AccountName: "bot_" + strconv.FormatInt(acct, 10), CharacterID: id, DisplayName: name, IsTest: true}
}

func decodeRename(t *testing.T, rec *httptest.ResponseRecorder) renameResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var out renameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return out
}

func entryOf(resp renameResponse, id int64) (renameEntry, bool) {
	for _, e := range resp.Entries {
		if e.CharacterID == strconv.FormatInt(id, 10) {
			return e, true
		}
	}
	return renameEntry{}, false
}

func opsEvents(f *fixture) []telemetry.Event {
	var out []telemetry.Event
	for _, e := range f.tel.events() {
		if e.Name == "ops.action.executed" {
			out = append(out, e)
		}
	}
	return out
}

func field(e telemetry.Event, k string) string {
	for _, f := range e.Fields {
		if f.Key == k {
			return f.Str
		}
	}
	return ""
}

func TestBindTestRenameRules(t *testing.T) {
	src := rowSource{TestRenameTable: {{"status": "active", "readable_prefixes": []any{"测试", "傀儡"}, "name_prefix": "测试",
		"name_suffix_chars_count": int64(4), "name_char_pool": "甲乙丙丁", "max_name_attempts_count": int64(64)}}}
	r, err := BindTestRenameRules(src)
	if err != nil {
		t.Fatal(err)
	}
	if r.NamePrefix != "测试" || r.SuffixChars != 4 || string(r.Pool) != "甲乙丙丁" || r.MaxAttempts != 64 ||
		len(r.ReadablePrefixes) != 2 || r.ReadablePrefixes[1] != "傀儡" {
		t.Errorf("rules %+v", r)
	}
	if _, err := BindTestRenameRules(rowSource{}); err == nil {
		t.Error("missing table accepted")
	}
}

type rowSource map[string][]map[string]any

func (s rowSource) ActiveRows(table string) []map[string]any { return s[table] }

// A test name starting with a readable prefix is left alone; the rest is
// not.
func TestTestRenameReadable(t *testing.T) {
	r := renameRules()
	for name, want := range map[string]bool{"测试甲乙丙丁": true, "傀儡七号": true, "䶵䶶䶷": false, "青云子": false, "试测": false} {
		if got := r.Readable(name); got != want {
			t.Errorf("Readable(%s) = %v, want %v", name, got, want)
		}
	}
}

// Candidates are prefix plus four pool characters, the same for the same
// character and attempt, and readable (never selected again).
func TestTestRenameCandidateDeterministic(t *testing.T) {
	r := renameRules()
	pool := map[rune]bool{}
	for _, c := range r.Pool {
		pool[c] = true
	}
	seen := map[string]bool{}
	for attempt := 0; attempt < 8; attempt++ {
		c := r.Candidate(4242, attempt)
		if c != r.Candidate(4242, attempt) {
			t.Fatalf("attempt %d not deterministic", attempt)
		}
		if !strings.HasPrefix(c, "测试") || utf8.RuneCountInString(c) != 6 || !r.Readable(c) {
			t.Fatalf("candidate %q", c)
		}
		for _, ch := range strings.TrimPrefix(c, "测试") {
			if !pool[ch] {
				t.Fatalf("candidate %q uses %q outside the pool", c, ch)
			}
		}
		seen[c] = true
	}
	if len(seen) < 7 {
		t.Errorf("attempts give %d distinct names of 8", len(seen))
	}
	if r.Candidate(4242, 0) == r.Candidate(4243, 0) {
		t.Error("two characters share their first candidate")
	}
}

// The dry run lists only unreadable names of test characters, marks online
// ones, renames nothing and audits the plan hash.
func TestTestRenameDryRunListsUnreadableTestCharacters(t *testing.T) {
	formal := testChar(9, 90, "䶵䶶䶷")
	formal.IsTest = false
	f := newRenameFixture(t, renameRules(), testChar(1, 10, "䶵䶶䶷"), testChar(1, 11, "测试甲乙丙丁"), testChar(2, 20, "㐀㐁"), formal)
	f.leases[20] = true
	resp := decodeRename(t, f.call(TestRenameMethod, `{}`))
	if resp.Mode != "DRY_RUN" || len(resp.PlanHash) != 64 || len(resp.Entries) != 2 {
		t.Fatalf("response %+v", resp)
	}
	e10, ok := entryOf(resp, 10)
	if !ok || e10.Status != RenamePlanned || e10.OldName != "䶵䶶䶷" || e10.NewName != renameRules().Candidate(10, 0) ||
		e10.AccountID != "1" || e10.AccountName != "bot_1" || e10.Online {
		t.Errorf("entry 10 %+v", e10)
	}
	if e20, ok := entryOf(resp, 20); !ok || e20.Status != RenameOnline || !e20.Online {
		t.Errorf("entry 20 %+v", e20)
	}
	if _, ok := entryOf(resp, 90); ok {
		t.Error("a formal account's character was selected")
	}
	if resp.Counts != (renameCounts{Listed: 2, Planned: 1, Online: 1}) {
		t.Errorf("counts %+v", resp.Counts)
	}
	if len(f.store.renames) != 0 {
		t.Errorf("dry run renamed %v", f.store.renames)
	}
	ops := opsEvents(f.fixture)
	if len(ops) != 1 || field(ops[0], "before_hash") != resp.PlanHash || field(ops[0], "operator") != testOperator ||
		!strings.Contains(field(ops[0], "target"), "planned=1") || field(ops[0], "result") != "SUCCESS" {
		t.Errorf("ops events %+v", ops)
	}
	again := decodeRename(t, f.call(TestRenameMethod, `{"execute":false}`))
	if again.PlanHash != resp.PlanHash {
		t.Error("the same state gave a different plan hash")
	}
}

// A taken candidate moves to the next one; two characters of one plan
// never get the same name.
func TestTestRenameCollisionTakesNextCandidate(t *testing.T) {
	r := renameRules()
	f := newRenameFixture(t, r, testChar(1, 10, "䶵䶶䶷"))
	f.store.taken[r.Candidate(10, 0)] = true
	resp := decodeRename(t, f.call(TestRenameMethod, `{}`))
	if e, _ := entryOf(resp, 10); e.NewName != r.Candidate(10, 1) {
		t.Errorf("new name %q, want the second candidate %q", e.NewName, r.Candidate(10, 1))
	}

	one := r
	one.Pool, one.MaxAttempts = []rune("甲"), 3
	g := newRenameFixture(t, one, testChar(1, 10, "䶵䶶䶷"), testChar(1, 11, "㐀㐁"))
	resp = decodeRename(t, g.call(TestRenameMethod, `{}`))
	e10, _ := entryOf(resp, 10)
	e11, _ := entryOf(resp, 11)
	if e10.NewName != "测试甲甲甲甲" || e11.Status != RenameNoName || e11.NewName != "" || resp.Counts.NoName != 1 {
		t.Errorf("entries %+v %+v", e10, e11)
	}
}

// A generated name that account/names refuses fails the call with that
// code (a digit in the pool: CHARACTER_NAME_LATIN_DIGIT, 2051).
func TestTestRenameInvalidNameRefused(t *testing.T) {
	r := renameRules()
	r.Pool = []rune("1234")
	f := newRenameFixture(t, r, testChar(1, 10, "䶵䶶䶷"))
	rec := f.call(TestRenameMethod, `{}`)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT {
		t.Errorf("status %d %s", rec.Code, rec.Body.String())
	}
}

// Execute needs the hash of the current plan.
func TestTestRenameExecuteNeedsMatchingHash(t *testing.T) {
	f := newRenameFixture(t, renameRules(), testChar(1, 10, "䶵䶶䶷"))
	plan := decodeRename(t, f.call(TestRenameMethod, `{}`))
	for name, body := range map[string]string{"no hash": `{"execute":true}`,
		"wrong hash": `{"execute":true,"plan_hash":"` + strings.Repeat("0", 64) + `"}`} {
		rec := f.call(TestRenameMethod, body)
		if rec.Code != http.StatusConflict || len(f.store.renames) != 0 {
			t.Errorf("%s: status %d, renames %v", name, rec.Code, f.store.renames)
		}
	}
	f.store.chars = append(f.store.chars, testChar(1, 12, "㐂㐃"))
	rec := f.call(TestRenameMethod, `{"execute":true,"plan_hash":"`+plan.PlanHash+`"}`)
	if rec.Code != http.StatusConflict || len(f.store.renames) != 0 {
		t.Errorf("changed state: status %d, renames %v", rec.Code, f.store.renames)
	}
	ops := opsEvents(f.fixture)
	if last := ops[len(ops)-1]; field(last, "result") != "REJECTED" {
		t.Errorf("refused execute audited as %s", field(last, "result"))
	}
}

// Execute renames the planned characters, skips online ones, reports store
// refusals per entry and writes one audit per rename plus the call's.
func TestTestRenameExecuteRenamesAndAudits(t *testing.T) {
	r := renameRules()
	f := newRenameFixture(t, r, testChar(1, 10, "䶵䶶䶷"), testChar(1, 11, "㐀㐁"), testChar(2, 20, "㐂㐃"), testChar(3, 30, "㐄㐅"))
	f.leases[20] = true
	f.store.failOn[30] = ErrRenameStale
	plan := decodeRename(t, f.call(TestRenameMethod, `{}`))
	resp := decodeRename(t, f.call(TestRenameMethod, `{"execute":true,"plan_hash":"`+plan.PlanHash+`"}`))
	if resp.Mode != "EXECUTE" || resp.PlanHash != plan.PlanHash {
		t.Fatalf("response %+v", resp)
	}
	want := map[int64]string{10: RenameDone, 11: RenameDone, 20: RenameOnline, 30: RenameStale}
	for id, st := range want {
		if e, _ := entryOf(resp, id); e.Status != st {
			t.Errorf("entry %d status %s, want %s", id, e.Status, st)
		}
	}
	if resp.Counts.Renamed != 2 || resp.Counts.Failed != 1 || resp.Counts.Online != 1 {
		t.Errorf("counts %+v", resp.Counts)
	}
	if len(f.store.renames) != 2 || f.store.renames[0].NewName != r.Candidate(10, 0) || f.store.renames[0].OldName != "䶵䶶䶷" ||
		f.store.renames[0].NewNameKey != r.Candidate(10, 0) {
		t.Errorf("renames %+v", f.store.renames)
	}
	var perChar, calls int
	for _, e := range opsEvents(f.fixture)[1:] {
		if strings.HasPrefix(field(e, "target"), "character:") {
			perChar++
			if !e.TestMarked || !strings.Contains(field(e, "target"), "new:") {
				t.Errorf("rename audit %+v", e)
			}
		} else {
			calls++
		}
	}
	if perChar != 2 || calls != 1 {
		t.Errorf("%d per-character and %d call audits", perChar, calls)
	}
	again := decodeRename(t, f.call(TestRenameMethod, `{}`))
	// Left: the online character 20 and the refused character 30.
	if again.Counts != (renameCounts{Listed: 2, Planned: 1, Online: 1}) {
		t.Errorf("after execute: %+v", again.Counts)
	}
}

func TestTestRenameBadBody(t *testing.T) {
	f := newRenameFixture(t, renameRules())
	if rec := f.call(TestRenameMethod, `{"execute":true,"bogus":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d", rec.Code)
	}
}

func TestTestRenameNeedsGMKey(t *testing.T) {
	f := newRenameFixture(t, renameRules(), testChar(1, 10, "䶵䶶䶷"))
	rec := f.do(TestRenameMethod, `{}`, map[string]string{HeaderSession: testSession, HeaderOperator: testOperator})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d", rec.Code)
	}
}

func TestTestRenameAbsentWithoutConfig(t *testing.T) {
	if rec := newFixture(t).call(TestRenameMethod, `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

func TestTestRenameRefusedWhenGMDisabled(t *testing.T) {
	_, err := NewDebugServer(DebugConfig{Token: testGMKey, World: &fakeWorld{}, Telemetry: &capture{t: t},
		Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)), Log: log.Discard(), SessionIdle: idle, LogRetention: 10,
		Disabled: true, TestRename: &TestRenameConfig{Rules: renameRules(), Store: &fakeRenameStore{}, Leases: fakeLeases{}, Names: fakeNames{}}})
	if err == nil {
		t.Fatal("NewDebugServer accepted test rename with GM debug disabled")
	}
}
