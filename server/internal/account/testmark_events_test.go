package account

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// ISS-285（总指挥 2026-12-10）：account 包的账号事件补上测试来源：测试账号（is_test，经
// IsTestAccount 读）的 account.session.authenticated、character.created 带测试标记，正式账号不带。
func TestAccountEventsCarryTheTestMark(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	player := registered(t, h, "alice_01")
	bot, created, err := h.svc.ProvisionBot(ctx, ProvisionBotInput{RequestID: "p1", AccountName: "bot_load_001", Password: testPw})
	if err != nil || !created {
		t.Fatalf("provision: created=%v err=%v", created, err)
	}
	for _, name := range []string{"alice_01", "bot_load_001"} {
		if _, err := login(h, name, testPw); err != nil {
			t.Fatalf("login %s: %v", name, err)
		}
	}
	if _, err := create(h, Principal{AccountID: player}, "青云甲", "qmj"); err != nil {
		t.Fatal(err)
	}
	if _, err := create(h, Principal{AccountID: bot}, "青云乙", "qmj"); err != nil {
		t.Fatal(err)
	}
	auth := h.events.named(EventSessionAuthenticated)
	if len(auth) != 3 {
		t.Fatalf("authenticated events %+v, want register, two logins", auth)
	}
	for i, want := range []bool{false, false, true} {
		if auth[i].TestMarked != want {
			t.Errorf("authenticated event %d (%v) test mark %v, want %v", i, auth[i].Fields, auth[i].TestMarked, want)
		}
	}
	chars := h.events.named(EventCharacterCreated)
	if len(chars) != 2 || chars[0].TestMarked || !chars[1].TestMarked {
		t.Fatalf("character events %+v, want the formal one unmarked, the bot's marked", chars)
	}
}

// An unreadable test mark does not undo the committed fact: the event goes
// out unmarked and the failure is logged with the account.
func TestAccountEventWithUnreadableTestMarkIsLogged(t *testing.T) {
	h := newHarness(t)
	registered(t, h, "alice_01")
	h.accts.testErr = errors.New("db down")
	if _, err := login(h, "alice_01", testPw); err != nil {
		t.Fatal(err)
	}
	if auth := h.events.named(EventSessionAuthenticated); len(auth) != 2 || auth[1].TestMarked {
		t.Fatalf("events %+v", auth)
	}
	if logs := h.logs.String(); !strings.Contains(logs, "test mark not read") || !strings.Contains(logs, `"account_id":1`) {
		t.Fatalf("no log of the unreadable test mark: %s", h.logs.String())
	}
}
