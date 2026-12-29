package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// EventCharacterCreated is emitted when the creation transaction commits
// (06_data/03 §3).
const EventCharacterCreated = "character.creation.completed"

// nameResultPass is name_result for a name that passed every check.
const nameResultPass = "PASS"

// presetPattern bounds the appearance preset id (a configuration row id;
// there is no appearance table yet, ISS-147).
var presetPattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// requestIDPattern bounds client request ids (the public envelope's
// request_id).
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// InitialRealmNode is the realm node shown on every P1 character card: the
// configuration's first node (DEC-2026-108; no progress table until P2).
func (s *Service) InitialRealmNode() int { return s.cfg.Characters.InitialNode }

// CreateCharacterInput is a creation request.
type CreateCharacterInput struct {
	RequestID string
	Name      string
	ClassID   string
	PresetID  string
}

// CreateCharacter validates and creates a character in one transaction
// with its name claim (P1-B05). The same request id returns the first
// result without creating a second character.
func (s *Service) CreateCharacter(ctx context.Context, p Principal, in CreateCharacterInput) (Character, error) {
	c, err := s.createCharacter(ctx, p, in, false)
	if err != nil {
		return Character{}, err
	}
	return s.cfg.Characters.cardMap(c), nil
}

// createCharacter creates the character; anyClass skips the open-class
// check only (the local range build's CreateRangeCharacter): an unknown
// class is still refused.
func (s *Service) createCharacter(ctx context.Context, p Principal, in CreateCharacterInput, anyClass bool) (Character, error) {
	if !requestIDPattern.MatchString(in.RequestID) {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request_id", "missing or malformed")
	}
	if c, err := s.d.Characters.CharacterByRequest(ctx, p.AccountID, in.RequestID); err == nil {
		return repeatResult(c, in)
	} else if !errors.Is(err, ErrNotFound) {
		return Character{}, unavailable(err)
	}
	if err := s.checkRealName(ctx, p.AccountID); err != nil {
		return Character{}, err
	}
	key, err := s.cfg.Characters.Names.NormalizeName(in.Name)
	if err != nil {
		return Character{}, err
	}
	if err := s.checkClass(in.ClassID, anyClass); err != nil {
		return Character{}, err
	}
	if !presetPattern.MatchString(in.PresetID) {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "appearance.preset_id", "missing or malformed")
	}
	if taken, err := s.d.Characters.NameTaken(ctx, key); err != nil {
		return Character{}, unavailable(err)
	} else if taken {
		return Character{}, nameErr(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN, "taken")
	}
	slot, err := s.freeSlot(ctx, p.AccountID)
	if err != nil {
		return Character{}, err
	}
	return s.insertCharacter(ctx, p, in, key, slot)
}

// initialAssetRows assigns IDs to the configured initial containers and
// wallets (P2-B05); the store inserts them in the creation transaction.
func (s *Service) initialAssetRows() InitialAssetRows {
	spec := s.cfg.InitialAssets
	rows := InitialAssetRows{Spec: spec}
	for range spec.Containers {
		rows.ContainerIDs = append(rows.ContainerIDs, int64(s.d.IDs.Next()))
	}
	for range spec.Currencies {
		rows.WalletIDs = append(rows.WalletIDs, int64(s.d.IDs.Next()))
	}
	return rows
}

// repeatResult answers a request id that already created c: the identical
// request gets the first result; any changed field is REQUEST_ID_REUSED
// rather than silently returning a character the caller did not ask for
// (DEC-2026-144②).
func repeatResult(c Character, in CreateCharacterInput) (Character, error) {
	if c.DisplayName != in.Name || c.ClassID != in.ClassID || c.Appearance["preset_id"] != in.PresetID {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED, "request_id", "request id already used with different content")
	}
	return c, nil
}

func (s *Service) checkRealName(ctx context.Context, accountID int64) error {
	r, err := s.cfg.RealName.Check(ctx, accountID)
	if err != nil {
		return fmt.Errorf("account: real-name check: %w", err)
	}
	if r != RealNameVerified && r != RealNameSkippedDev {
		return failf(pb.ErrorCode_ERROR_CODE_AUTH_REAL_NAME_REQUIRED, "", "real-name verification required")
	}
	return nil
}

func (s *Service) checkClass(classID string, anyClass bool) error {
	open, ok := s.cfg.Characters.Classes[classID]
	switch {
	case !ok:
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_INVALID, "class_id", "unknown class")
	case !open && !anyClass:
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_NOT_OPEN, "class_id", "class not open this phase")
	}
	return nil
}

// freeSlot returns the lowest free slot below the account's slot count.
func (s *Service) freeSlot(ctx context.Context, accountID int64) (int, error) {
	chars, err := s.d.Characters.CharactersByAccount(ctx, accountID)
	if err != nil {
		return 0, unavailable(err)
	}
	used := make(map[int]bool, len(chars))
	for _, c := range chars {
		used[c.Slot] = true
	}
	for slot := range s.cfg.Characters.SlotCount {
		if !used[slot] {
			return slot, nil
		}
	}
	return 0, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_SLOTS_FULL, "", "all %d slots used", s.cfg.Characters.SlotCount)
}

func (s *Service) insertCharacter(ctx context.Context, p Principal, in CreateCharacterInput, key string, slot int) (Character, error) {
	now := s.d.Clock.Now()
	c := Character{ID: int64(s.d.IDs.Next()), AccountID: p.AccountID, Slot: slot, ClassID: in.ClassID,
		DisplayName: in.Name, Appearance: map[string]string{"preset_id": in.PresetID}, Lifecycle: LifecycleActive,
		CreateRequestID: in.RequestID, CreatedAt: now, UpdatedAt: now, Assets: s.initialAssetRows()}
	err := s.d.Characters.CreateCharacter(ctx, c, key)
	switch {
	case errors.Is(err, ErrDuplicateRequest):
		// A concurrent retry of the same request won: return its result.
		first, ferr := s.d.Characters.CharacterByRequest(ctx, p.AccountID, in.RequestID)
		if ferr != nil {
			return Character{}, unavailable(ferr)
		}
		return repeatResult(first, in)
	case errors.Is(err, ErrNameTaken):
		return Character{}, nameErr(pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN, "taken")
	case errors.Is(err, ErrSlotTaken):
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_SLOTS_FULL, "", "slot taken concurrently")
	case err != nil:
		return Character{}, unavailable(err)
	}
	s.d.Log.Info(ctx, "character created", slog.Int64("account_id", p.AccountID), log.RoleID(c.ID), log.RequestID(in.RequestID))
	s.d.Events.Emit(ctx, Event{Name: EventCharacterCreated, DedupKey: strconv.FormatInt(p.AccountID, 10) + ":" + in.RequestID,
		TestMarked: s.testMark(ctx, p.AccountID), Fields: map[string]any{"class_id": c.ClassID, "name_result": nameResultPass, "initial_bundle_id": nil,
			"character_id": strconv.FormatInt(c.ID, 10)}})
	return c, nil
}
