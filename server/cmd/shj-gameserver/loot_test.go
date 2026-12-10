package main

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type fakeLoot struct {
	err      error
	instance string
}

func (f *fakeLoot) SettleKill(context.Context, lootplan.Plan) (lootplan.SettleResult, error) {
	return lootplan.SettleResult{DeathEvent: 9}, f.err
}

func (f *fakeLoot) Pickup(context.Context, lootplan.PickupRequest) (*pb.AssetCommandResult, error) {
	return &pb.AssetCommandResult{}, f.err
}

func (f *fakeLoot) Expire(context.Context, lootplan.ExpireRequest) (lootplan.ExpireResult, error) {
	return lootplan.ExpireResult{DropID: 3}, f.err
}

func (f *fakeLoot) LiveDrops(_ context.Context, mapInstance string) ([]lootplan.GroundDropRecord, error) {
	f.instance = mapInstance
	return nil, f.err
}

// P2-B06: the world's loot ports reach asset/loot through the adapter: a
// definite refusal (*loot.Refusal) becomes a *port.Error with its code
// (the loop cancels or rejects); any other error stays an ordinary error
// (outcome unknown, the world resends); the map instance passes through.
func TestLootPortAdapter(t *testing.T) {
	f := &fakeLoot{}
	var a interface {
		port.KillSettler
		port.GroundLoot
	} = lootPort{svc: f}
	if r, err := a.SettleKill(context.Background(), lootplan.Plan{}); err != nil || r.DeathEvent != 9 {
		t.Fatalf("settle %+v %v", r, err)
	}
	if _, err := a.LiveDrops(context.Background(), port.MapInstanceID("qingqiu#1")); err != nil || f.instance != "qingqiu#1" {
		t.Fatalf("live drops %q %v", f.instance, err)
	}
	f.err = &loot.Refusal{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: "bad plan"}
	calls := map[string]error{}
	_, calls["settle"] = a.SettleKill(context.Background(), lootplan.Plan{})
	_, calls["pickup"] = a.Pickup(context.Background(), lootplan.PickupRequest{})
	_, calls["expire"] = a.Expire(context.Background(), lootplan.ExpireRequest{})
	_, calls["live"] = a.LiveDrops(context.Background(), "x")
	for name, err := range calls {
		var pe *port.Error
		if !errors.As(err, &pe) || pe.Code != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Errorf("%s: refusal became %v", name, err)
		}
	}
	f.err = errors.New("connection reset")
	if _, err := a.SettleKill(context.Background(), lootplan.Plan{}); err == nil || errors.As(err, new(*port.Error)) {
		t.Errorf("unknown outcome became %v", err)
	}
}

// A configuration whose loot package did not bind refuses every plan
// (nothing settles against an unknown pool) instead of failing start-up.
func TestLootCatalogWithoutBinding(t *testing.T) {
	c := unboundCatalog{reason: errors.New("missing loot tier")}
	if err := c.CheckPlan(lootplan.Plan{}); !errors.Is(err, loot.ErrNotAllowed) {
		t.Errorf("unbound catalog: %v", err)
	}
}
