package main

import (
	"context"
	"errors"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// botAccounts is the account service side of bot provisioning.
type botAccounts interface {
	ProvisionBot(ctx context.Context, in account.ProvisionBotInput) (int64, bool, error)
}

// botProvisionerFor returns the GM bot provisioning hook for dev and test
// environments and nil for staging and production (DEC-2026-142①).
func botProvisionerFor(env account.Environment, svc botAccounts) gmapi.BotProvisioner {
	if env.Formal() {
		return nil
	}
	return botAdapter{svc: svc}
}

// botAdapter lets the GM service call the account service; account errors
// are re-expressed as port errors with the same code.
type botAdapter struct{ svc botAccounts }

func (a botAdapter) ProvisionBot(ctx context.Context, by port.GMCaller, name, password string) (bool, error) {
	_, created, err := a.svc.ProvisionBot(ctx, account.ProvisionBotInput{RequestID: by.SessionID, AccountName: name, Password: password})
	var ae *account.Error
	if errors.As(err, &ae) {
		return false, port.Errorf(ae.Code, "%s: %s", ae.Field, ae.Detail)
	}
	return created, err
}
