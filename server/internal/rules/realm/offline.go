package realm

import (
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// OfflineInput is one offline session of one character.
type OfflineInput struct {
	Calendar      clock.Calendar
	Start, End    time.Time
	StdPerHour    int64                            // standard speed of the character's realm
	PassExpiresAt time.Time                        // monthly pass expiry; zero = none
	Used          map[clock.BusinessDay]num.Millis // standard time already credited to the account per day; not modified
}

// OfflineDay is the part of a session inside one business day.
type OfflineDay struct {
	Day         clock.BusinessDay
	Offline     num.Millis // offline time inside the day
	CreditedStd num.Millis // standard time credited after the account cap
	Cultivation int64
}

// OfflineResult is the accrual of a session, booked to CULT-OFFLINE.
type OfflineResult struct {
	FormulaVersion string
	Account        AccountID
	Days           []OfflineDay
	Cultivation    int64
}

// OfflineAccrual credits offline meditation: offline time × rate is standard
// time, capped per account per business day (raised while the pass is
// active); a session across the day start is split and each day keeps its
// own cap (02_requirements/06 §7; DEC-2026-014, DEC-2026-016). Catchup and
// the pass multiplier never apply.
func OfflineAccrual(p Params, in OfflineInput) (OfflineResult, error) {
	if !in.End.After(in.Start) || in.StdPerHour <= 0 {
		return OfflineResult{}, fmt.Errorf("%w: offline %v–%v speed %d", ErrBadInput, in.Start, in.End, in.StdPerHour)
	}
	res := OfflineResult{FormulaVersion: p.FormulaVersion, Account: p.Cultivation.Accounts.Offline}
	for cur := in.Start; cur.Before(in.End); {
		next := in.Calendar.NextStart(cur)
		if next.After(in.End) {
			next = in.End
		}
		d, err := p.offlineDay(in, cur, next)
		if err != nil {
			return OfflineResult{}, err
		}
		res.Days = append(res.Days, d)
		res.Cultivation += d.Cultivation
		cur = next
	}
	return res, nil
}

// offlineDay credits [from, to), which lies inside one business day.
func (p Params) offlineDay(in OfflineInput, from, to time.Time) (OfflineDay, error) {
	o := p.Cultivation.Offline
	day := in.Calendar.Day(from)
	used := in.Used[day]
	d := OfflineDay{Day: day, Offline: num.Millis(to.Sub(from).Milliseconds())}
	split := to
	if in.PassExpiresAt.After(from) && in.PassExpiresAt.Before(to) {
		split = in.PassExpiresAt
	}
	parts := []struct {
		from, to time.Time
		cap      num.Millis
	}{{from, split, o.DailyCapStd}, {split, to, o.DailyCapStd}}
	if in.PassExpiresAt.After(from) {
		parts[0].cap = o.PassDailyCapStd
	}
	for _, part := range parts {
		earned, err := o.Rate.Apply(part.to.Sub(part.from).Milliseconds(), num.Floor)
		if err != nil {
			return OfflineDay{}, err
		}
		credit := min(num.Millis(earned), max(part.cap-used, 0))
		used += credit
		d.CreditedStd += credit
	}
	cult, err := num.MulDiv(int64(d.CreditedStd), in.StdPerHour, msPerHour, num.Floor)
	if err != nil {
		return OfflineDay{}, err
	}
	d.Cultivation = cult
	return d, nil
}
