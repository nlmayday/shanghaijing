package loadout_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-A09b: a refused SKILL_LOADOUT_SET says which rule it broke
// (AssetCommandResult.loadout_rejected: the first violation in slot order,
// its skill and node); a resend of the same request_id replays it.
func TestSkillLoadoutSetRejectedReason(t *testing.T) {
	v := newEnv(t, 0)
	type want struct {
		code      pb.ErrorCode
		violation pb.LoadoutViolation
		skill     string
		node      uint32
	}
	steps := []struct {
		req, what string
		node      int
		bar       []string
		want      want
	}{
		{"r1", "skill locked", 1, []string{"qmj_a1", "qmj_a2"},
			want{codeLocked, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_LOCKED, "qmj_a2", 2}},
		{"r2", "skill in a locked slot", 1, []string{"", "qmj_a1"},
			want{codeInvalid, pb.LoadoutViolation_LOADOUT_VIOLATION_SLOT_LOCKED, "", 2}},
		{"r3", "basic attack", 1, []string{"qmj_a0"},
			want{codeInvalid, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED, "qmj_a0", 0}},
		{"r4", "another class's skill", 1, []string{"zyw_a1"},
			want{codeUnknown, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED, "zyw_a1", 0}},
		{"r5", "unknown skill", 1, []string{"nope"},
			want{codeUnknown, pb.LoadoutViolation_LOADOUT_VIOLATION_SKILL_NOT_ALLOWED, "nope", 0}},
		{"r6", "four slots", 3, []string{"qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1"},
			want{codeInvalid, pb.LoadoutViolation_LOADOUT_VIOLATION_SLOT_LOCKED, "", 0}},
		{"r7", "duplicate", 5, []string{"qmj_a1", "qmj_a1"},
			want{codeInvalid, pb.LoadoutViolation_LOADOUT_VIOLATION_DUPLICATE, "qmj_a1", 0}},
		{"r8", "other manual's finisher", 5, []string{"qmj_a1", "qmj_q2"},
			want{codeInvalid, pb.LoadoutViolation_LOADOUT_VIOLATION_FINISHER_WRONG_MANUAL, "qmj_q2", 0}},
		{"r9", "a valid bar carries no reason", 5, []string{"qmj_q1", "qmj_s1", "qmj_a1"},
			want{}},
	}
	for _, s := range steps {
		v.atNode(t, s.node)
		r := v.setBar(t, s.req, s.bar...)
		wantResult(t, s.what, r, s.want.code)
		got := r.GetLoadoutRejected()
		if s.want.code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			if got != nil {
				t.Fatalf("%s: success carries loadout_rejected %v", s.what, got)
			}
			continue
		}
		if got.GetViolation() != s.want.violation || got.GetSkillId() != s.want.skill || got.GetNode() != s.want.node {
			t.Fatalf("%s: loadout_rejected %v, want %v %q node %d", s.what, got, s.want.violation, s.want.skill, s.want.node)
		}
		again := v.setBar(t, s.req, s.bar...)
		if !proto.Equal(again.GetLoadoutRejected(), got) || again.GetErrorCode() != s.want.code {
			t.Fatalf("%s: replay %v %v, want %v", s.what, again.GetErrorCode(), again.GetLoadoutRejected(), got)
		}
	}
}
