//go:build shjrange

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// Routes of the range on the player listener (loopback only).
const (
	// rangeEnterPath is the no-login entry: a connection ticket for the
	// auto-created test character, for the WebSocket at gateway_path.
	rangeEnterPath = "/range/v1/enter"
	// rangeReloadPath reloads the configuration (TR-23).
	rangeReloadPath = "/range/v1/reload-config"
)

// Defaults of the auto-created test account and character
// (SHJ_RANGE_CLASS picks another class).
const (
	rangeAccountName  = "range01"
	rangeCharName     = "试剑"
	defaultRangeClass = "qmj"
	rangePreset       = "default"
	rangeDevice       = "range"
	rangeIP           = "127.0.0.1"
	envRangeClass     = "SHJ_RANGE_CLASS"
)

// rangeLogin is the auto-created test account; the password is generated
// per process and only kept in memory.
type rangeLogin struct {
	name, password string
	character      int64
}

// provision registers the test account and creates its character.
func provision(ctx context.Context, acc *account.Service, getenv func(string) string) (rangeLogin, error) {
	pw, err := keyOr("")
	if err != nil {
		return rangeLogin{}, err
	}
	l := rangeLogin{name: rangeAccountName, password: pw}
	if _, err := acc.Register(ctx, account.RegisterInput{RequestID: "range-register", AccountName: l.name,
		Password: pw, DeviceID: rangeDevice, ClientBuild: rangeNodeID, RemoteIP: rangeIP,
		AgreementVersion: uint32(acc.Agreement().Version)}); err != nil {
		return l, fmt.Errorf("register: %w", err)
	}
	p, err := l.principal(ctx, acc)
	if err != nil {
		return l, err
	}
	// Range-only creation: any configured class, open this phase or not.
	ch, err := acc.CreateRangeCharacter(ctx, p, account.CreateCharacterInput{RequestID: "range-character",
		Name: rangeCharName, ClassID: orDefault(getenv(envRangeClass), defaultRangeClass), PresetID: rangePreset})
	if err != nil {
		return l, fmt.Errorf("create character: %w", err)
	}
	l.character = ch.ID
	return l, nil
}

// principal logs the test account in, taking over its previous session.
func (l rangeLogin) principal(ctx context.Context, acc *account.Service) (account.Principal, error) {
	res, err := acc.Login(ctx, account.LoginInput{AccountName: l.name, Password: l.password, DeviceID: rangeDevice,
		ClientBuild: rangeNodeID, RemoteIP: rangeIP})
	if err != nil {
		return account.Principal{}, fmt.Errorf("login: %w", err)
	}
	token := res.Session.Token
	if res.Outcome == account.LoginTakeoverRequired {
		s, err := acc.ConfirmTakeover(ctx, res.Takeover.Token, true)
		if err != nil {
			return account.Principal{}, fmt.Errorf("takeover: %w", err)
		}
		token = s.Token
	}
	return acc.Authenticate(ctx, token)
}

func (r *rangeProc) playerHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(rangeEnterPath, r.cors(r.serveEnter))
	mux.HandleFunc(rangeReloadPath, r.cors(r.serveReload))
	mux.HandleFunc(rangeSaveCasePath, r.cors(r.serveSaveCase))
	mux.HandleFunc(rangeSessionPath, r.cors(r.serveSession))
	mux.HandleFunc(rangeOpenSlotsPath, r.cors(r.serveOpenAllSlots))
	mux.HandleFunc(rangeGMPath, r.serveGM)
	mux.HandleFunc("/", r.allowOrigin(func(w http.ResponseWriter, q *http.Request) { r.core.Load().player.ServeHTTP(w, q) }))
	return mux
}

// cors lets the web and ops dev servers (allowed origins) call the range
// routes; only POST.
func (r *rangeProc) cors(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		if o := q.Header.Get("Origin"); o != "" && slices.Contains(r.s.origins, o) {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Methods", http.MethodPost)
			w.Header().Set("Vary", "Origin")
		}
		switch q.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPost:
			h(w, q)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		}
	}
}

// devCORSHeaders are the request headers the web client sends to the
// player HTTP routes (account service JSON with a bearer token).
const devCORSHeaders = "Authorization, Content-Type"

// allowOrigin gives the player HTTP routes (/healthz, the account service)
// CORS for an allowed origin (the local web and ops dev servers, which run
// on other ports): it answers the preflight itself and adds the allow-origin
// header to the real request. Other origins get no CORS headers and their
// preflight goes to the player handler as before. Range build only; the
// formal player handler is same-origin and sets no CORS.
func (r *rangeProc) allowOrigin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		o := q.Header.Get("Origin")
		if o == "" || !slices.Contains(r.s.origins, o) {
			h(w, q)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", o)
		w.Header().Set("Vary", "Origin")
		if q.Method == http.MethodOptions && q.Header.Get("Access-Control-Request-Method") != "" {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.Header().Set("Access-Control-Allow-Headers", devCORSHeaders)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h(w, q)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// rangeEntry is the reply of the no-login entry.
type rangeEntry struct {
	Ticket      string `json:"ticket"`
	GatewayPath string `json:"gateway_path"`
	CharacterID string `json:"character_id"`
}

func (r *rangeProc) serveEnter(w http.ResponseWriter, q *http.Request) {
	r.reload.Lock()
	acc := r.core.Load().a.account
	r.reload.Unlock()
	p, err := r.login.principal(q.Context(), acc)
	if err == nil {
		var t account.IssuedTicket
		if t, err = acc.SelectCharacter(q.Context(), p, r.login.character); err == nil {
			writeJSON(w, http.StatusOK, rangeEntry{Ticket: t.Ticket, GatewayPath: gatewayPath,
				CharacterID: strconv.FormatInt(r.login.character, 10)})
			return
		}
	}
	r.log.Warn(q.Context(), "range.enter.refused", slog.String("error", err.Error()))
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
}

// reloadReply is the reply of a reload: the configuration in force and,
// on a refusal, the validation errors.
type reloadReply struct {
	OK         bool     `json:"ok"`
	ConfigHash string   `json:"config_hash"`
	Errors     []string `json:"errors,omitempty"`
}

// serveReload validates the whole configuration and assembles a new core
// on it; only then the old core is retired (its characters are
// disconnected and enter again) and the new one swapped in. A refused
// configuration changes nothing (TR-23).
func (r *rangeProc) serveReload(w http.ResponseWriter, q *http.Request) {
	r.reload.Lock()
	defer r.reload.Unlock()
	ctx := q.Context()
	p, err := prepare(ctx, r.s, r.log)
	var next *rangeCore
	if err == nil {
		next, err = r.build(p)
	}
	if err != nil {
		r.log.Warn(ctx, "range.reload.refused", slog.String("error", err.Error()))
		writeJSON(w, http.StatusUnprocessableEntity, reloadReply{ConfigHash: *r.hash.Load(), Errors: errorLines(err)})
		return
	}
	old := r.core.Load()
	if err := old.stop(context.WithoutCancel(ctx)); err != nil {
		r.log.Warn(ctx, "range.reload.drain", slog.String("error", err.Error()))
	}
	next.start(ctx)
	r.hash.Store(&p.configHash)
	r.core.Store(next)
	r.log.Info(ctx, "range.reload.swapped", slog.String("config_hash", p.configHash))
	writeJSON(w, http.StatusOK, reloadReply{OK: true, ConfigHash: p.configHash})
}

// errorLines splits a validation error into its lines.
func errorLines(err error) []string {
	var out []string
	for _, l := range strings.Split(err.Error(), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
