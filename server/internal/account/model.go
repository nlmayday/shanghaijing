// Package account holds accounts, credentials, sessions and characters
// (P1 B line). Facts live in PostgreSQL behind the repository interfaces of
// this file; Redis only keeps sessions, tickets, leases and rate counters
// (server/internal/persist/README.md §5, §6).
package account

import (
	"context"
	"errors"
	"time"
)

// Account state codes (persist/README.md §5.2; 02_requirements/15§2.1).
const (
	AuthUnauthenticated = "UNAUTHENTICATED"
	AuthAuthenticated   = "AUTHENTICATED"

	RealnameUnverified = "UNVERIFIED"

	StatusNormal     = "NORMAL"
	StatusRestricted = "RESTRICTED"
	StatusFrozen     = "FROZEN"
	StatusBanned     = "BANNED"

	DeletionNone = "NONE"

	MethodPwd = "PASSWORD"

	LifecycleActive = "ACTIVE"
)

// Repository errors.
var (
	ErrNotFound            = errors.New("account: not found")
	ErrIdentifierTaken     = errors.New("account: identifier already registered")
	ErrNameTaken           = errors.New("account: character name taken")
	ErrSlotTaken           = errors.New("account: character slot taken")
	ErrDuplicateRequest    = errors.New("account: duplicate create request")
	ErrStaleSessionVersion = errors.New("account: session version changed")
)

// Account is one row of accounts.
type Account struct {
	ID             int64
	AuthState      string
	RealnameState  string
	Status         string
	DeletionState  string
	SessionVersion int64
	// IsTest is the account-level test mark (accounts.is_test, DEC-2026-151①).
	// It is written once, at creation, and only the bot path sets it; reads
	// never fill it — the mark is read only through IsTestAccount (P2-B17).
	IsTest bool
	// AgreementVersion and AgreementAcceptedAt are the registration
	// agreement the player accepted and when (P2-B18); zero for accounts
	// made before it and for bot accounts.
	AgreementVersion    int
	AgreementAcceptedAt time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Credential is one row of account_credentials.
type Credential struct {
	ID         int64
	AccountID  int64
	Method     string
	Identifier string // normalised login identifier
	SecretHash string // Argon2id PHC string; never logged
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Revoked    bool
}

// Character is one row of characters (plus its last map, when known).
type Character struct {
	ID              int64
	AccountID       int64
	Slot            int
	ClassID         string
	DisplayName     string
	Appearance      map[string]string
	Lifecycle       string
	CreateRequestID string
	LastLoginAt     *time.Time
	// DeleteRequestedAt and PurgeAt are set while the character is in its
	// recycle period (PENDING_DELETE, P2-B16).
	DeleteRequestedAt *time.Time
	PurgeAt           *time.Time
	LastMapID         string // from character_world_state; empty = never entered
	// RealmNode is character_progress.realm_node (P2-B09b, ISS-308); 0 when
	// the character has no progress row yet (it is at the first node).
	RealmNode int
	CreatedAt time.Time
	UpdatedAt time.Time
	// Assets are the initial containers and wallets inserted with the
	// character in its creation transaction (P2-B05); only set on create.
	Assets InitialAssetRows
}

// InitialContainer is one container a new character starts with
// (containers.kind; the capacity comes from account/inventory_rules).
// Account-level kinds (ACCOUNT_WAREHOUSE) are created once per account.
type InitialContainer struct {
	Kind     string
	Capacity int
}

// InitialAssets are the containers and wallets of a new character
// (02_requirements/15 §6.1, §7; P2-B05).
type InitialAssets struct {
	Containers []InitialContainer
	// Currencies are the character-scope currency IDs (currencies.id) that
	// get a zero-balance wallet.
	Currencies []string
}

// InitialAssetRows are InitialAssets with the IDs the creation assigned.
type InitialAssetRows struct {
	ContainerIDs []int64 // parallel to Spec.Containers
	WalletIDs    []int64 // parallel to Spec.Currencies
	Spec         InitialAssets
}

// Accounts is the account and credential repository.
type Accounts interface {
	// CreateAccount inserts the account and its credential in one
	// transaction; ErrIdentifierTaken when (method, identifier) exists.
	CreateAccount(ctx context.Context, a Account, c Credential) error
	AccountByID(ctx context.Context, id int64) (Account, error)
	// CredentialByIdentifier returns a non-revoked credential.
	CredentialByIdentifier(ctx context.Context, method, identifier string) (Credential, error)
	// CredentialByAccount returns the account's non-revoked credential of
	// one method (re-verification, P2-B16).
	CredentialByAccount(ctx context.Context, accountID int64, method string) (Credential, error)
	// BumpSessionVersion sets session_version = expected+1 when it still
	// equals expected; ErrStaleSessionVersion otherwise.
	BumpSessionVersion(ctx context.Context, accountID, expected int64, now time.Time) (int64, error)
	// UpdateSecretHash replaces a credential's hash only while it still
	// equals oldHash (rehash on login); false when it no longer does.
	UpdateSecretHash(ctx context.Context, credentialID int64, oldHash, newHash string, now time.Time) (bool, error)
	// IsTestAccount reads accounts.is_test, the only read of the account
	// test mark (P2-B17); the account events carry it (ISS-285).
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}

// Characters is the character and name repository.
type Characters interface {
	// CreateCharacter inserts the character and claims nameNorm in one
	// transaction; ErrNameTaken, ErrSlotTaken or ErrDuplicateRequest.
	CreateCharacter(ctx context.Context, c Character, nameNorm string) error
	CharacterByID(ctx context.Context, id int64) (Character, error)
	CharacterByRequest(ctx context.Context, accountID int64, requestID string) (Character, error)
	// CharactersByAccount lists the characters that hold a slot (ACTIVE and
	// PENDING_DELETE, DEC-2026-159⑦) by slot.
	CharactersByAccount(ctx context.Context, accountID int64) ([]Character, error)
	NameTaken(ctx context.Context, nameNorm string) (bool, error)
}
