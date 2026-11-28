package clock

import (
	"testing"
	"time"
)

func shanghai(t *testing.T) Calendar {
	t.Helper()
	c, err := LoadCalendar(DefaultZone)
	if err != nil {
		t.Fatalf("LoadCalendar(%q): %v", DefaultZone, err)
	}
	return c
}

func TestBusinessDayBoundary(t *testing.T) {
	c := shanghai(t)
	loc := c.Location()
	cases := []struct {
		name string
		at   time.Time
		want BusinessDay
	}{
		{"exactly 05:00", time.Date(2026, 11, 28, 5, 0, 0, 0, loc), BusinessDay{2026, 11, 28}},
		{"1ns before 05:00", time.Date(2026, 11, 28, 4, 59, 59, 999999999, loc), BusinessDay{2026, 11, 27}},
		{"midnight", time.Date(2026, 11, 28, 0, 0, 0, 0, loc), BusinessDay{2026, 11, 27}},
		{"late evening", time.Date(2026, 11, 28, 23, 59, 59, 0, loc), BusinessDay{2026, 11, 28}},
		{"utc input at boundary", time.Date(2026, 11, 27, 21, 0, 0, 0, time.UTC), BusinessDay{2026, 11, 28}},
		{"utc input 1ns before", time.Date(2026, 11, 27, 20, 59, 59, 999999999, time.UTC), BusinessDay{2026, 11, 27}},
		{"month rollover", time.Date(2027, 1, 1, 4, 0, 0, 0, loc), BusinessDay{2026, 12, 31}},
		{"leap day", time.Date(2028, 3, 1, 4, 59, 0, 0, loc), BusinessDay{2028, 2, 29}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := c.Day(tc.at); got != tc.want {
				t.Fatalf("Day(%v)=%v, want %v", tc.at, got, tc.want)
			}
		})
	}
}

func TestBusinessDayStartAndNext(t *testing.T) {
	c := shanghai(t)
	loc := c.Location()
	day := BusinessDay{2026, 11, 28}
	wantStart := time.Date(2026, 11, 28, 5, 0, 0, 0, loc)
	if got := c.Start(day); !got.Equal(wantStart) {
		t.Fatalf("Start(%v)=%v, want %v", day, got, wantStart)
	}
	if got := c.Day(c.Start(day)); got != day {
		t.Fatalf("Day(Start(d))=%v, want %v", got, day)
	}

	next := time.Date(2026, 11, 29, 5, 0, 0, 0, loc)
	cases := []time.Time{
		wantStart, // exactly on a boundary: next is strictly after
		time.Date(2026, 11, 28, 12, 0, 0, 0, loc),
		time.Date(2026, 11, 29, 4, 59, 59, 999999999, loc),
	}
	for _, at := range cases {
		if got := c.NextStart(at); !got.Equal(next) {
			t.Fatalf("NextStart(%v)=%v, want %v", at, got, next)
		}
	}
	early := time.Date(2026, 11, 28, 3, 0, 0, 0, loc)
	if got := c.NextStart(early); !got.Equal(wantStart) {
		t.Fatalf("NextStart(%v)=%v, want %v", early, got, wantStart)
	}
}

func TestBusinessDayString(t *testing.T) {
	if got := (BusinessDay{2026, 3, 7}).String(); got != "2026-03-07" {
		t.Fatalf("String()=%q, want 2026-03-07", got)
	}
}

func TestBusinessDayWithFakeClock(t *testing.T) {
	c := shanghai(t)
	f := NewFake(time.Date(2026, 11, 28, 4, 59, 59, 0, c.Location()))
	if got := c.Day(f.Now()); got != (BusinessDay{2026, 11, 27}) {
		t.Fatalf("before boundary Day=%v", got)
	}
	f.Advance(time.Second)
	if got := c.Day(f.Now()); got != (BusinessDay{2026, 11, 28}) {
		t.Fatalf("after boundary Day=%v", got)
	}
}

func TestNewCalendarValidation(t *testing.T) {
	if _, err := NewCalendar(nil, StandardDayStart); err == nil {
		t.Fatal("nil location: want error")
	}
	for _, d := range []time.Duration{-time.Nanosecond, 24 * time.Hour} {
		if _, err := NewCalendar(time.UTC, d); err == nil {
			t.Fatalf("dayStart %v: want error", d)
		}
	}
	if _, err := LoadCalendar("No/Such_Zone"); err == nil {
		t.Fatal("unknown zone: want error")
	}
}

func TestCustomZoneAndDayStart(t *testing.T) {
	c, err := NewCalendar(time.UTC, 0)
	if err != nil {
		t.Fatalf("NewCalendar: %v", err)
	}
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	if got := c.Day(at); got != (BusinessDay{2026, 5, 1}) {
		t.Fatalf("midnight-start Day=%v", got)
	}
	if got := c.Day(at.Add(-time.Nanosecond)); got != (BusinessDay{2026, 4, 30}) {
		t.Fatalf("midnight-start Day before=%v", got)
	}
}

// In a zone with daylight saving time the boundary is still 05:00 local wall
// time on each date, so day lengths may be 23h or 25h.
func TestBusinessDayAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	c, err := NewCalendar(loc, StandardDayStart)
	if err != nil {
		t.Fatalf("NewCalendar: %v", err)
	}
	// New York springs forward at 2026-03-08 02:00, which lies inside the
	// business day labelled 2026-03-07 (03-07 05:00 to 03-08 05:00).
	s1 := c.Start(BusinessDay{2026, 3, 7})
	s2 := c.Start(BusinessDay{2026, 3, 8})
	if got := s2.Sub(s1); got != 23*time.Hour {
		t.Fatalf("spring-forward business day length=%v, want 23h", got)
	}
	if got := c.Day(s2.Add(-time.Nanosecond)); got != (BusinessDay{2026, 3, 7}) {
		t.Fatalf("Day before boundary=%v", got)
	}
}
