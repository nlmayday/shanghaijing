// RenameTestCharacters (总指挥 2026-12-08): rename the characters of test
// accounts whose names are not readable into "<prefix><pool chars>". Only
// renames; nothing is deleted and no state is added. A call without
// execute is a dry run returning the plan and its hash; execute must carry
// the hash of the current plan. Online characters are skipped. Each rename
// is one transaction on the store and one ops.action.executed.
package gmapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// TestRenameMethod is the GM debug method name.
const TestRenameMethod = "RenameTestCharacters"

// TestCharacter is one character of a test account.
type TestCharacter struct {
	AccountID   int64
	AccountName string
	CharacterID int64
	DisplayName string
	// IsTest is accounts.is_test as read with the row: the plan checks it
	// again so a store bug cannot select a formal account.
	IsTest bool
}

// TestRename is one rename the store performs in one transaction: release
// the old name row, claim the new one, update characters.display_name. The
// store refuses it (ErrRenameStale) unless the character still belongs to
// a test account and still carries OldName.
type TestRename struct {
	CharacterID int64
	OldName     string
	NewName     string
	NewNameKey  string // normalised key of character_names
}

// Store refusals of a rename.
var (
	ErrRenameStale     = errors.New("gmapi: character is no longer a test character with the planned name")
	ErrRenameNameTaken = errors.New("gmapi: the new name was taken meanwhile")
)

// TestRenameStore reads and renames test characters.
type TestRenameStore interface {
	// TestCharacters lists the characters of accounts with is_test = true,
	// ordered by character ID.
	TestCharacters(ctx context.Context) ([]TestCharacter, error)
	// NameTaken reports whether a normalised name is held or reserved.
	NameTaken(ctx context.Context, key string) (bool, error)
	RenameTestCharacter(ctx context.Context, r TestRename, at time.Time) error
}

// CharacterLeases reads the online lease of a character (Redis).
type CharacterLeases interface {
	CharacterLease(ctx context.Context, characterID int64) (holder string, held bool, err error)
}

// NameNormalizer validates a character name and returns its key
// (account/names); refusals carry a port error code.
type NameNormalizer interface {
	NormalizeName(name string) (string, error)
}

// TestRenameConfig enables RenameTestCharacters.
type TestRenameConfig struct {
	Rules  TestRenameRules
	Store  TestRenameStore
	Leases CharacterLeases
	Names  NameNormalizer
}

func (c *TestRenameConfig) check() error {
	if c.Store == nil || c.Leases == nil || c.Names == nil {
		return errors.New("gmapi: test rename needs Store, Leases and Names")
	}
	return c.Rules.Validate()
}

// Entry statuses.
const (
	RenamePlanned     = "PLANNED"
	RenameOnline      = "SKIPPED_ONLINE"
	RenameNoName      = "NO_FREE_NAME"
	RenameDone        = "RENAMED"
	RenameStale       = "FAILED_STALE"
	RenameNameTakenSt = "FAILED_NAME_TAKEN"
)

type renameRequest struct {
	Execute  bool   `json:"execute"`
	PlanHash string `json:"plan_hash"`
}

type renameEntry struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	CharacterID string `json:"character_id"`
	OldName     string `json:"old_name"`
	NewName     string `json:"new_name"`
	Online      bool   `json:"online"`
	Status      string `json:"status"`
}

type renameCounts struct {
	Listed  int `json:"listed"`
	Planned int `json:"planned"`
	Online  int `json:"skipped_online"`
	NoName  int `json:"no_free_name"`
	Renamed int `json:"renamed"`
	Failed  int `json:"failed"`
}

type renameResponse struct {
	Mode     string        `json:"mode"`
	PlanHash string        `json:"plan_hash"`
	Entries  []renameEntry `json:"entries"`
	Counts   renameCounts  `json:"counts"`
}

// Call modes.
const (
	renameModeDryRun  = "DRY_RUN"
	renameModeExecute = "EXECUTE"
)

func (s *DebugServer) renameTestCharacters(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	req, err := decodeRenameRequest(c.body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return err
	}
	mode := renameModeDryRun
	if req.Execute {
		mode = renameModeExecute
	}
	c.target = renameTarget(mode, req.PlanHash, renameCounts{})
	tr := s.cfg.TestRename
	plan, err := s.renamePlan(ctx, tr)
	if err != nil {
		writeError(w, statusOf(err), err)
		return err
	}
	hash := planHash(plan)
	c.beforeHash = hash
	c.target = renameTarget(mode, req.PlanHash, countPlan(plan))
	if req.Execute {
		if req.PlanHash != hash {
			err := port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "plan_hash does not match the current plan: run a dry run again")
			writeError(w, http.StatusConflict, err)
			return err
		}
		err := s.executeRenames(ctx, tr, c, hash, plan)
		c.target = renameTarget(mode, req.PlanHash, countPlan(plan))
		c.afterHash = planHash(plan)
		if err != nil {
			writeError(w, statusOf(err), err)
			return err
		}
	}
	writeJSON(w, renameResponse{Mode: mode, PlanHash: hash, Entries: planEntries(plan), Counts: countPlan(plan)})
	return nil
}

func decodeRenameRequest(body []byte) (renameRequest, error) {
	var req renameRequest
	if len(bytes.TrimSpace(body)) == 0 {
		return req, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, invalid("request: %v", err)
	}
	return req, nil
}

func renameTarget(mode, confirm string, n renameCounts) string {
	if confirm == "" {
		confirm = "-"
	}
	return fmt.Sprintf("test_characters mode=%s confirm=%s listed=%d planned=%d skipped_online=%d no_free_name=%d renamed=%d failed=%d",
		mode, confirm, n.Listed, n.Planned, n.Online, n.NoName, n.Renamed, n.Failed)
}

// planItem is one selected character and what happens to it.
type planItem struct {
	ch      TestCharacter
	newName string
	key     string
	online  bool
	status  string
}

// renamePlan selects the unreadable names of test characters and gives
// each its first free candidate. The same store and lease state always
// gives the same plan.
func (s *DebugServer) renamePlan(ctx context.Context, tr *TestRenameConfig) ([]planItem, error) {
	chars, err := tr.Store.TestCharacters(ctx)
	if err != nil {
		return nil, fmt.Errorf("gmapi: list test characters: %w", err)
	}
	sort.Slice(chars, func(i, j int) bool { return chars[i].CharacterID < chars[j].CharacterID })
	used := map[string]bool{}
	var plan []planItem
	for _, ch := range chars {
		if !ch.IsTest || tr.Rules.Readable(ch.DisplayName) {
			continue // never a formal account's character, never a readable name
		}
		online, err := characterOnline(ctx, tr.Leases, ch.CharacterID)
		if err != nil {
			return nil, err
		}
		it := planItem{ch: ch, online: online}
		if it.newName, it.key, err = s.pickName(ctx, tr, ch.CharacterID, used); err != nil {
			return nil, err
		}
		switch {
		case it.key == "":
			it.status = RenameNoName
		case online:
			it.status = RenameOnline
		default:
			it.status = RenamePlanned
		}
		plan = append(plan, it)
	}
	return plan, nil
}

func characterOnline(ctx context.Context, leases CharacterLeases, id int64) (bool, error) {
	_, held, err := leases.CharacterLease(ctx, id)
	if err != nil {
		return false, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "lease of character %d: %v", id, err)
	}
	return held, nil
}

// pickName returns the first candidate account/names accepts that is not
// held in the database nor given to an earlier character of the plan; ""
// when MaxAttempts run out. A candidate refused for anything but the
// sensitive word list is a configuration error and fails the call with
// its code (a digit: CHARACTER_NAME_LATIN_DIGIT).
func (s *DebugServer) pickName(ctx context.Context, tr *TestRenameConfig, id int64, used map[string]bool) (string, string, error) {
	for attempt := 0; attempt < tr.Rules.MaxAttempts; attempt++ {
		cand := tr.Rules.Candidate(id, attempt)
		key, err := tr.Names.NormalizeName(cand)
		if err != nil {
			if port.CodeOf(err) == pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_SENSITIVE {
				continue
			}
			return "", "", err
		}
		if used[key] {
			continue
		}
		taken, err := tr.Store.NameTaken(ctx, key)
		if err != nil {
			return "", "", fmt.Errorf("gmapi: name taken: %w", err)
		}
		if !taken {
			used[key] = true
			return cand, key, nil
		}
	}
	return "", "", nil
}

// executeRenames renames every planned character, each in its own store
// transaction, re-reading its lease first. A store failure other than a
// refusal stops the call.
func (s *DebugServer) executeRenames(ctx context.Context, tr *TestRenameConfig, c *callCtx, hash string, plan []planItem) error {
	for i := range plan {
		it := &plan[i]
		if it.status != RenamePlanned {
			continue
		}
		online, err := characterOnline(ctx, tr.Leases, it.ch.CharacterID)
		if err != nil {
			return err
		}
		if online {
			it.online, it.status = true, RenameOnline
			continue
		}
		err = tr.Store.RenameTestCharacter(ctx, TestRename{CharacterID: it.ch.CharacterID, OldName: it.ch.DisplayName,
			NewName: it.newName, NewNameKey: it.key}, s.cfg.Clock.Now())
		switch {
		case errors.Is(err, ErrRenameStale):
			it.status = RenameStale
		case errors.Is(err, ErrRenameNameTaken):
			it.status = RenameNameTakenSt
		case err != nil:
			return fmt.Errorf("gmapi: rename character %d: %w", it.ch.CharacterID, err)
		default:
			it.status = RenameDone
			s.auditRename(ctx, c, hash, *it)
		}
	}
	return nil
}

// auditRename writes one ops.action.executed per renamed character.
func (s *DebugServer) auditRename(ctx context.Context, c *callCtx, hash string, it planItem) {
	target := fmt.Sprintf("character:%d account:%d old:%s new:%s", it.ch.CharacterID, it.ch.AccountID, it.ch.DisplayName, it.newName)
	s.emitOps(opsRecord{reqID: c.reqID, operator: c.by.Operator, operation: TestRenameMethod, target: target,
		result: "SUCCESS", before: hash})
	s.cfg.Log.Info(ctx, "gmapi: test character renamed", log.RequestID(c.reqID), log.RoleID(it.ch.CharacterID))
}

// planHash is the SHA-256 (hex) of the plan, one line per entry:
// account, account name, character, old name, new name, online, status.
func planHash(plan []planItem) string {
	h := sha256.New()
	for _, it := range plan {
		_, _ = fmt.Fprintf(h, "%d\t%s\t%d\t%s\t%s\t%t\t%s\n", it.ch.AccountID, it.ch.AccountName, it.ch.CharacterID,
			it.ch.DisplayName, it.newName, it.online, it.status)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func countPlan(plan []planItem) renameCounts {
	n := renameCounts{Listed: len(plan)}
	for _, it := range plan {
		switch it.status {
		case RenamePlanned:
			n.Planned++
		case RenameOnline:
			n.Online++
		case RenameNoName:
			n.NoName++
		case RenameDone:
			n.Renamed++
		case RenameStale, RenameNameTakenSt:
			n.Failed++
		}
	}
	return n
}

func planEntries(plan []planItem) []renameEntry {
	out := make([]renameEntry, 0, len(plan))
	for _, it := range plan {
		out = append(out, renameEntry{AccountID: strconv.FormatInt(it.ch.AccountID, 10), AccountName: it.ch.AccountName,
			CharacterID: strconv.FormatInt(it.ch.CharacterID, 10), OldName: it.ch.DisplayName, NewName: it.newName,
			Online: it.online, Status: it.status})
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "encode: %v", err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
