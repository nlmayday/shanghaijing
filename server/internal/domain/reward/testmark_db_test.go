package reward_test

import "testing"

// ISS-407① (总指挥 2026-12-31): a test account's quest reward items are
// test-marked by the asset kernel; a regular account's are not.
func TestTestAccountQuestRewardIsMarked(t *testing.T) {
	v := newEnv(t, capBag)
	v.exec(t, `UPDATE accounts SET is_test = true WHERE account_id = $1`, acct)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "s1", "q_pot"))
	all := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1 AND source_class = 'QUEST'`, char)
	marked := v.int(t, `SELECT count(*) FROM items WHERE owner_character_id = $1 AND source_class = 'QUEST'
		AND test_marked`, char)
	if all == 0 || marked != all {
		t.Errorf("test account's quest rewards: %d of %d marked", marked, all)
	}
}

func TestRegularQuestRewardIsNotMarked(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "s1", "q_pot"))
	if n := v.int(t, `SELECT count(*) FROM items WHERE test_marked`); n != 0 {
		t.Errorf("%d regular quest reward items marked", n)
	}
}
