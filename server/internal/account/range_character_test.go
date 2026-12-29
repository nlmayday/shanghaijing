//go:build shjrange

package account

import (
	"context"
	"strconv"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The range-only creation takes a class that is not open this phase; the
// formal CreateCharacter still refuses it, and an unknown class is refused
// by both.
func TestCreateRangeCharacterAnyConfiguredClass(t *testing.T) {
	h := newHarness(t)
	in := func(class string) CreateCharacterInput {
		reqSeq++
		return CreateCharacterInput{RequestID: "rng-" + strconv.Itoa(reqSeq), Name: "试剑甲", ClassID: class, PresetID: "default"}
	}
	if _, err := h.svc.CreateCharacter(context.Background(), alicePrincipal, in("wly")); CodeOf(err) != pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_NOT_OPEN {
		t.Errorf("CreateCharacter wly: %v, want CLASS_NOT_OPEN", err)
	}
	c, err := h.svc.CreateRangeCharacter(context.Background(), alicePrincipal, in("wly"))
	if err != nil || c.ClassID != "wly" {
		t.Fatalf("CreateRangeCharacter wly: %+v %v", c, err)
	}
	if _, err := h.svc.CreateRangeCharacter(context.Background(), alicePrincipal, in("nope")); CodeOf(err) != pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_INVALID {
		t.Errorf("CreateRangeCharacter nope: %v, want CLASS_INVALID", err)
	}
}
