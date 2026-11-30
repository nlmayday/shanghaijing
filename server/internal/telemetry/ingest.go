package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// IngestPath is the client upload route (P1-D10; P1-C13 sends here).
//
// Request: POST, header "Authorization: Bearer <session token>", body
//
//	{"events":[{"name":"ui.screen.loaded","schema_version":1,"occurred_at_ms":…,
//	  "platform":"WEB_PC","device_tier":"MID","input_type":"TOUCH",
//	  "request_id":"…(optional)","fields":{…}}]}
//
// Reply 200 {"accepted":n,"dropped":m} after the accepted events are
// written; 401 without a valid session; 413 over the batch or body limit;
// 400 for a body that is not that JSON. Events that are not registered as
// client events, carry a forbidden field name (passwords, tokens, real
// names, chat text) or bad envelope values are dropped and counted.
const IngestPath = "/telemetry/v1/client-events"

// maxClientString bounds client string values (NFR-SEC-002 length checks).
const maxClientString = 256

// ClientSession is a verified player session. SessionID is a stable
// non-secret identifier, never the token.
type ClientSession struct {
	AccountID   int64
	CharacterID int64
	SessionID   string
}

// SessionVerifier checks the bearer token of an upload. It is declared
// here, where it is used; the account service implements it at assembly
// (P1-D11).
type SessionVerifier interface {
	VerifyClientSession(ctx context.Context, token string) (ClientSession, error)
}

// IngestConfig bounds an upload.
type IngestConfig struct {
	MaxBatch     int
	MaxBodyBytes int64
}

type ingestHandler struct {
	s   *Sink
	v   SessionVerifier
	cfg IngestConfig
}

// NewIngestHandler returns the client upload handler.
func NewIngestHandler(s *Sink, v SessionVerifier, cfg IngestConfig) (http.Handler, error) {
	if s == nil || v == nil {
		return nil, errors.New("telemetry: ingest: sink and session verifier are required")
	}
	if cfg.MaxBatch < 1 || cfg.MaxBodyBytes < 1 {
		return nil, errors.New("telemetry: ingest: MaxBatch and MaxBodyBytes must be positive")
	}
	return &ingestHandler{s: s, v: v, cfg: cfg}, nil
}

type wireEvent struct {
	Name          string                     `json:"name"`
	SchemaVersion int                        `json:"schema_version"`
	OccurredAtMs  int64                      `json:"occurred_at_ms"`
	Platform      string                     `json:"platform"`
	DeviceTier    string                     `json:"device_tier"`
	InputType     string                     `json:"input_type"`
	RequestID     string                     `json:"request_id"`
	Fields        map[string]json.RawMessage `json:"fields"`
}

type clientBatch struct {
	Events []wireEvent `json:"events"`
}

type wireReply struct {
	Accepted int `json:"accepted"`
	Dropped  int `json:"dropped"`
}

func (h *ingestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		http.Error(w, "session required", http.StatusUnauthorized)
		return
	}
	sess, err := h.v.VerifyClientSession(r.Context(), token)
	if err != nil || sess.AccountID == 0 {
		http.Error(w, "session required", http.StatusUnauthorized)
		return
	}
	batch, status := h.readBatch(w, r)
	if status != 0 {
		http.Error(w, http.StatusText(status), status)
		return
	}
	rep, err := h.ingest(r.Context(), sess, batch.Events)
	if err != nil {
		http.Error(w, "telemetry unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rep)
}

func (h *ingestHandler) readBatch(w http.ResponseWriter, r *http.Request) (clientBatch, int) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.cfg.MaxBodyBytes))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return clientBatch{}, http.StatusRequestEntityTooLarge
	}
	if err != nil {
		return clientBatch{}, http.StatusBadRequest
	}
	var b clientBatch
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return clientBatch{}, http.StatusBadRequest
	}
	if len(b.Events) > h.cfg.MaxBatch {
		return clientBatch{}, http.StatusRequestEntityTooLarge
	}
	return b, 0
}

func (h *ingestHandler) ingest(ctx context.Context, sess ClientSession, evs []wireEvent) (wireReply, error) {
	var rep wireReply
	waits := make([]chan error, 0, len(evs))
	for i := range evs {
		ev, err := h.convert(sess, &evs[i])
		if err != nil {
			h.s.count(err)
			rep.Dropped++
			continue
		}
		done, err := h.s.emitWait(ev)
		if err != nil {
			rep.Dropped++
			continue
		}
		waits = append(waits, done)
	}
	for _, done := range waits {
		if err := wait(ctx, done); err != nil {
			return rep, err
		}
		rep.Accepted++
	}
	return rep, nil
}

var (
	platforms   = map[string]bool{"WEB_PC": true, "WEB_MOBILE": true, "ANDROID": true, "IOS": true}
	deviceTiers = map[string]bool{"LOW": true, "MID": true, "HIGH": true}
	inputTypeRe = regexp.MustCompile(`^[A-Z][A-Z_]{0,31}$`)
)

// convert checks a client event's envelope and fields and builds the Event
// the sink validates against the registry.
func (h *ingestHandler) convert(sess ClientSession, ce *wireEvent) (Event, error) {
	ev := Event{Name: ce.Name, SchemaVersion: ce.SchemaVersion, OccurredUnixMs: ce.OccurredAtMs,
		Account: sess.AccountID, Character: sess.CharacterID, SessionID: sess.SessionID,
		Platform: ce.Platform, DeviceTier: ce.DeviceTier, InputType: ce.InputType, RequestID: ce.RequestID}
	for k := range ce.Fields {
		if Forbidden(k) {
			return ev, reject(ReasonForbidden, &ev, "field %q is forbidden", k)
		}
	}
	spec, ok := h.s.cfg.Registry.Lookup(ce.Name)
	if !ok {
		return ev, reject(ReasonUnregistered, &ev, "event name not in events.yaml")
	}
	if spec.Producer != ProducerClient {
		return ev, reject(ReasonProducer, &ev, "not a client event")
	}
	if !platforms[ce.Platform] || !deviceTiers[ce.DeviceTier] || !inputTypeRe.MatchString(ce.InputType) ||
		len(ce.RequestID) > maxClientString || ce.SchemaVersion == 0 {
		return ev, reject(ReasonEnvelope, &ev, "client envelope fields")
	}
	fields, err := clientFields(spec, ce.Fields)
	if err != nil {
		return ev, reject(ReasonFields, &ev, "%v", err)
	}
	ev.Fields = fields
	return ev, nil
}

// clientFields decodes JSON values by their registered kind; null means the
// field is absent.
func clientFields(spec *EventSpec, raw map[string]json.RawMessage) ([]Field, error) {
	out := make([]Field, 0, len(raw))
	for k, v := range raw {
		fs, ok := spec.Fields[k]
		if !ok {
			return nil, fmt.Errorf("field %q not registered", k)
		}
		if string(v) == "null" {
			continue
		}
		f, err := decodeField(k, fs.Kind, v)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func decodeField(k string, kind FieldKind, v json.RawMessage) (Field, error) {
	var err error
	f := Field{Key: k, Kind: kind}
	switch kind {
	case KindString:
		err = json.Unmarshal(v, &f.Str)
		if err == nil && len(f.Str) > maxClientString {
			err = errors.New("too long")
		}
	case KindInt:
		err = json.Unmarshal(v, &f.Int)
	case KindBool:
		err = json.Unmarshal(v, &f.Bool)
	case KindFloat:
		err = json.Unmarshal(v, &f.Num)
	}
	if err != nil {
		return Field{}, fmt.Errorf("field %q: %w", k, err)
	}
	return f, nil
}
