package progressdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// GMNodeSet is one gm_realm_node_sets row (00049, P2-S06b): the audit of
// a GM realm node set on a test character.
type GMNodeSet struct {
	CharacterID int64
	RequestID   string
	AccountID   int64
	Operator    string
	From, To    int
	ConfigHash  string
	At          time.Time
}

// InsertGMNodeSet writes the audit row in the command's transaction.
func InsertGMNodeSet(ctx context.Context, q Querier, s GMNodeSet) error {
	if _, err := q.Exec(ctx, `INSERT INTO gm_realm_node_sets (character_id, request_id, account_id, operator,
		node_from, node_to, config_hash, set_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		s.CharacterID, s.RequestID, s.AccountID, s.Operator, s.From, s.To, s.ConfigHash, s.At); err != nil {
		return fmt.Errorf("progressdb: gm node set %d/%s: %w", s.CharacterID, s.RequestID, err)
	}
	return nil
}

// GMNodeSetOf reads the audit row of a request; found is false without
// one (the command was refused or never ran).
func GMNodeSetOf(ctx context.Context, q Querier, character int64, requestID string) (GMNodeSet, bool, error) {
	s := GMNodeSet{CharacterID: character, RequestID: requestID}
	err := q.QueryRow(ctx, `SELECT account_id, operator, node_from, node_to, config_hash, set_at FROM gm_realm_node_sets
		WHERE character_id = $1 AND request_id = $2`, character, requestID).
		Scan(&s.AccountID, &s.Operator, &s.From, &s.To, &s.ConfigHash, &s.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return GMNodeSet{}, false, nil
	}
	if err != nil {
		return GMNodeSet{}, false, fmt.Errorf("progressdb: gm node set %d/%s: %w", character, requestID, err)
	}
	return s, true, nil
}
