package clock

import (
	"sync"
	"testing"
	"time"
)

func TestSystemNowTracksWallClock(t *testing.T) {
	before := time.Now()
	got := System{}.Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("System.Now()=%v not within [%v, %v]", got, before, after)
	}
}

func TestFakeStartsAtGivenTime(t *testing.T) {
	start := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	f := NewFake(start)
	if got := f.Now(); !got.Equal(start) {
		t.Fatalf("Now()=%v, want %v", got, start)
	}
	// A frozen clock does not move on its own.
	if got := f.Now(); !got.Equal(start) {
		t.Fatalf("second Now()=%v, want %v", got, start)
	}
}

func TestFakeAdvanceAndSet(t *testing.T) {
	start := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	f := NewFake(start)

	f.Advance(90 * time.Second)
	if want := start.Add(90 * time.Second); !f.Now().Equal(want) {
		t.Fatalf("after Advance Now()=%v, want %v", f.Now(), want)
	}

	f.Advance(-30 * time.Second)
	if want := start.Add(60 * time.Second); !f.Now().Equal(want) {
		t.Fatalf("after negative Advance Now()=%v, want %v", f.Now(), want)
	}

	jump := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	f.Set(jump)
	if !f.Now().Equal(jump) {
		t.Fatalf("after Set Now()=%v, want %v", f.Now(), jump)
	}
}

func TestFakeConcurrentAdvance(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f := NewFake(start)
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.Advance(time.Millisecond)
			_ = f.Now()
		}()
	}
	wg.Wait()
	if want := start.Add(50 * time.Millisecond); !f.Now().Equal(want) {
		t.Fatalf("Now()=%v, want %v", f.Now(), want)
	}
}

func TestFakeSatisfiesClock(t *testing.T) {
	var _ Clock = NewFake(time.Time{})
	var _ Clock = System{}
}
