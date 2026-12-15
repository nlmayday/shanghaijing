// Character deletion and restore (P2-B16; 02_requirements/15 §3.3;
// DEC-2026-159⑥⑦, ISS-209, ISS-210; UI-ROLE-003).
//
// Deleting asks for the character's name and a fresh re-verification
// (ReverifyIdentity: the account password for a one-time token bound to
// the session, the purpose and the character). The character then enters
// the recycle period: it cannot log in, its assets stay exactly where they
// are, and it keeps its slot (DEC-2026-159⑦: no new character in that
// slot meanwhile). Within the period it is restored, free, to the same
// slot; once the slot is not available (the slot count shrank, or a
// character holds it) the restore is refused with NO_SLOT and the player
// frees a slot first. An account starts at most delete_quota_count
// deletions per delete_quota_window_d. When the period ends the purge job
// marks the character PURGED and keeps its name reserved for
// name_retention_d; instances, ledgers, history and penalties keep their
// rows by ID. None of the three paths writes any account-level one-time
// content (tutorial flags, first grants) or moves a bound asset to another
// character (BASE-B02), and a restore is not a creation: it emits no
// character.creation.completed (06_data/03 §3).
//
// 后续阶段补的删除前置条件（本阶段没有这些系统，不检查）：宗主须先转让、继任或解散（宗门，P6），自己发布的
// 个人悬赏须先取消或到期（P4），已进入灵脉战名单的须先退出（P6）；市场托管与已确认分红照常结算但须展示（P5）；
// 改名（15§3.4）与账号注销（15§2.3）在 P8。
package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// Lifecycle states of characters.lifecycle (persist README §5.4).
const (
	LifecyclePendingDelete = "PENDING_DELETE"
	LifecyclePurged        = "PURGED"
)

// Deletion outcomes of character_deletions.outcome (00039).
const (
	DeletionPending  = "PENDING"
	DeletionRestored = "RESTORED"
	DeletionPurged   = "PURGED"
)

// Repository errors of the deletion paths.
var (
	ErrDeleteQuota    = errors.New("account: deletion quota reached")
	ErrNotActive      = errors.New("account: character is not active")
	ErrNotPending     = errors.New("account: character is not pending deletion")
	ErrRecycleOver    = errors.New("account: recycle period over")
	ErrRequestReused  = errors.New("account: request id used by another character")
	errDeletionsUnset = errors.New("account: character deletion not assembled")
)

// DeletionTable is the configuration table of the deletion rules.
const DeletionTable = "account/deletion"

// DeletionRules are account/deletion (15 §3.3) plus the purge job's
// runtime parameters.
type DeletionRules struct {
	RecycleDays       int // recycle_d
	QuotaCount        int // delete_quota_count
	QuotaWindowDays   int // delete_quota_window_d
	NameRetentionDays int // name_retention_d
	// PurgeSweepMs and PurgeBatch pace the purge job (placeholders; the
	// design gives no value).
	PurgeSweepMs int64
	PurgeBatch   int
}

// day is one calendar day of the deletion rules (24 hours; the business
// day boundary does not apply to these periods).
const day = 24 * time.Hour

// Recycle is the recycle period.
func (r DeletionRules) Recycle() time.Duration { return time.Duration(r.RecycleDays) * day }

// QuotaWindow is the window the deletion quota counts in.
func (r DeletionRules) QuotaWindow() time.Duration { return time.Duration(r.QuotaWindowDays) * day }

// NameRetention is how long a purged character's name stays reserved.
func (r DeletionRules) NameRetention() time.Duration { return time.Duration(r.NameRetentionDays) * day }

// Validate rejects unusable rules.
func (r DeletionRules) Validate() error {
	if r.RecycleDays < 1 || r.QuotaCount < 1 || r.QuotaWindowDays < 1 || r.NameRetentionDays < 0 ||
		r.PurgeSweepMs <= 0 || r.PurgeBatch < 1 {
		return fmt.Errorf("account: bad deletion rules %+v", r)
	}
	return nil
}

// BindDeletionRules reads account/deletion.
func BindDeletionRules(src bind.Source) (DeletionRules, error) {
	row, err := oneActiveRow(src, DeletionTable)
	if err != nil {
		return DeletionRules{}, err
	}
	var r DeletionRules
	var errs []error
	read := func(k string, dst *int) {
		v, e := intField(row, k)
		if e != nil {
			errs = append(errs, e)
		}
		*dst = v
	}
	read("recycle_d", &r.RecycleDays)
	read("delete_quota_count", &r.QuotaCount)
	read("delete_quota_window_d", &r.QuotaWindowDays)
	read("name_retention_d", &r.NameRetentionDays)
	var sweep int
	read("purge_sweep_ms", &sweep)
	r.PurgeSweepMs = int64(sweep)
	read("purge_batch_count", &r.PurgeBatch)
	if len(errs) > 0 {
		return DeletionRules{}, errors.Join(errs...)
	}
	return r, r.Validate()
}

// Deletion is one row of character_deletions.
type Deletion struct {
	ID               int64
	AccountID        int64
	CharacterID      int64
	RequestID        string
	RequestedAt      time.Time
	PurgeAt          time.Time
	Outcome          string
	RestoreRequestID string
	ResolvedAt       *time.Time
}

// Lifecycles is the deletion repository (character_deletions and the
// lifecycle columns of characters and character_names).
type Lifecycles interface {
	// DeletionByRequest reads the deletion a delete request made.
	DeletionByRequest(ctx context.Context, accountID int64, requestID string) (Deletion, error)
	// DeletionByRestoreRequest reads the deletion a restore request ended.
	DeletionByRestoreRequest(ctx context.Context, accountID int64, requestID string) (Deletion, error)
	// DeletionTimesSince lists the account's deletion request times after
	// since, oldest first (the quota window (now − window, now]).
	DeletionTimesSince(ctx context.Context, accountID int64, since time.Time) ([]time.Time, error)
	// MarkDeleted puts the character into the recycle period in one
	// transaction under the account row lock: the quota is counted again
	// (ErrDeleteQuota), the character must be ACTIVE (ErrNotActive), and
	// the request id is unique per account (ErrDuplicateRequest).
	MarkDeleted(ctx context.Context, d Deletion, quota int, since time.Time) error
	// Restore ends the character's pending deletion in one transaction:
	// ErrNotPending, ErrRecycleOver (now at or after purge_at), ErrSlotTaken
	// (the slot is at or above slotCount or held by another character),
	// ErrDuplicateRequest (the restore request id is used).
	Restore(ctx context.Context, characterID int64, restoreRequestID string, now time.Time, slotCount int) (Deletion, error)
	// DueDeletions lists up to limit pending deletions whose purge time
	// has come.
	DueDeletions(ctx context.Context, now time.Time, limit int) ([]Deletion, error)
	// Purge ends a due deletion: the character becomes PURGED and its held
	// names are reserved until nameRelease; false when the deletion was no
	// longer pending (restored meanwhile, or purged by another worker).
	Purge(ctx context.Context, deletionID int64, now, nameRelease time.Time) (bool, error)
	// ReleaseNames deletes up to limit name reservations that ended.
	ReleaseNames(ctx context.Context, now time.Time, limit int) (int, error)
}
