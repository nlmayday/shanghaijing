package main

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type fakeBotAccounts struct {
	in  account.ProvisionBotInput
	err error
}

func (f *fakeBotAccounts) ProvisionBot(_ context.Context, in account.ProvisionBotInput) (int64, bool, error) {
	f.in = in
	return 7, f.err == nil, f.err
}

// DEC-2026-142①: only dev and test assemble the bot provisioning hook;
// staging and production leave it out (and gmapi refuses it with GM debug
// disabled, which formal environments are).
func TestBotProvisionerOnlyInDevAndTest(t *testing.T) {
	for env, want := range map[account.Environment]bool{account.EnvDev: true, account.EnvTest: true,
		account.EnvStaging: false, account.EnvProduction: false} {
		if got := botProvisionerFor(env, &fakeBotAccounts{}) != nil; got != want {
			t.Errorf("%s: provisioner present=%v, want %v", env, got, want)
		}
	}
}

// The adapter passes name and password through and reports account errors
// with their error codes in the form the GM service understands.
func TestBotProvisionerAdapter(t *testing.T) {
	f := &fakeBotAccounts{}
	p := botProvisionerFor(account.EnvDev, f)
	if p == nil {
		t.Fatal("no provisioner in dev")
	}
	created, err := p.ProvisionBot(context.Background(), port.GMCaller{SessionID: "s", Operator: "o"}, "bot_x_001", "pw-pw-pw-pw")
	if err != nil || !created || f.in.AccountName != "bot_x_001" || f.in.Password != "pw-pw-pw-pw" {
		t.Errorf("created=%v err=%v in=%+v", created, err, f.in)
	}
	f.err = &account.Error{Code: pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET, Field: "account_name", Detail: "bad"}
	_, err = p.ProvisionBot(context.Background(), port.GMCaller{}, "bot_y", "pw-pw-pw-pw")
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_CHARSET {
		t.Errorf("code %v err %v", port.CodeOf(err), err)
	}
	f.err = errors.New("db down")
	_, err = p.ProvisionBot(context.Background(), port.GMCaller{}, "bot_z", "pw-pw-pw-pw")
	if port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_INTERNAL {
		t.Errorf("code %v err %v", port.CodeOf(err), err)
	}
}
