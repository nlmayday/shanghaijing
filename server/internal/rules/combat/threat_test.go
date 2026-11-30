package combat

import "testing"

var testThreat = ThreatParams{DecayBPS: 200, DecayInterval: 1000, SwitchBPS: 1000}

// Threat is the effective HP damage (shield absorption excluded by the
// caller), scaled; negative damage gives none.
func TestThreatOfDamage(t *testing.T) {
	if got := ThreatOfDamage(106); got != 106*ThreatScale {
		t.Fatalf("threat of 106 = %d", got)
	}
	if got := ThreatOfDamage(-5); got != 0 {
		t.Fatalf("threat of -5 = %d", got)
	}
}

// 2% a second: 100 000 → 98 000 → 96 040; zero intervals change nothing.
func TestDecayThreat(t *testing.T) {
	if got := DecayThreat(testThreat, 100_000, 1); got != 98_000 {
		t.Fatalf("one interval %d", got)
	}
	if got := DecayThreat(testThreat, 100_000, 2); got != 96_040 {
		t.Fatalf("two intervals %d", got)
	}
	if got := DecayThreat(testThreat, 100_000, 0); got != 100_000 {
		t.Fatalf("no interval %d", got)
	}
}

// 10% hysteresis: 110 does not take over from 100, 111 does; anything
// takes over from zero.
func TestTakesOver(t *testing.T) {
	if TakesOver(testThreat, 100, 110) {
		t.Fatal("110 took over from 100")
	}
	if !TakesOver(testThreat, 100, 111) {
		t.Fatal("111 did not take over from 100")
	}
	if !TakesOver(testThreat, 0, 1) {
		t.Fatal("1 did not take over from 0")
	}
}

func TestThreatParamsValidate(t *testing.T) {
	if err := testThreat.Validate(); err != nil {
		t.Fatal(err)
	}
	if (ThreatParams{DecayBPS: 200}).Validate() == nil {
		t.Fatal("zero interval accepted")
	}
}
