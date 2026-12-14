package port

import "context"

// TestMarks reads a character's account-level test mark (accounts.is_test,
// DEC-2026-151①) by character ID: the character's account, then
// persist/accountdb.Store.IsTestAccount (ISS-285, 总指挥 2026-12-10; the
// adapter is wired in cmd/shj-gameserver). The world uses it for events it
// emits about a character that may already have left the world (refund
// audits, compensated trips), never on a map loop.
type TestMarks interface {
	TestCharacter(ctx context.Context, c CharacterID) (bool, error)
}
