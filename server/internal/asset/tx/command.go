// Package tx is the asset command executor (P2-B03; 05_technology/02 §1,
// §2, §17, §19): the request envelope, the idempotency key, the handler
// registry and the transaction that runs one asset command. One asset
// command is one database transaction: the executor opens it, takes the
// business locks in the global order, runs the handler, writes the result
// row in the same transaction and commits. Only a committed transaction is
// a fact. A repeated request_id returns the stored result; a different
// body under the same request_id is REQUEST_ID_REUSED.
//
// Results are the five of §2. SUCCESS, REJECTED and FAILED_FINAL are
// stored (asset_requests, account_asset_requests; persist README §8.4);
// FAILED_RETRYABLE is returned only when nothing was committed and UNKNOWN
// only when the commit outcome cannot be told, neither is stored.
//
// The SQL lives in persist/requestdb, which implements Store.
package tx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Scope is who initiated a command, and so where its request_id is unique
// (DEC-2026-163①): characters by (character_id, request_id), account-level
// commands (account warehouse, character delete and restore, account
// settings) by (account_id, request_id).
type Scope string

// Scopes.
const (
	ScopeCharacter Scope = "CHARACTER"
	ScopeAccount   Scope = "ACCOUNT"
)

// Valid reports whether s is one of the two scopes.
func (s Scope) Valid() bool { return s == ScopeCharacter || s == ScopeAccount }

// Status is a command result (05_technology/02 §2; AssetResult).
type Status string

// The five results; the names are the stored values.
const (
	StatusSuccess   Status = "SUCCESS"
	StatusRejected  Status = "REJECTED"
	StatusRetryable Status = "FAILED_RETRYABLE"
	StatusFinal     Status = "FAILED_FINAL"
	StatusUnknown   Status = "UNKNOWN"
)

// Stored reports whether results of this status are kept for replay.
func (s Status) Stored() bool {
	return s == StatusSuccess || s == StatusRejected || s == StatusFinal
}

var statusProto = map[Status]pb.AssetResult{
	StatusSuccess:   pb.AssetResult_ASSET_RESULT_SUCCESS,
	StatusRejected:  pb.AssetResult_ASSET_RESULT_REJECTED,
	StatusRetryable: pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE,
	StatusFinal:     pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
	StatusUnknown:   pb.AssetResult_ASSET_RESULT_UNKNOWN,
}

// Proto returns the protocol value; an unknown status is UNSPECIFIED.
func (s Status) Proto() pb.AssetResult { return statusProto[s] }

// Key is the idempotency key of one result: the initiator, its request_id
// and, for pickups, the drop (one result per drop, DEC-2026-160②).
type Key struct {
	Scope     Scope
	Actor     int64 // character ID or account ID, by Scope
	RequestID string
	SubKey    string
}

// maxRequestID is the request_id length the result tables accept.
const maxRequestID = 128

// Command is the request envelope of §2 as the server sees it: actor and
// account come from the connection, SubmittedAt and Tick are recorded on
// receipt, never filled by the client.
type Command struct {
	Key
	Account        int64 // the owning account (equal to Actor for account scope)
	Operation      pb.AssetOperation
	RequestHash    string // HashCommand of the body: same request_id, other body is REQUEST_ID_REUSED
	ConfigHashSeen string // empty: the client did not state one
	TargetIDs      []int64
	Body           *pb.AssetCommand // nil for server-built commands
	// Payload is the body of a server-built command (NewServerCommand; GM
	// grant), never set from a client message. Its hash is the request hash.
	Payload     proto.Message
	SubmittedAt time.Time
	Tick        uint64 // server tick of receipt (NFR-OBS-006)
	TraceID     string
	// Reserved are the amounts, by currency ID, the initiator's other
	// in-flight commands hold in the map loop (05_technology/02 §1.1
	// reserved_amount): a debit handler checks balance − Reserved ≥ its
	// amount inside the transaction. Not part of the request hash.
	Reserved map[string]int64
	// NPC is the configured npc_id of the NPC the command names
	// (npc_entity_id), resolved by the map loop's precheck (ISS-306⑤); empty
	// when the command names none or no loop resolved it. Not part of the
	// request hash: business events report it, rules never read it.
	NPC string
	// Spot is where the map loop saw the actor when it reported the fact
	// that led to a server-built command (the tutorial weapon drops there,
	// ISS-331); zero when none. Not part of the request hash: a retry of a
	// committed command returns the stored result whatever it holds.
	Spot Spot
	// Malformed is set by FromProto when the key is usable but the body is
	// not (a bad target ID): the executor stores FAILED_FINAL
	// INVALID_ARGUMENT for it, so a resend gets the same answer.
	Malformed error
	// Refused is the code a map loop rejected the command with before the
	// kernel (world precheck, a target held by another pending command):
	// the executor stores REJECTED with it unless the request already has
	// a result.
	Refused pb.ErrorCode
	// SubKeyOrder are the sub keys of the whole request in the order the
	// initiator sent them (pickup: the frame's drop IDs, deduplicated, the
	// ones the map loop refused included), for a per-sub-key command only.
	// Not part of the request hash. Each sub key's stored result records
	// it (AssetCommandResult.pickups, drop IDs only), so a query by
	// request_id alone lays the merged result out in this order and names
	// the sub keys that have no result (ISS-409).
	SubKeyOrder []string
}

// Spot is a position on a map instance, in millimetres.
type Spot struct {
	MapID, MapInstance string
	XMM, YMM           int32
}

// Known reports a spot with a map instance.
func (s Spot) Known() bool { return s.MapInstance != "" && s.MapID != "" }

// FromProto builds the server-side command of a client AssetCommand.
func FromProto(scope Scope, actor, account int64, c *pb.AssetCommand, submitted time.Time, tick uint64) (Command, error) {
	if c == nil {
		return Command{}, fmt.Errorf("%w: no command", ErrInvalid)
	}
	hash, err := HashCommand(c)
	if err != nil {
		return Command{}, err
	}
	cmd := Command{Key: Key{Scope: scope, Actor: actor, RequestID: c.GetRequestId()}, Account: account,
		Operation: c.GetOperation(), RequestHash: hash, ConfigHashSeen: c.GetConfigHashSeen(),
		Body: c, SubmittedAt: submitted, Tick: tick}
	if err := cmd.validate(); err != nil {
		return Command{}, err
	}
	cmd.TargetIDs = make([]int64, 0, len(c.GetTargetIds()))
	for _, s := range c.GetTargetIds() {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil || v <= 0 {
			// The key is usable: the executor stores the refusal (Malformed).
			cmd.TargetIDs, cmd.Malformed = nil, fmt.Errorf("%w: target id %q", ErrInvalid, s)
			return cmd, cmd.Malformed
		}
		cmd.TargetIDs = append(cmd.TargetIDs, v)
	}
	return cmd, nil
}

// NewServerCommand builds a command the server assembles itself (P2-S06 GM
// grant): no client body, the payload is handed to the handler as is and
// its content hash is the request hash, so a resend with other content is
// REQUEST_ID_REUSED like a client command.
func NewServerCommand(scope Scope, actor, account int64, op pb.AssetOperation, requestID string, payload proto.Message,
	submitted time.Time) (Command, error) {
	if payload == nil {
		return Command{}, fmt.Errorf("%w: server command without payload", ErrInvalid)
	}
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(payload)
	if err != nil {
		return Command{}, fmt.Errorf("tx: hash payload: %w", err)
	}
	sum := sha256.Sum256(b)
	cmd := Command{Key: Key{Scope: scope, Actor: actor, RequestID: requestID}, Account: account, Operation: op,
		RequestHash: hex.EncodeToString(sum[:]), Payload: payload, SubmittedAt: submitted}
	if err := cmd.validate(); err != nil {
		return Command{}, err
	}
	return cmd, nil
}

// HashCommand is the content hash of a command body: every field counts
// (DEC-2026-144②), serialized deterministically.
func HashCommand(c *pb.AssetCommand) (string, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("tx: hash command: %w", err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func (c Command) validate() error {
	switch {
	case !c.Scope.Valid() || c.Actor <= 0 || c.Account <= 0:
		return fmt.Errorf("%w: scope %q actor %d account %d", ErrInvalid, c.Scope, c.Actor, c.Account)
	case c.Scope == ScopeAccount && c.Actor != c.Account:
		return fmt.Errorf("%w: account command actor %d is not account %d", ErrInvalid, c.Actor, c.Account)
	case c.RequestID == "" || len(c.RequestID) > maxRequestID:
		return fmt.Errorf("%w: request_id length %d", ErrInvalid, len(c.RequestID))
	case c.Operation == pb.AssetOperation_ASSET_OPERATION_UNSPECIFIED:
		return fmt.Errorf("%w: operation unspecified", ErrInvalid)
	case c.RequestHash == "":
		return fmt.Errorf("%w: request hash missing", ErrInvalid)
	}
	return nil
}
