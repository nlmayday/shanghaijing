package combat

import "testing"

// §7.0.1 BUFF_STAT "同名同源刷新，同名异源取最高" (DEC-2026-089): the name is
// the applying effect, so two different buffs of one caster coexist under
// the one dictionary row, a second caster's instance of the same buff keeps
// the higher value, and the same caster refreshes its own.
func TestBuffStatStacksPerEffect(t *testing.T) {
	p := testParams(t)
	add := func(cur []ActiveStatus, in ActiveStatus) []ActiveStatus {
		t.Helper()
		out, err := StackStatus(p, cur, in)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	cur := add(nil, ActiveStatus{StatusID: "BUFF_STAT", Effect: "guard", Source: "a", Value: 2500, ExpiresAt: 3000})
	cur = add(cur, ActiveStatus{StatusID: "BUFF_STAT", Effect: "block", Source: "a", Value: 1250, ExpiresAt: 4000})
	if len(cur) != 2 {
		t.Fatalf("two different buffs of one caster: %+v, want both kept", cur)
	}
	cur = add(cur, ActiveStatus{StatusID: "BUFF_STAT", Effect: "guard", Source: "b", Value: 1000, ExpiresAt: 9000})
	if len(cur) != 2 || cur[0].Source != "a" || cur[0].Value != 2500 {
		t.Fatalf("a lower guard of another caster: %+v, want the higher one kept", cur)
	}
	cur = add(cur, ActiveStatus{StatusID: "BUFF_STAT", Effect: "guard", Source: "a", Value: 2500, ExpiresAt: 6000})
	if len(cur) != 2 || cur[0].ExpiresAt != 6000 || cur[1].Effect != "block" || cur[1].ExpiresAt != 4000 {
		t.Fatalf("same caster's guard again: %+v, want the guard refreshed and the block untouched", cur)
	}
}
