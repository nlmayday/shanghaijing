package account

import (
	"context"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B17: bot_ is a reserved prefix for player registration, compared
// case-insensitively, so the 00007 backfill can never have marked a real
// player and no player registered later can carry it. Nothing is created.
func TestRegisterRejectsReservedBotPrefix(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	for _, name := range []string{"bot_alice", "BOT_alice", "Bot_x1", "bOt_9999"} {
		_, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, RequestID: "r-" + name, AccountName: name, Password: testPw})
		if CodeOf(err) != pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_RESERVED {
			t.Errorf("%s: code %v err %v, want ACCOUNT_NAME_RESERVED", name, CodeOf(err), err)
		}
		if _, e := h.accts.CredentialByIdentifier(ctx, MethodPwd, strings.ToLower(name)); e == nil {
			t.Errorf("%s: account was created", name)
		}
	}
	// Only the exact leading prefix is reserved.
	for _, name := range []string{"robot_1", "botx_1", "my_bot_1"} {
		if _, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: name, Password: testPw}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The test mark is set only on the bot path: a player registration stores
// is_test = false, a bot provisioning stores true and writes the fact in the
// audit log. The bot path still accepts any case of the prefix.
func TestOnlyBotPathSetsTestMark(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	player, err := h.svc.Register(ctx, RegisterInput{AgreementVersion: testAgreement, AccountName: "alice_01", Password: testPw})
	if err != nil {
		t.Fatal(err)
	}
	bot, created, err := h.svc.ProvisionBot(ctx, ProvisionBotInput{RequestID: "p1", AccountName: "BOT_load_001", Password: testPw})
	if err != nil || !created {
		t.Fatalf("provision: created=%v err=%v", created, err)
	}
	if a, _ := h.accts.AccountByID(ctx, player); a.IsTest {
		t.Error("player registration set is_test")
	}
	if a, _ := h.accts.AccountByID(ctx, bot); !a.IsTest {
		t.Error("bot provisioning did not set is_test")
	}
	if !strings.Contains(h.logs.String(), `"is_test":true`) {
		t.Errorf("bot provisioning must audit the test mark; logs: %s", h.logs.String())
	}
}
