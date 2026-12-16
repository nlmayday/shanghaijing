package account

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Lease is the holder of a character's online lease
// (persist/README.md §6.2: "<node_id>:<conn_id>:<session_version>").
type Lease struct {
	Node           string
	Conn           string
	SessionVersion int64
}

// String formats the lease value.
func (l Lease) String() string {
	return l.Node + ":" + l.Conn + ":" + strconv.FormatInt(l.SessionVersion, 10)
}

// ParseLease reads a lease value.
func ParseLease(s string) (Lease, error) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return Lease{}, fmt.Errorf("account: lease %q", s)
	}
	v, err := strconv.ParseInt(s[i+1:], 10, 64)
	node, conn, ok := strings.Cut(s[:i], ":")
	if err != nil || !ok || node == "" || conn == "" {
		return Lease{}, fmt.Errorf("account: lease %q", s)
	}
	return Lease{Node: node, Conn: conn, SessionVersion: v}, nil
}

// LeaseReader reads characters' online leases (written by world entry,
// P1-B09). Errors mean the store is unavailable.
type LeaseReader interface {
	CharacterLease(ctx context.Context, characterID int64) (string, bool, error)
	// AccountLease reads lease:acct:<account_id>, the account's online
	// character (P1-B10 login check).
	AccountLease(ctx context.Context, accountID int64) (int64, bool, error)
}

// CharacterView is a character card: the character plus derived state.
type CharacterView struct {
	Character
	RealmNode int
	Online    bool
}

// Roster is the character-selection page.
type Roster struct {
	Characters  []CharacterView
	SlotCount   int
	OpenClasses []string
}

// ListCharacters lists the session's own characters (P1-B06). The realm
// node is the character's stored node (P2-B09b, ISS-308), the
// configuration's first node while it has none (DEC-2026-108); no
// composite score exists anywhere (15§3.2).
func (s *Service) ListCharacters(ctx context.Context, p Principal) (Roster, error) {
	chars, err := s.d.Characters.CharactersByAccount(ctx, p.AccountID)
	if err != nil {
		return Roster{}, unavailable(err)
	}
	out := Roster{SlotCount: s.cfg.Characters.SlotCount, OpenClasses: s.cfg.Characters.OpenClasses()}
	for _, c := range chars {
		_, online, err := s.d.Leases.CharacterLease(ctx, c.ID)
		if err != nil {
			return Roster{}, unavailable(err)
		}
		node := c.RealmNode
		if node < 1 {
			node = s.cfg.Characters.InitialNode
		}
		out.Characters = append(out.Characters, CharacterView{Character: s.cfg.Characters.cardMap(c), RealmNode: node, Online: online})
	}
	return out, nil
}

// SelectCharacter issues a connection ticket for one of the session's
// characters (P1-B06, P1-B10). A lease held by this same session (a
// dropped connection not yet detected, on this or another character of
// the account) does not block: the ticket is issued at once and the
// gateway replaces the old connection when the new one enters the world
// (DEC-2026-118⑤: reconnect, no confirmation, no waiting). A lease left by
// a superseded session is cleared through the gateway first; while it is
// still held the answer is AUTH_CHARACTER_SETTLING. Another device online
// with a valid session cannot exist here: one authoritative session per
// account, so its login already went through the takeover.
func (s *Service) SelectCharacter(ctx context.Context, p Principal, characterID int64) (IssuedTicket, error) {
	c, err := s.d.Characters.CharacterByID(ctx, characterID)
	if err == nil && c.AccountID == p.AccountID && c.Lifecycle == LifecyclePendingDelete {
		// P2-B16: the recycling card is listed but cannot log in (15 §3.3).
		return IssuedTicket{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE, "character_id", "in its recycle period")
	}
	if err == nil && (c.AccountID != p.AccountID || c.Lifecycle != LifecycleActive) {
		err = ErrNotFound
	}
	if err != nil {
		if err == ErrNotFound {
			return IssuedTicket{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "character_id", "not a character of this account")
		}
		return IssuedTicket{}, unavailable(err)
	}
	if err := s.checkLeases(ctx, p, characterID); err != nil {
		return IssuedTicket{}, err
	}
	return s.IssueTicket(ctx, p, characterID)
}

// blockingLease finds the lease in the way of entering with characterID:
// its own, or that of the account's online character.
func (s *Service) blockingLease(ctx context.Context, accountID, characterID int64) (int64, string, bool, error) {
	if h, held, err := s.d.Leases.CharacterLease(ctx, characterID); err != nil || held {
		return characterID, h, held, err
	}
	other, ok, err := s.d.Leases.AccountLease(ctx, accountID)
	if err != nil || !ok || other == characterID {
		return 0, "", false, err
	}
	h, held, err := s.d.Leases.CharacterLease(ctx, other)
	return other, h, held, err
}

// checkLeases lets this session's own lease through and clears a
// superseded session's lease through the gateway.
func (s *Service) checkLeases(ctx context.Context, p Principal, characterID int64) error {
	holderChar, holder, held, err := s.blockingLease(ctx, p.AccountID, characterID)
	if err != nil {
		return unavailable(err)
	}
	if !held {
		return nil
	}
	if l, perr := ParseLease(holder); perr == nil && l.SessionVersion == p.SessionVersion {
		return nil
	}
	s.endOlder(ctx, p.AccountID, p.SessionVersion)
	if _, still, err := s.d.Leases.CharacterLease(ctx, holderChar); err != nil {
		return unavailable(err)
	} else if still {
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_CHARACTER_SETTLING, "character_id", "superseded session still leaving")
	}
	return nil
}
