package world

import (
	"testing"
	"time"
)

func TestTickP99Check(t *testing.T) {
	ok := make([]time.Duration, 100)
	for i := range ok {
		ok[i] = time.Millisecond
	}
	if err := checkTickP99(ok); err != nil {
		t.Fatalf("1 ms ticks failed: %v", err)
	}
	slow := append([]time.Duration(nil), ok...)
	slow[98], slow[99] = 16*time.Millisecond, 16*time.Millisecond
	if err := checkTickP99(slow); err == nil {
		t.Fatal("P99 16 ms passed")
	}
	if err := checkTickP99(nil); err == nil {
		t.Fatal("no samples passed")
	}
}
