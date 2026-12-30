// Package accountdb is the PostgreSQL implementation of the account
// repositories (account.Accounts, account.Characters) over the tables of
// server/internal/persist/README.md §5 (P1-B01), plus the account test mark
// reader IsTestAccount (§8.3, P2-B17).
package accountdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetinit"
)

// Constraint names PostgreSQL generates for the P1 migrations.
const (
	pgUniqueViolation     = "23505"
	conCredentialIdent    = "account_credentials_method_identifier_key"
	conCharacterRequest   = "characters_account_id_create_request_id_key"
	conCharacterSlot      = "characters_held_slot_uq" // 00039: ACTIVE and PENDING_DELETE hold the slot
	conCharacterNamesPkey = "character_names_pkey"
)

// Store implements the account repositories.
type Store struct{ pool *pgxpool.Pool }

var (
	_ account.Accounts   = (*Store)(nil)
	_ account.Characters = (*Store)(nil)
)

// New wraps a pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func uniqueConstraint(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == pgUniqueViolation {
		return pe.ConstraintName
	}
	return ""
}

func inTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("accountdb: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("accountdb: commit: %w", err)
	}
	return nil
}

// CreateAccount inserts the account and its credential in one transaction.
func (s *Store) CreateAccount(ctx context.Context, a account.Account, c account.Credential) error {
	authState := a.AuthState
	if authState == "" {
		authState = account.AuthUnauthenticated
	}
	return inTx(ctx, s.pool, func(tx pgx.Tx) error {
		version, accepted := agreementColumns(a)
		if _, err := tx.Exec(ctx, `INSERT INTO accounts (account_id, auth_state, is_test, agreement_version,
			agreement_accepted_at, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			a.ID, authState, a.IsTest, version, accepted, a.CreatedAt, a.UpdatedAt); err != nil {
			return fmt.Errorf("accountdb: insert account: %w", err)
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_credentials
			(credential_id, account_id, method, identifier, secret_hash, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			c.ID, a.ID, c.Method, c.Identifier, c.SecretHash, c.CreatedAt, c.UpdatedAt)
		if uniqueConstraint(err) == conCredentialIdent {
			return account.ErrIdentifierTaken
		}
		if err != nil {
			return fmt.Errorf("accountdb: insert credential: %w", err)
		}
		return nil
	})
}

// agreementColumns maps the accepted agreement to its two columns (P2-B18,
// 00051): both NULL when the account accepted none (bot accounts).
func agreementColumns(a account.Account) (any, any) {
	if a.AgreementVersion == 0 {
		return nil, nil
	}
	return a.AgreementVersion, a.AgreementAcceptedAt
}

// IsTestAccount reads accounts.is_test (P2-B17, DEC-2026-151①). It is the
// only read of the account test mark: asset eligibility, market, trade and
// mail call it through interfaces they define, never query the column.
// account.ErrNotFound when the account does not exist.
func (s *Store) IsTestAccount(ctx context.Context, accountID int64) (bool, error) {
	var isTest bool
	err := s.pool.QueryRow(ctx, `SELECT is_test FROM accounts WHERE account_id = $1`, accountID).Scan(&isTest)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, account.ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("accountdb: is_test of account %d: %w", accountID, err)
	}
	return isTest, nil
}

// WalletOwnerTests reads, in one query, the test mark of the account owning
// each wallet (the character's account for a character wallet): the
// wallet ledger resolves its test marks with it before a posting's
// transaction (P2-B02, one round trip instead of an owner read plus
// IsTestAccount). It is the same read of accounts.is_test as IsTestAccount,
// kept in this package. Wallets that do not exist are absent from the
// result; a wallet whose owning account is missing is account.ErrNotFound.
func (s *Store) WalletOwnerTests(ctx context.Context, walletIDs []int64) (map[int64]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT w.wallet_id, a.is_test FROM wallets w
		LEFT JOIN characters c ON c.character_id = w.owner_character_id
		LEFT JOIN accounts a ON a.account_id = COALESCE(w.owner_account_id, c.account_id)
		WHERE w.wallet_id = ANY($1)`, walletIDs)
	if err != nil {
		return nil, fmt.Errorf("accountdb: test marks of wallets %v: %w", walletIDs, err)
	}
	defer rows.Close()
	out := make(map[int64]bool, len(walletIDs))
	for rows.Next() {
		var w int64
		var isTest *bool
		if err := rows.Scan(&w, &isTest); err != nil {
			return nil, fmt.Errorf("accountdb: test marks of wallets %v: %w", walletIDs, err)
		}
		if isTest == nil {
			return nil, fmt.Errorf("accountdb: owner of wallet %d: %w", w, account.ErrNotFound)
		}
		out[w] = *isTest
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("accountdb: test marks of wallets %v: %w", walletIDs, err)
	}
	return out, nil
}

// AccountByID reads one account.
func (s *Store) AccountByID(ctx context.Context, id int64) (account.Account, error) {
	var a account.Account
	var version *int
	var accepted *time.Time
	err := s.pool.QueryRow(ctx, `SELECT account_id, auth_state, realname_state, status, deletion_state,
		session_version, agreement_version, agreement_accepted_at, created_at, updated_at FROM accounts WHERE account_id = $1`, id).
		Scan(&a.ID, &a.AuthState, &a.RealnameState, &a.Status, &a.DeletionState, &a.SessionVersion, &version, &accepted,
			&a.CreatedAt, &a.UpdatedAt)
	if version != nil && accepted != nil {
		a.AgreementVersion, a.AgreementAcceptedAt = *version, accepted.UTC()
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return a, account.ErrNotFound
	}
	if err != nil {
		return a, fmt.Errorf("accountdb: account %d: %w", id, err)
	}
	return a, nil
}

// CredentialByIdentifier returns the non-revoked credential.
func (s *Store) CredentialByIdentifier(ctx context.Context, method, identifier string) (account.Credential, error) {
	var c account.Credential
	var secret *string
	err := s.pool.QueryRow(ctx, `SELECT credential_id, account_id, method, identifier, secret_hash, created_at, updated_at
		FROM account_credentials WHERE method = $1 AND identifier = $2 AND revoked_at IS NULL`, method, identifier).
		Scan(&c.ID, &c.AccountID, &c.Method, &c.Identifier, &secret, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, account.ErrNotFound
	}
	if err != nil {
		return c, fmt.Errorf("accountdb: credential: %w", err)
	}
	if secret != nil {
		c.SecretHash = *secret
	}
	return c, nil
}

// BumpSessionVersion compares and increments session_version.
func (s *Store) BumpSessionVersion(ctx context.Context, accountID, expected int64, now time.Time) (int64, error) {
	var v int64
	err := s.pool.QueryRow(ctx, `UPDATE accounts SET session_version = session_version + 1, updated_at = $3
		WHERE account_id = $1 AND session_version = $2 RETURNING session_version`, accountID, expected, now).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, account.ErrStaleSessionVersion
	}
	if err != nil {
		return 0, fmt.Errorf("accountdb: bump session version %d: %w", accountID, err)
	}
	return v, nil
}

// RecordLogin stamps characters.last_login_at (the select card's "最近登录",
// 15 §3.2) and updated_at in one statement (one transaction); a missing
// character is account.ErrNotFound.
func (s *Store) RecordLogin(ctx context.Context, characterID int64, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE characters SET last_login_at = $2, updated_at = $2 WHERE character_id = $1`, characterID, at)
	if err != nil {
		return fmt.Errorf("accountdb: record login %d: %w", characterID, err)
	}
	if tag.RowsAffected() == 0 {
		return account.ErrNotFound
	}
	return nil
}

// UpdateSecretHash replaces a credential's hash while it still equals
// oldHash (rehash on login); false when it no longer does.
func (s *Store) UpdateSecretHash(ctx context.Context, credentialID int64, oldHash, newHash string, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE account_credentials SET secret_hash = $3, updated_at = $4
		WHERE credential_id = $1 AND secret_hash = $2 AND revoked_at IS NULL`, credentialID, oldHash, newHash, now)
	if err != nil {
		return false, fmt.Errorf("accountdb: update secret hash %d: %w", credentialID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// CreateCharacter inserts the character and claims its name in one
// transaction (README §5.5).
func (s *Store) CreateCharacter(ctx context.Context, c account.Character, nameNorm string) error {
	look, err := json.Marshal(c.Appearance)
	if err != nil {
		return fmt.Errorf("accountdb: appearance: %w", err)
	}
	if c.Appearance == nil {
		look = []byte("{}")
	}
	return inTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO characters (character_id, account_id, slot, class_id, display_name,
			appearance, create_request_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			c.ID, c.AccountID, c.Slot, c.ClassID, c.DisplayName, look, c.CreateRequestID, c.CreatedAt, c.UpdatedAt)
		switch uniqueConstraint(err) {
		case conCharacterRequest:
			return account.ErrDuplicateRequest
		case conCharacterSlot:
			return account.ErrSlotTaken
		}
		if err != nil {
			return fmt.Errorf("accountdb: insert character: %w", err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO character_names (name_norm, character_id, display_name, held_since)
			VALUES ($1, $2, $3, $4)`, nameNorm, c.ID, c.DisplayName, c.CreatedAt)
		if uniqueConstraint(err) == conCharacterNamesPkey {
			return account.ErrNameTaken
		}
		if err != nil {
			return fmt.Errorf("accountdb: claim name: %w", err)
		}
		return insertInitialAssets(ctx, tx, c)
	})
}

// insertInitialAssets creates the character's initial containers and
// wallets in its creation transaction (P2-B05, CORE-001).
func insertInitialAssets(ctx context.Context, tx pgx.Tx, c account.Character) error {
	a := c.Assets
	if len(a.ContainerIDs) != len(a.Spec.Containers) || len(a.WalletIDs) != len(a.Spec.Currencies) {
		return fmt.Errorf("accountdb: initial asset IDs do not match the spec")
	}
	cs := make([]assetinit.Container, len(a.Spec.Containers))
	for i, s := range a.Spec.Containers {
		cs[i] = assetinit.Container{ID: a.ContainerIDs[i], Kind: s.Kind, Capacity: s.Capacity}
	}
	ws := make([]assetinit.Wallet, len(a.Spec.Currencies))
	for i, cur := range a.Spec.Currencies {
		ws[i] = assetinit.Wallet{ID: a.WalletIDs[i], Currency: cur}
	}
	if _, err := assetinit.Insert(ctx, tx, c.ID, c.AccountID, cs, ws, c.CreatedAt); err != nil {
		return fmt.Errorf("accountdb: initial assets of %d: %w", c.ID, err)
	}
	return nil
}

const characterCols = `c.character_id, c.account_id, c.slot, c.class_id, c.display_name, c.appearance,
	c.lifecycle, c.create_request_id, c.last_login_at, coalesce(w.map_id, ''), coalesce(p.realm_node, 0),
	c.delete_requested_at, c.purge_at, c.created_at, c.updated_at
	FROM characters c LEFT JOIN character_world_state w ON w.character_id = c.character_id
	LEFT JOIN character_progress p ON p.character_id = c.character_id`

func scanCharacter(row pgx.Row) (account.Character, error) {
	var c account.Character
	var slot, node int16
	var look []byte
	if err := row.Scan(&c.ID, &c.AccountID, &slot, &c.ClassID, &c.DisplayName, &look, &c.Lifecycle,
		&c.CreateRequestID, &c.LastLoginAt, &c.LastMapID, &node, &c.DeleteRequestedAt, &c.PurgeAt, &c.CreatedAt,
		&c.UpdatedAt); err != nil {
		return c, err
	}
	c.Slot, c.RealmNode = int(slot), int(node)
	if err := json.Unmarshal(look, &c.Appearance); err != nil {
		return c, fmt.Errorf("accountdb: appearance of %d: %w", c.ID, err)
	}
	return c, nil
}

func (s *Store) oneCharacter(ctx context.Context, where string, args ...any) (account.Character, error) {
	c, err := scanCharacter(s.pool.QueryRow(ctx, "SELECT "+characterCols+" WHERE "+where, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, account.ErrNotFound
	}
	if err != nil {
		return c, fmt.Errorf("accountdb: character: %w", err)
	}
	return c, nil
}

// CharacterByID reads one character.
func (s *Store) CharacterByID(ctx context.Context, id int64) (account.Character, error) {
	return s.oneCharacter(ctx, "c.character_id = $1", id)
}

// CharacterByRequest reads the character created by requestID.
func (s *Store) CharacterByRequest(ctx context.Context, accountID int64, requestID string) (account.Character, error) {
	return s.oneCharacter(ctx, "c.account_id = $1 AND c.create_request_id = $2", accountID, requestID)
}

// CharactersByAccount lists the characters that hold a slot (ACTIVE and
// PENDING_DELETE, DEC-2026-159⑦) by slot.
func (s *Store) CharactersByAccount(ctx context.Context, accountID int64) ([]account.Character, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+characterCols+
		" WHERE c.account_id = $1 AND c.lifecycle IN ('ACTIVE', 'PENDING_DELETE') ORDER BY c.slot", accountID)
	if err != nil {
		return nil, fmt.Errorf("accountdb: list characters: %w", err)
	}
	defer rows.Close()
	var out []account.Character
	for rows.Next() {
		c, err := scanCharacter(rows)
		if err != nil {
			return nil, fmt.Errorf("accountdb: list characters: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("accountdb: list characters: %w", err)
	}
	return out, nil
}

// NameTaken reports whether a normalised name is held or reserved.
func (s *Store) NameTaken(ctx context.Context, nameNorm string) (bool, error) {
	var taken bool
	if err := s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM character_names WHERE name_norm = $1)", nameNorm).Scan(&taken); err != nil {
		return false, fmt.Errorf("accountdb: name taken: %w", err)
	}
	return taken, nil
}
