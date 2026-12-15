package account

import (
	"context"
	"errors"
	"log/slog"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// LifecycleView is one character's lifecycle (account.proto
// CharacterLifecycle).
type LifecycleView struct {
	CharacterID int64
	State       string // LifecycleActive or LifecyclePendingDelete
	PurgeAt     time.Time
	DeletedAt   time.Time
	// NoSlot: a pending character cannot be restored until a slot is freed.
	NoSlot bool
}

// Delete blocks (account.proto DeleteBlockReason) this phase can raise.
const (
	BlockOnline = "ONLINE"
	BlockQuota  = "QUOTA"
)

// DeleteQuota is the deletion count in the quota window.
type DeleteQuota struct {
	Used, Limit, WindowDays int
	// NextAvailableAt is when the next deletion may start once the limit
	// is reached; zero below the limit.
	NextAvailableAt time.Time
}

// DeleteView is the delete dialog's content (UI-ROLE-003).
type DeleteView struct {
	CharacterID int64
	Name        string
	RecycleDays int
	Blocks      []string
	Quota       DeleteQuota
}

// DeleteInput is a delete request.
type DeleteInput struct {
	RequestID     string
	CharacterID   int64
	ConfirmName   string
	ReverifyToken string // never logged
}

// RestoreInput is a restore request.
type RestoreInput struct {
	RequestID   string
	CharacterID int64
}

// PurgeReport counts what one purge sweep did.
type PurgeReport struct {
	Purged        int
	NamesReleased int
}

func (s *Service) deletionReady() error {
	if s.d.Lifecycles == nil {
		return unavailable(errDeletionsUnset)
	}
	return nil
}

// ownCharacter reads one of the session's characters; another account's
// or a purged character is CHARACTER_NOT_FOUND.
func (s *Service) ownCharacter(ctx context.Context, p Principal, characterID int64) (Character, error) {
	c, err := s.d.Characters.CharacterByID(ctx, characterID)
	if errors.Is(err, ErrNotFound) || (err == nil && (c.AccountID != p.AccountID || c.Lifecycle == LifecyclePurged)) {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "character_id", "not a character of this account")
	}
	if err != nil {
		return Character{}, unavailable(err)
	}
	return c, nil
}

// lifecycleOf is a character's lifecycle; slots are the account's held
// slots (to tell whether a recycling character can come back).
func (s *Service) lifecycleOf(c Character, holders map[int]int) LifecycleView {
	lv := LifecycleView{CharacterID: c.ID, State: c.Lifecycle}
	if c.Lifecycle != LifecyclePendingDelete {
		return lv
	}
	if c.PurgeAt != nil {
		lv.PurgeAt = *c.PurgeAt
	}
	if c.DeleteRequestedAt != nil {
		lv.DeletedAt = *c.DeleteRequestedAt
	}
	lv.NoSlot = c.Slot >= s.cfg.Characters.SlotCount || holders[c.Slot] > 1
	return lv
}

// ListCharacterLifecycles lists the lifecycle of each character of the
// session's roster (ACTIVE and PENDING_DELETE, same order).
func (s *Service) ListCharacterLifecycles(ctx context.Context, p Principal) ([]LifecycleView, error) {
	if err := s.deletionReady(); err != nil {
		return nil, err
	}
	chars, err := s.d.Characters.CharactersByAccount(ctx, p.AccountID)
	if err != nil {
		return nil, unavailable(err)
	}
	holders := map[int]int{}
	for _, c := range chars {
		holders[c.Slot]++
	}
	out := make([]LifecycleView, 0, len(chars))
	for _, c := range chars {
		out = append(out, s.lifecycleOf(c, holders))
	}
	return out, nil
}

// quota reads the account's deletions in the quota window.
func (s *Service) quota(ctx context.Context, accountID int64, now time.Time) (DeleteQuota, error) {
	r := s.cfg.Deletion
	times, err := s.d.Lifecycles.DeletionTimesSince(ctx, accountID, now.Add(-r.QuotaWindow()))
	if err != nil {
		return DeleteQuota{}, unavailable(err)
	}
	q := DeleteQuota{Used: len(times), Limit: r.QuotaCount, WindowDays: r.QuotaWindowDays}
	if q.Used >= q.Limit {
		q.NextAvailableAt = times[q.Used-q.Limit].Add(r.QuotaWindow())
	}
	return q, nil
}

// GetDeleteView builds the delete dialog of one character: what blocks
// the deletion (online, quota) and the quota.
func (s *Service) GetDeleteView(ctx context.Context, p Principal, characterID int64) (DeleteView, error) {
	if err := s.deletionReady(); err != nil {
		return DeleteView{}, err
	}
	c, err := s.ownCharacter(ctx, p, characterID)
	if err != nil {
		return DeleteView{}, err
	}
	if c.Lifecycle == LifecyclePendingDelete {
		return DeleteView{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE, "character_id", "already recycling")
	}
	q, err := s.quota(ctx, p.AccountID, s.d.Clock.Now())
	if err != nil {
		return DeleteView{}, err
	}
	v := DeleteView{CharacterID: c.ID, Name: c.DisplayName, RecycleDays: s.cfg.Deletion.RecycleDays, Quota: q}
	_, online, err := s.d.Leases.CharacterLease(ctx, c.ID)
	if err != nil {
		return DeleteView{}, unavailable(err)
	}
	if online {
		v.Blocks = append(v.Blocks, BlockOnline)
	}
	if q.Used >= q.Limit {
		v.Blocks = append(v.Blocks, BlockQuota)
	}
	return v, nil
}

// replayDelete answers a delete request id already used: the same
// character gets its current lifecycle, another is REQUEST_ID_REUSED.
func (s *Service) replayDelete(ctx context.Context, p Principal, in DeleteInput) (LifecycleView, bool, error) {
	d, err := s.d.Lifecycles.DeletionByRequest(ctx, p.AccountID, in.RequestID)
	if errors.Is(err, ErrNotFound) {
		return LifecycleView{}, false, nil
	}
	if err != nil {
		return LifecycleView{}, true, unavailable(err)
	}
	if d.CharacterID != in.CharacterID {
		return LifecycleView{}, true, failf(pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED, "request_id", "used for another character")
	}
	return LifecycleView{CharacterID: d.CharacterID, State: LifecyclePendingDelete, PurgeAt: d.PurgeAt, DeletedAt: d.RequestedAt}, true, nil
}

// DeleteCharacter puts a character into the recycle period (15 §3.3).
// Checks run before the re-verification token is taken, so a wrong name,
// an online character or a full quota does not spend it.
func (s *Service) DeleteCharacter(ctx context.Context, p Principal, in DeleteInput) (LifecycleView, error) {
	if err := s.deletionReady(); err != nil {
		return LifecycleView{}, err
	}
	if !requestIDPattern.MatchString(in.RequestID) {
		return LifecycleView{}, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request_id", "missing or malformed")
	}
	if lv, done, err := s.replayDelete(ctx, p, in); done || err != nil {
		return lv, err
	}
	c, err := s.deletable(ctx, p, in)
	if err != nil {
		return LifecycleView{}, err
	}
	if err := s.takeReverify(ctx, p, c.ID, in.ReverifyToken); err != nil {
		return LifecycleView{}, err
	}
	now := s.d.Clock.Now()
	d := Deletion{ID: int64(s.d.IDs.Next()), AccountID: p.AccountID, CharacterID: c.ID, RequestID: in.RequestID,
		RequestedAt: now, PurgeAt: now.Add(s.cfg.Deletion.Recycle())}
	if err := s.d.Lifecycles.MarkDeleted(ctx, d, s.cfg.Deletion.QuotaCount, now.Add(-s.cfg.Deletion.QuotaWindow())); err != nil {
		return LifecycleView{}, s.markError(ctx, p, in, err)
	}
	s.d.Log.Info(ctx, "character deleted", slog.Int64("account_id", p.AccountID), slog.Int64("character_id", c.ID),
		log.RequestID(in.RequestID), slog.Time("purge_at", d.PurgeAt))
	return LifecycleView{CharacterID: c.ID, State: LifecyclePendingDelete, PurgeAt: d.PurgeAt, DeletedAt: now}, nil
}

// deletable runs the checks that need no token: ownership, state, name,
// online, quota.
func (s *Service) deletable(ctx context.Context, p Principal, in DeleteInput) (Character, error) {
	c, err := s.ownCharacter(ctx, p, in.CharacterID)
	if err != nil {
		return Character{}, err
	}
	if c.Lifecycle == LifecyclePendingDelete {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE, "character_id", "already recycling")
	}
	if in.ConfirmName != c.DisplayName {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_NAME_MISMATCH, "confirm_name", "does not match")
	}
	if _, online, err := s.d.Leases.CharacterLease(ctx, c.ID); err != nil {
		return Character{}, unavailable(err)
	} else if online {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE, "character_id", "online")
	}
	q, err := s.quota(ctx, p.AccountID, s.d.Clock.Now())
	if err != nil {
		return Character{}, err
	}
	if q.Used >= q.Limit {
		return Character{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_QUOTA, "", "%d deletions in %d days", q.Used, q.WindowDays)
	}
	return c, nil
}

// markError maps the transaction's refusals.
func (s *Service) markError(ctx context.Context, p Principal, in DeleteInput, err error) error {
	switch {
	case errors.Is(err, ErrDeleteQuota):
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_QUOTA, "", "quota reached")
	case errors.Is(err, ErrNotActive):
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE, "character_id", "not active")
	case errors.Is(err, ErrDuplicateRequest):
		if _, _, rerr := s.replayDelete(ctx, p, in); rerr != nil {
			return rerr
		}
		return failf(pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED, "request_id", "concurrent request")
	}
	return unavailable(err)
}

// RestoreCharacter brings a recycling character back to its slot, free,
// within the recycle period. It is not a creation: no creation event.
func (s *Service) RestoreCharacter(ctx context.Context, p Principal, in RestoreInput) (LifecycleView, CharacterView, error) {
	if err := s.deletionReady(); err != nil {
		return LifecycleView{}, CharacterView{}, err
	}
	if !requestIDPattern.MatchString(in.RequestID) {
		return LifecycleView{}, CharacterView{}, failf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request_id", "missing or malformed")
	}
	if done, err := s.replayRestore(ctx, p, in); done || err != nil {
		return s.restored(ctx, p, in.CharacterID, err)
	}
	c, err := s.ownCharacter(ctx, p, in.CharacterID)
	if err != nil {
		return LifecycleView{}, CharacterView{}, err
	}
	if c.Lifecycle != LifecyclePendingDelete {
		return LifecycleView{}, CharacterView{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_PENDING_DELETE, "character_id", "not recycling")
	}
	_, err = s.d.Lifecycles.Restore(ctx, c.ID, in.RequestID, s.d.Clock.Now(), s.cfg.Characters.SlotCount)
	if err != nil {
		return LifecycleView{}, CharacterView{}, s.restoreError(ctx, p, in, err)
	}
	s.d.Log.Info(ctx, "character restored", slog.Int64("account_id", p.AccountID), slog.Int64("character_id", c.ID),
		log.RequestID(in.RequestID))
	return s.restored(ctx, p, c.ID, nil)
}

// replayRestore: a restore request id already used for the same
// character answers its current state; another character is reused.
func (s *Service) replayRestore(ctx context.Context, p Principal, in RestoreInput) (bool, error) {
	d, err := s.d.Lifecycles.DeletionByRestoreRequest(ctx, p.AccountID, in.RequestID)
	switch {
	case errors.Is(err, ErrNotFound):
		return false, nil
	case err != nil:
		return true, unavailable(err)
	case d.CharacterID != in.CharacterID:
		return true, failf(pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED, "request_id", "used for another character")
	}
	return true, nil
}

func (s *Service) restoreError(ctx context.Context, p Principal, in RestoreInput, err error) error {
	switch {
	case errors.Is(err, ErrNotPending):
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_PENDING_DELETE, "character_id", "not recycling")
	case errors.Is(err, ErrRecycleOver):
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_RESTORE_EXPIRED, "character_id", "recycle period over")
	case errors.Is(err, ErrSlotTaken):
		return failf(pb.ErrorCode_ERROR_CODE_CHARACTER_RESTORE_NO_SLOT, "character_id", "free a slot first")
	case errors.Is(err, ErrDuplicateRequest):
		if _, rerr := s.replayRestore(ctx, p, in); rerr != nil {
			return rerr
		}
		return failf(pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED, "request_id", "concurrent request")
	}
	return unavailable(err)
}

// restored answers a restore with the character's lifecycle and card.
func (s *Service) restored(ctx context.Context, p Principal, characterID int64, err error) (LifecycleView, CharacterView, error) {
	if err != nil {
		return LifecycleView{}, CharacterView{}, err
	}
	r, err := s.ListCharacters(ctx, p)
	if err != nil {
		return LifecycleView{}, CharacterView{}, err
	}
	for _, v := range r.Characters {
		if v.ID == characterID {
			return LifecycleView{CharacterID: v.ID, State: v.Lifecycle}, v, nil
		}
	}
	return LifecycleView{}, CharacterView{}, failf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "character_id", "not listed")
}

// RunPurge is the purge job: every purge_sweep_ms it runs PurgeDue until a
// batch comes back short, until ctx ends. The ticker only paces the job;
// every due time is compared with the platform clock. Failures are logged
// and retried at the next sweep.
func (s *Service) RunPurge(ctx context.Context) {
	if s.d.Lifecycles == nil {
		return
	}
	t := time.NewTicker(time.Duration(s.cfg.Deletion.PurgeSweepMs) * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.sweep(ctx)
		}
	}
}

func (s *Service) sweep(ctx context.Context) {
	for ctx.Err() == nil {
		rep, err := s.PurgeDue(ctx)
		if err != nil {
			if ctx.Err() == nil {
				s.d.Log.Warn(ctx, "character purge failed", slog.Int("purged", rep.Purged), slog.String("error", err.Error()))
			}
			return
		}
		if rep.Purged < s.cfg.Deletion.PurgeBatch && rep.NamesReleased < s.cfg.Deletion.PurgeBatch {
			return
		}
	}
}

// PurgeDue purges the deletions whose recycle period ended and releases
// the name reservations that ran out (one batch of each).
func (s *Service) PurgeDue(ctx context.Context) (PurgeReport, error) {
	if err := s.deletionReady(); err != nil {
		return PurgeReport{}, err
	}
	r := s.cfg.Deletion
	now := s.d.Clock.Now()
	due, err := s.d.Lifecycles.DueDeletions(ctx, now, r.PurgeBatch)
	if err != nil {
		return PurgeReport{}, err
	}
	var rep PurgeReport
	for _, d := range due {
		ok, err := s.d.Lifecycles.Purge(ctx, d.ID, now, now.Add(r.NameRetention()))
		if err != nil {
			return rep, err
		}
		if ok {
			rep.Purged++
			s.d.Log.Info(ctx, "character purged", slog.Int64("account_id", d.AccountID), slog.Int64("character_id", d.CharacterID))
		}
	}
	if rep.NamesReleased, err = s.d.Lifecycles.ReleaseNames(ctx, now, r.PurgeBatch); err != nil {
		return rep, err
	}
	return rep, nil
}
