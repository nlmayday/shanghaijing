// Package memstore keeps the persistence interfaces in process memory for
// the local test range (make range, P1-D15) and for tests. Nothing here is
// ever a fact of the game: a process restart forgets it all, and every
// account it holds is test-marked (test-range.md TR-32).
//
// Red line (P1-D15): no asset produced in the local range may reach a
// dev-host database. Only the shjrange build of shj-gameserver links this
// package; the build that make build and make deploy produce refuses to
// start with in-memory storage (cmd/shj-gameserver range_off.go), and the
// range build never opens PostgreSQL or Redis.
//
// The interfaces are the consumers' (account, gateway, world/port,
// domain/announce); Store hands out one view per interface over the same
// memory.
package memstore

import (
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Store is the whole in-memory database of one range process.
type Store struct {
	clk clock.Clock

	mu       sync.Mutex
	accts    map[int64]account.Account
	creds    map[string]account.Credential // method/identifier
	chars    map[int64]account.Character
	names    map[string]int64 // normalised name → character
	sessions sessionTables
	leases   leaseTables
	states   map[port.CharacterID]port.CharacterState
	notices  map[int64]announce.Record
}

// New returns an empty store; clk dates lease expiries.
func New(clk clock.Clock) *Store {
	return &Store{clk: clk, accts: map[int64]account.Account{}, creds: map[string]account.Credential{},
		chars: map[int64]account.Character{}, names: map[string]int64{}, sessions: newSessionTables(),
		leases: newLeaseTables(), states: map[port.CharacterID]port.CharacterState{},
		notices: map[int64]announce.Record{}}
}

// Accounts is account.Accounts (and the test mark reader).
func (s *Store) Accounts() *Accounts { return (*Accounts)(s) }

// Characters is account.Characters and the gateway's CharacterReader.
func (s *Store) Characters() *Characters { return (*Characters)(s) }

// Sessions is account.SessionStore.
func (s *Store) Sessions() *Sessions { return (*Sessions)(s) }

// Limiter is account.AuthLimiter: the local range never rate-limits.
func (s *Store) Limiter() Limiter { return Limiter{} }

// Leases is gateway.LeaseStore and account.LeaseReader.
func (s *Store) Leases() *Leases { return (*Leases)(s) }

// WorldState is port.StateStore.
func (s *Store) WorldState() *WorldState { return (*WorldState)(s) }

// Announcements is announce.Store.
func (s *Store) Announcements() *Announcements { return (*Announcements)(s) }
