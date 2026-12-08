// Package assetinit inserts a character's initial containers and wallets
// (P2-B05; 02_requirements/15 §6.1, §7; CORE-001 初始资产一次性成立). The
// same statements serve character creation (inside its transaction) and
// the one-time back-fill of P1 characters on first entry: every insert is
// ON CONFLICT DO NOTHING on the one-per-owner-and-kind (and
// one-per-owner-and-currency) unique indexes, so running it again creates
// nothing, and the account warehouse exists once per account.
package assetinit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the part of a pgx transaction or pool the inserts use.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Container is one container to create.
type Container struct {
	ID       int64
	Kind     string // containers.kind
	Capacity int
}

// Wallet is one zero-balance character wallet to create.
type Wallet struct {
	ID       int64
	Currency string // currencies.id
}

// AccountKind is the container kind owned by the account, not the character.
const AccountKind = "ACCOUNT_WAREHOUSE"

// Insert creates the containers and wallets that do not exist yet for the
// character (and its account) and reports how many rows it inserted.
func Insert(ctx context.Context, q Querier, character, account int64, cs []Container, ws []Wallet, now time.Time) (int, error) {
	if character <= 0 || account <= 0 {
		return 0, errors.New("assetinit: character and account are required")
	}
	n := 0
	for _, c := range cs {
		tag, err := insertContainer(ctx, q, character, account, c, now)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	for _, w := range ws {
		tag, err := q.Exec(ctx, `INSERT INTO wallets (wallet_id, owner_character_id, currency_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4) ON CONFLICT (owner_character_id, currency_id)
			WHERE owner_character_id IS NOT NULL DO NOTHING`, w.ID, character, w.Currency, now)
		if err != nil {
			return n, fmt.Errorf("assetinit: wallet %s of %d: %w", w.Currency, character, err)
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

func insertContainer(ctx context.Context, q Querier, character, account int64, c Container, now time.Time) (pgconn.CommandTag, error) {
	if c.ID <= 0 || c.Capacity < 0 || c.Kind == "" {
		return pgconn.CommandTag{}, fmt.Errorf("assetinit: bad container %+v", c)
	}
	var tag pgconn.CommandTag
	var err error
	if c.Kind == AccountKind {
		tag, err = q.Exec(ctx, `INSERT INTO containers (container_id, kind, owner_account_id, capacity, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $5) ON CONFLICT (owner_account_id, kind)
			WHERE owner_account_id IS NOT NULL DO NOTHING`, c.ID, c.Kind, account, c.Capacity, now)
	} else {
		tag, err = q.Exec(ctx, `INSERT INTO containers (container_id, kind, owner_character_id, capacity, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $5) ON CONFLICT (owner_character_id, kind)
			WHERE owner_character_id IS NOT NULL DO NOTHING`, c.ID, c.Kind, character, c.Capacity, now)
	}
	if err != nil {
		return tag, fmt.Errorf("assetinit: container %s of %d: %w", c.Kind, character, err)
	}
	return tag, nil
}
