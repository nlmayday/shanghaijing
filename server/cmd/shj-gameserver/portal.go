package main

import (
	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
)

// portal serves the login page's pre-login reads (P2-B18): the configured
// server list, the current registration agreement and the announcement
// board.
type portal struct {
	servers []account.ServerEntry
	account *account.Service
	notices *announce.Board
}

func (p portal) Servers() []account.ServerEntry    { return p.servers }
func (p portal) Agreement() account.AgreementRules { return p.account.Agreement() }
func (p portal) Announcements() []announce.Entry   { return p.notices.Current() }
