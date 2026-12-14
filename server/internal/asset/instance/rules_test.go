package instance

import (
	"errors"
	"fmt"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func stack(id int64) Item {
	return Item{ID: id, Kind: KindStack, TemplateID: "mat_iron", Amount: 10, Binding: Unbound,
		Source: Source{Class: "NATURAL"}, RootEventID: "drop:d1", Place: InSlot(LocBag, 1, "BAG", int(id), 7)}
}

// 15 §6.1: only stacks of the same template, binding (and bound owner),
// source class and expiry merge; different binding states never mix.
func TestCanStack(t *testing.T) {
	if err := CanStack(stack(1), stack(2)); err != nil {
		t.Fatalf("identical stacks: %v", err)
	}
	expiry := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)
	cases := map[string]func(*Item){
		"template":      func(b *Item) { b.TemplateID = "mat_copper" },
		"binding":       func(b *Item) { b.Binding, b.BoundOwnerID = BoundToCharacter, 7 },
		"bound owner":   func(b *Item) { b.Binding, b.BoundOwnerID = BoundToCharacter, 8 },
		"source class":  func(b *Item) { b.Source.Class = "STORE" },
		"expiry":        func(b *Item) { b.ExpiresAt = expiry },
		"equipment":     func(b *Item) { b.Kind = KindEquipment },
		"terminal":      func(b *Item) { b.Place = Place{Location: LocConsumed, Slot: NoSlot} },
		"same instance": func(b *Item) { b.ID = 1 },
	}
	for name, mutate := range cases {
		a := stack(1)
		if name == "bound owner" {
			a.Binding, a.BoundOwnerID = BoundToCharacter, 7
		}
		b := stack(2)
		mutate(&b)
		if err := CanStack(a, b); !errors.Is(err, ErrStackMismatch) && !errors.Is(err, ErrTerminal) && !errors.Is(err, ErrBadInput) {
			t.Errorf("%s: %v, want refusal", name, err)
		}
	}
	a, b := stack(1), stack(2)
	a.Binding, a.BoundOwnerID, b.Binding, b.BoundOwnerID = BoundToCharacter, 7, BoundToCharacter, 7
	if err := CanStack(a, b); err != nil {
		t.Errorf("same binding and owner: %v", err)
	}
}

// §3 invariant 6: a new instance names its generating root event, a
// registered kind and a non-empty reference.
func TestValidRootEvent(t *testing.T) {
	for _, ok := range []string{"drop:death-1:3", "quest:q01:42", "shop:9001", "gm:case-7", "test:range-1",
		"craft:77", "reward:e1", "activity:a1", "compensation:c1", "migration:m1", "starter:11:qr_e"} {
		if err := ValidRootEvent(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "drop", "drop:", ":1", "loot:1", "DROP:1", "drop: "} {
		if err := ValidRootEvent(bad); !errors.Is(err, ErrRootEvent) {
			t.Errorf("%q: %v, want ErrRootEvent", bad, err)
		}
	}
}

// The starter weapon (ISS-305① 总指挥 2026-12-14) is a new instance of
// source class STARTER under a "starter:" root; STARTER is not a test mark.
func TestStarterSource(t *testing.T) {
	it := Item{ID: 9, Kind: KindEquipment, TemplateID: "eq_lq_wpn_qm", Amount: 1, Binding: BoundToCharacter,
		BoundOwnerID: 7, Source: Source{Class: "STARTER", EventID: "starter:7:qr_e"}, RootEventID: "starter:7:qr_e",
		Place: InSlot(LocBag, 1, "BAG", 0, 7)}
	if err := checkNew(it, &Equipment{}); err != nil {
		t.Fatalf("starter weapon: %v", err)
	}
	if it.TestMarked() {
		t.Error("STARTER is not a test source")
	}
}

// Primitive errors map to the asset error codes of P2-S01.
func TestCode(t *testing.T) {
	want := map[error]pb.ErrorCode{
		ErrNotFound:                      pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND,
		ErrTerminal:                      pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL,
		ErrUnknownLocation:               pb.ErrorCode_ERROR_CODE_ASSET_INVARIANT_FROZEN,
		ErrEdgeNotAllowed:                pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID,
		ErrStackMismatch:                 pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH,
		ErrSplitAmount:                   pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID,
		ErrStackLimit:                    pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID,
		ErrSlotInvalid:                   pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID,
		ErrRootEvent:                     pb.ErrorCode_ERROR_CODE_INTERNAL,
		ErrBadInput:                      pb.ErrorCode_ERROR_CODE_INTERNAL,
		&VersionError{Current: stack(1)}: pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION,
		errors.New("database down"):      pb.ErrorCode_ERROR_CODE_INTERNAL,
	}
	for err, code := range want {
		if got := Code(fmt.Errorf("wrapped: %w", err)); got != code {
			t.Errorf("%v: %v, want %v", err, got, code)
		}
	}
}
