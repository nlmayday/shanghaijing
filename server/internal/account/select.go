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
// node is the configuration's first node for everyone in P1
// (DEC-2026-108); no composite score exists anywhere (15§3.2).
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
		out.Characters = append(out.Characters, CharacterView{Character: c, RealmNode: s.cfg.Characters.InitialNode, Online: online})
	}
	return out, nil
}

// SelectCharacter issues a connection ticket for one of the session's
// characters. A character held online by another session answers
// CHARACTER_ONLINE for the takeover flow (P1-B10); one held by this same
// session (a reconnect after a drop) is selected directly.
func (s *Service) SelectCharacter(ctx context.Context, p Principal, characterID int64) (IssuedTicket, error) {
	c, err := s.d.Characters.CharacterByID(ctx, characterID)
	if err == nil && (c.AccountID != p.AccountID || c.Lifecycle != LifecycleActive) {
		err = ErrNotFound
	}
	if err != nil {
		if err == ErrNotFound {
			return IssuedTicket{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "character_id", "not a character of this account")
		}
		return IssuedTicket{}, unavailable(err)
	}
	holder, held, err := s.d.Leases.CharacterLease(ctx, characterID)
	if err != nil {
		return IssuedTicket{}, unavailable(err)
	}
	if held {
		l, perr := ParseLease(holder)
		if perr != nil || l.SessionVersion != p.SessionVersion {
			return IssuedTicket{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE, "character_id", "character online in another session")
		}
	}
	return s.IssueTicket(ctx, p, characterID)
}
