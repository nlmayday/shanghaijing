package clock

import (
	"errors"
	"fmt"
	"time"

	// Embed the IANA zone database so the business zone loads even in
	// minimal containers without /usr/share/zoneinfo.
	_ "time/tzdata"
)

// StandardDayStart is the local time of day at which a business day begins
// (05:00, AGENTS.md section 4).
const StandardDayStart = 5 * time.Hour

// DefaultZone is the business time zone named in 06_data/02 (file header).
// Deployments pass the zone explicitly; this constant is the documented default.
const DefaultZone = "Asia/Shanghai"

// BusinessDay is a calendar date in business time. The day labelled D runs
// from D 05:00 (inclusive) to D+1 05:00 (exclusive), local business time.
type BusinessDay struct {
	Year  int
	Month time.Month
	Day   int
}

// String formats the day as YYYY-MM-DD.
func (d BusinessDay) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// Calendar maps instants to business days for one zone and day start.
// The zero value is not usable; build one with NewCalendar or LoadCalendar.
type Calendar struct {
	loc      *time.Location
	dayStart time.Duration
}

// NewCalendar builds a Calendar. dayStart must be in [0, 24h).
func NewCalendar(loc *time.Location, dayStart time.Duration) (Calendar, error) {
	if loc == nil {
		return Calendar{}, errors.New("clock: business calendar needs a location")
	}
	if dayStart < 0 || dayStart >= 24*time.Hour {
		return Calendar{}, fmt.Errorf("clock: business day start %v outside [0, 24h)", dayStart)
	}
	return Calendar{loc: loc, dayStart: dayStart}, nil
}

// LoadCalendar loads the named IANA zone and uses StandardDayStart.
func LoadCalendar(zone string) (Calendar, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return Calendar{}, fmt.Errorf("clock: load business zone %q: %w", zone, err)
	}
	return NewCalendar(loc, StandardDayStart)
}

// Location returns the business time zone.
func (c Calendar) Location() *time.Location { return c.loc }

// Day returns the business day that contains t.
func (c Calendar) Day(t time.Time) BusinessDay {
	y, m, d := t.In(c.loc).Date()
	day := BusinessDay{Year: y, Month: m, Day: d}
	if t.Before(c.Start(day)) {
		return c.addDays(day, -1)
	}
	return day
}

// Start returns the instant at which business day d begins: dayStart as local
// wall time on that date. If that wall time falls in a DST gap, time.Date's
// normalisation applies.
func (c Calendar) Start(d BusinessDay) time.Time {
	h := c.dayStart / time.Hour
	m := (c.dayStart % time.Hour) / time.Minute
	s := (c.dayStart % time.Minute) / time.Second
	ns := c.dayStart % time.Second
	return time.Date(d.Year, d.Month, d.Day, int(h), int(m), int(s), int(ns), c.loc)
}

// NextStart returns the first business-day boundary strictly after t.
func (c Calendar) NextStart(t time.Time) time.Time {
	return c.Start(c.addDays(c.Day(t), 1))
}

func (c Calendar) addDays(d BusinessDay, n int) BusinessDay {
	y, m, dd := time.Date(d.Year, d.Month, d.Day+n, 12, 0, 0, 0, time.UTC).Date()
	return BusinessDay{Year: y, Month: m, Day: dd}
}
