package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// ingestLimits bound a client upload; they cover what the client sends
// (P1-C13 telemetry-config.json: 50 events, 16384 bytes per request).
var ingestLimits = telemetry.IngestConfig{MaxBatch: 64, MaxBodyBytes: 32 << 10}

// Subject fields of the account package's events, lifted to the event's
// identity (P1-D10 adapter note).
const (
	fieldAccountID   = "account_id"
	fieldCharacterID = "character_id"
)

// accountEvents adapts account.Events to the telemetry sink. A malformed
// event is logged and dropped; Emit never blocks (the sink only queues).
type accountEvents struct {
	out telemetry.Emitter
	clk clock.Clock
	log log.Logger
}

var _ account.Events = accountEvents{}

func (a accountEvents) Emit(ctx context.Context, e account.Event) {
	ev, err := a.convert(e)
	if err == nil {
		err = a.out.Emit(ev)
	}
	if err != nil {
		a.log.Warn(ctx, "telemetry: account event dropped", slog.String("event", e.Name), slog.String("error", err.Error()))
	}
}

func (a accountEvents) convert(e account.Event) (telemetry.Event, error) {
	rest := make(map[string]any, len(e.Fields))
	ev := telemetry.Event{Name: e.Name, OccurredUnixMs: a.clk.Now().UnixMilli(), TestMarked: e.TestMarked}
	for k, v := range e.Fields {
		switch k {
		case fieldAccountID, fieldCharacterID:
			id, err := idOf(v)
			if err != nil {
				return telemetry.Event{}, fmt.Errorf("%s: %w", k, err)
			}
			if k == fieldAccountID {
				ev.Account = id
			} else {
				ev.Character = id
			}
		default:
			rest[k] = v
		}
	}
	fields, err := telemetry.FieldsFromMap(rest)
	if err != nil {
		return telemetry.Event{}, err
	}
	ev.Fields = fields
	return ev, nil
}

func idOf(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case string:
		return strconv.ParseInt(x, 10, 64)
	}
	return 0, fmt.Errorf("unsupported ID type %T", v)
}

// authenticator is the account service's session check.
type authenticator interface {
	Authenticate(ctx context.Context, sessionToken string) (account.Principal, error)
}

// sessionVerifier implements telemetry.SessionVerifier with the account
// service. The session ID is "<account>.<session version>": stable for the
// session, changed by a new login, and neither the token nor its hash.
type sessionVerifier struct{ auth authenticator }

var _ telemetry.SessionVerifier = sessionVerifier{}

func (v sessionVerifier) VerifyClientSession(ctx context.Context, token string) (telemetry.ClientSession, error) {
	p, err := v.auth.Authenticate(ctx, token)
	if err != nil {
		return telemetry.ClientSession{}, err
	}
	return telemetry.ClientSession{AccountID: p.AccountID,
		SessionID: strconv.FormatInt(p.AccountID, 10) + "." + strconv.FormatInt(p.SessionVersion, 10)}, nil
}
