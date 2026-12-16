package account

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// testRules mirrors data/config account/names and account/slots
// (TestFormalCharacterRules checks the formal values) with a small
// injected word list.
var testRules = CharacterRules{
	Names: NameRules{MinChars: 2, MaxChars: 8, Normalization: "NFKC", AllowedScripts: []string{"HAN"},
		ForbiddenCls:  []string{"CONTROL", "WHITESPACE", "ZERO_WIDTH", "PUNCTUATION", "SYMBOL"},
		Impersonation: []string{"官方", "客服", "管理员", "系统", "GM", "运营", "管理"},
		Sensitive:     []string{"坏词"}},
	SlotCount:   4,
	Classes:     map[string]bool{"qmj": true, "zyw": false, "bcd": false, "wly": false},
	InitialNode: 1,
	SpawnMap:    "w01",
}

var alicePrincipal = Principal{AccountID: 1}

var reqSeq int

func create(h *harness, p Principal, name, class string) (Character, error) {
	reqSeq++
	return h.svc.CreateCharacter(context.Background(), p, CreateCharacterInput{
		RequestID: "req-" + strconv.Itoa(reqSeq), Name: name, ClassID: class, PresetID: "default"})
}

func wantErr(t *testing.T, what string, err error, code pb.ErrorCode) {
	t.Helper()
	if CodeOf(err) != code {
		t.Errorf("%s: got %v, want %s", what, err, code)
	}
}

// Two to eight Han characters pass; one or nine are refused.
func TestCharacterNameLength(t *testing.T) {
	h := newHarness(t)
	for _, n := range []string{"青云", "一二三四五六七八"} {
		if _, err := create(h, Principal{AccountID: int64(len(n))}, n, "qmj"); err != nil {
			t.Errorf("%q: %v", n, err)
		}
	}
	for _, n := range []string{"青", "一二三四五六七八九"} {
		_, err := create(h, alicePrincipal, n, "qmj")
		wantErr(t, n, err, pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LENGTH)
	}
}

// Forbidden characters, sensitive words and impersonation each have their
// own code; full-width forms are normalised before the checks.
func TestCharacterNameContent(t *testing.T) {
	h := newHarness(t)
	cases := map[string]pb.ErrorCode{
		"青 云":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SYMBOL,
		"青·云":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SYMBOL,
		"青\u200b云": pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_FORBIDDEN_CHAR,
		"青云★":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SYMBOL,
		"Alice":    pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT,
		"Abc":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT,
		"李白1":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT,
		"李白１":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT,
		"李白Ａ":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT,
		"李白1!":     pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SYMBOL,
		"青云!":      pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SYMBOL,
		"青云かな":     pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_FORBIDDEN_CHAR,
		"大坏词人":     pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SENSITIVE,
		"官方小号":     pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_IMPERSONATION,
		"ＧＭ管家":     pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_IMPERSONATION,
		"gm小弟":     pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_IMPERSONATION,
	}
	for n, code := range cases {
		_, err := create(h, alicePrincipal, n, "qmj")
		wantErr(t, n, err, code)
		var e *Error
		if errors.As(err, &e) && e.Field != "name" {
			t.Errorf("%q: field %q", n, e.Field)
		}
	}
}

// Names equal after NFKC (a CJK compatibility ideograph and its unified
// form) are the same name.
func TestCharacterNameNormalisedUniqueness(t *testing.T) {
	h := newHarness(t)
	if _, err := create(h, Principal{AccountID: 1}, "\uf91d杆", "qmj"); err != nil {
		t.Fatal(err)
	}
	_, err := create(h, Principal{AccountID: 2}, "\u6b04杆", "qmj")
	wantErr(t, "normalised duplicate", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN)
}

// The four classes are valid values; only the creatable one is open.
func TestCharacterClass(t *testing.T) {
	h := newHarness(t)
	if _, err := create(h, alicePrincipal, "剑修甲", "qmj"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"zyw", "bcd", "wly"} {
		_, err := create(h, alicePrincipal, "体修乙", c)
		wantErr(t, c, err, pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_NOT_OPEN)
	}
	_, err := create(h, alicePrincipal, "无名丙", "nope")
	wantErr(t, "unknown", err, pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_INVALID)
	if got := testRules.OpenClasses(); len(got) != 1 || got[0] != "qmj" {
		t.Errorf("open classes %v", got)
	}
}

// With every slot used, creation is refused.
func TestCharacterSlotsFull(t *testing.T) {
	h := newHarness(t)
	for i, n := range []string{"甲甲", "乙乙", "丙丙", "丁丁"} {
		c, err := create(h, alicePrincipal, n, "qmj")
		if err != nil || c.Slot != i {
			t.Fatalf("%s: slot %d %v", n, c.Slot, err)
		}
	}
	_, err := create(h, alicePrincipal, "戊戊", "qmj")
	wantErr(t, "fifth", err, pb.ErrorCode_ERROR_CODE_CHARACTER_SLOTS_FULL)
}

// The same request id returns the first result and creates nothing more;
// after a failed world entry, creating again cannot duplicate the name.
func TestCharacterCreateIdempotent(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	in := CreateCharacterInput{RequestID: "same", Name: "青云", ClassID: "qmj", PresetID: "default"}
	first, err := h.svc.CreateCharacter(ctx, alicePrincipal, in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := h.svc.CreateCharacter(ctx, alicePrincipal, in)
	if err != nil || again.ID != first.ID {
		t.Errorf("retry %+v %v", again, err)
	}
	// The client entered the world and failed, then submits a new request.
	_, err = create(h, alicePrincipal, "青云", "qmj")
	wantErr(t, "recreate after failed entry", err, pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN)
	list, _ := h.chars.CharactersByAccount(ctx, alicePrincipal.AccountID)
	if len(list) != 1 {
		t.Errorf("%d characters", len(list))
	}
	if first.Appearance["preset_id"] != "default" || len(first.Appearance) != 1 {
		t.Errorf("appearance %v", first.Appearance)
	}
	ev := h.events.named(EventCharacterCreated)
	if len(ev) != 1 || ev[0].Fields["class_id"] != "qmj" || ev[0].DedupKey != "1:same" {
		t.Errorf("events %+v", ev)
	}
	_, err = h.svc.CreateCharacter(ctx, alicePrincipal, CreateCharacterInput{Name: "青山", ClassID: "qmj", PresetID: "default"})
	wantErr(t, "no request id", err, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
	_, err = h.svc.CreateCharacter(ctx, alicePrincipal, CreateCharacterInput{RequestID: "x", Name: "青山", ClassID: "qmj", PresetID: "Bad Preset"})
	wantErr(t, "bad preset", err, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
}

// The same request id with any field changed is REQUEST_ID_REUSED and
// creates nothing; the identical repeat still returns the first result
// (DEC-2026-144②).
func TestCharacterCreateRequestIDReused(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	in := CreateCharacterInput{RequestID: "reuse", Name: "青云", ClassID: "qmj", PresetID: "default"}
	first, err := h.svc.CreateCharacter(ctx, alicePrincipal, in)
	if err != nil {
		t.Fatal(err)
	}
	changed := map[string]CreateCharacterInput{
		"name":   {RequestID: "reuse", Name: "白鹤", ClassID: "qmj", PresetID: "default"},
		"class":  {RequestID: "reuse", Name: "青云", ClassID: "zyw", PresetID: "default"},
		"preset": {RequestID: "reuse", Name: "青云", ClassID: "qmj", PresetID: "other"},
	}
	for what, c := range changed {
		_, err := h.svc.CreateCharacter(ctx, alicePrincipal, c)
		wantErr(t, what, err, pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED)
	}
	again, err := h.svc.CreateCharacter(ctx, alicePrincipal, in)
	if err != nil || again.ID != first.ID {
		t.Errorf("identical repeat: %+v %v", again, err)
	}
	if list, _ := h.chars.CharactersByAccount(ctx, alicePrincipal.AccountID); len(list) != 1 {
		t.Errorf("%d characters", len(list))
	}
}

// The full word list comes from SHJ_NAME_WORDLIST_PATH; formal environments
// refuse to start without a readable one, dev and test fall back to the
// minimal list (DEC-2026-113).
func TestLoadSensitiveWords(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, e := range []Environment{EnvProduction, EnvStaging} {
		if _, err := LoadSensitiveWords(e, env(nil)); !errors.Is(err, ErrWordlistRequired) {
			t.Errorf("%s without variable: %v", e, err)
		}
		missing := filepath.Join(t.TempDir(), "absent.txt")
		if _, err := LoadSensitiveWords(e, env(map[string]string{EnvNameWordlistPath: missing})); !errors.Is(err, ErrWordlistRequired) {
			t.Errorf("%s unreadable: %v", e, err)
		}
	}
	for _, e := range []Environment{EnvDev, EnvTest} {
		words, err := LoadSensitiveWords(e, env(nil))
		if err != nil || words != nil {
			t.Errorf("%s fallback: %v %v", e, words, err)
		}
	}
	path := filepath.Join(t.TempDir(), "words.txt")
	if err := os.WriteFile(path, []byte("# comment\n坏词\n\n  恶语  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	words, err := LoadSensitiveWords(EnvProduction, env(map[string]string{EnvNameWordlistPath: path}))
	if err != nil || strings.Join(words, ",") != "坏词,恶语" {
		t.Errorf("words %v %v", words, err)
	}
}

// Real-name results other than verified or dev-skipped refuse creation.
func TestCharacterNeedsRealName(t *testing.T) {
	h := newHarness(t)
	h.svc.cfg.RealName = denyRealName{}
	_, err := create(h, alicePrincipal, "青云", "qmj")
	wantErr(t, "unverified", err, pb.ErrorCode_ERROR_CODE_AUTH_REAL_NAME_REQUIRED)
}

type denyRealName struct{}

func (denyRealName) Check(context.Context, int64) (RealNameResult, error) {
	return RealNameUnknown, nil
}
