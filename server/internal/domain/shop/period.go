package shop

import (
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/shopdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// Reset periods of npc/offers.reset (24 §9: 常驻补给与补差材料每日 05:00 重置).
const (
	resetDay  = "BUSINESS_DAY"
	resetWeek = "BUSINESS_WEEK"
)

// permanentStart is the period start of counters that never reset.
var permanentStart = time.Unix(0, 0).UTC()

// period is the counting period of an offer at now: its start and the
// next reset (nil when the offer never resets). A business day runs from
// 05:00 to 05:00; a business week from Monday 05:00. Counters are keyed by
// the start, so crossing a reset point, even during maintenance, resets
// exactly once.
func period(cal clock.Calendar, reset string, now time.Time) (time.Time, *time.Time) {
	switch reset {
	case resetDay:
		next := cal.NextStart(now)
		return cal.Start(cal.Day(now)), &next
	case resetWeek:
		d := cal.Day(now)
		noon := time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC)
		monday := noon.AddDate(0, 0, -((int(noon.Weekday()) + 6) % 7))
		next := monday.AddDate(0, 0, 7)
		end := cal.Start(clock.BusinessDay{Year: next.Year(), Month: next.Month(), Day: next.Day()})
		return cal.Start(clock.BusinessDay{Year: monday.Year(), Month: monday.Month(), Day: monday.Day()}), &end
	}
	return permanentStart, nil
}

// limitKey is the offer's purchase limit counter of the actor (character
// or account scope).
func limitKey(o bind.ShopOffer, character, account int64, start time.Time) shopdb.Key {
	if o.LimitScope == shopdb.ScopeAccount {
		return shopdb.Key{Scope: shopdb.ScopeAccount, Owner: account, Offer: o.ID, PeriodStart: start}
	}
	return shopdb.Key{Scope: shopdb.ScopeCharacter, Owner: character, Offer: o.ID, PeriodStart: start}
}

// stockKey is the offer's server-wide stock counter.
func stockKey(o bind.ShopOffer, start time.Time) shopdb.Key {
	return shopdb.Key{Scope: shopdb.ScopeStock, Offer: o.ID, PeriodStart: start}
}

// limitPeriod is the proto period of an offer's limit.
func limitPeriod(o bind.ShopOffer) pb.LimitPeriod {
	switch {
	case !o.HasLimit:
		return pb.LimitPeriod_LIMIT_PERIOD_UNSPECIFIED
	case o.Reset == resetDay:
		return pb.LimitPeriod_LIMIT_PERIOD_DAILY
	case o.Reset == resetWeek:
		return pb.LimitPeriod_LIMIT_PERIOD_WEEKLY
	}
	return pb.LimitPeriod_LIMIT_PERIOD_PERMANENT
}

// tierOpen reports whether a potion tier is on sale (24 §3.1, §4): up to
// the offer's max_realm_tier, and in a shop whose tier_source is
// ACTIVATED_LANDMARKS (the city pharmacy, ISS-300③) up to the highest
// region tier of the character's activated waystones, tier 1 always.
func tierOpen(sh bind.Shop, o bind.ShopOffer, activated int) bool {
	if !o.ItemTier {
		return true
	}
	if o.RealmTier > o.MaxRealmTier {
		return false
	}
	return !sh.ByLandmarks() || o.RealmTier <= max(1, activated)
}
