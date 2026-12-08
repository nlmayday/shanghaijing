package world

import (
	"context"
	"strings"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Position transactions whose outcome is unknown (工程收尾 5c): an error
// that is not a *port.Error (a timeout, a lost connection) may or may not
// have committed. The world resends the same request (same request ID and
// content) until it gets a definite answer (success or a refusal), at most
// asset_tx.unknown_query_attempts_count resends spaced by
// asset_tx.unknown_query_backoff_ms, off every map loop.

// pauses records the waits between resends instead of sleeping.
type pauses struct {
	mu   sync.Mutex
	list []num.Millis
}

func (p *pauses) wait(_ context.Context, d num.Millis) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = append(p.list, d)
	return nil
}

func (p *pauses) got() []num.Millis {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]num.Millis(nil), p.list...)
}

// unknownTimes answers the first n relocations matching pick with an
// unknown outcome (context.DeadlineExceeded), then lets them through.
func unknownTimes(n int, pick func(port.Relocation) bool) func(port.Relocation) error {
	left := n
	return func(rl port.Relocation) error {
		if pick(rl) && left > 0 {
			left--
			return context.DeadlineExceeded
		}
		return nil
	}
}

func forward(rl port.Relocation) bool  { return !strings.HasSuffix(rl.RequestID, rollbackSuffix) }
func rollback(rl port.Relocation) bool { return strings.HasSuffix(rl.RequestID, rollbackSuffix) }

func retryRig(t *testing.T) (*handoffRig, *pauses) {
	t.Helper()
	r := handoffHarness(t)
	if r.rt.relocRetries < 2 || r.rt.relocBackoff <= 0 {
		t.Fatalf("retry parameters %d × %d ms: the tests need at least 2 resends", r.rt.relocRetries, r.rt.relocBackoff)
	}
	p := &pauses{}
	r.s.pause = p.wait
	return r, p
}

// sameRequests checks that calls are one request sent len(calls) times.
func sameRequests(t *testing.T, calls []port.Relocation) {
	t.Helper()
	for _, c := range calls[1:] {
		if c != calls[0] {
			t.Fatalf("resend %+v differs from %+v", c, calls[0])
		}
	}
}

// 区域出口的位置事务结果未知：用同一 request_id、同一内容重发，拿到确定结果（成功）后照常换图；
// 每次重发前等待配置的间隔。
func TestUnknownRelocationIsResentUntilDefinite(t *testing.T) {
	r, p := retryRig(t)
	r.reloc.failWhen = unknownTimes(2, forward)
	r.placeAt(cityMap, 9, cityGate)
	if !r.waitMap(9, marshMap, 400) {
		t.Fatalf("still on %s", r.mapOf(9))
	}
	calls := r.reloc.list()
	if len(calls) != 3 {
		t.Fatalf("position transactions %+v, want 3 sends of one request", calls)
	}
	sameRequests(t, calls)
	if got := p.got(); len(got) != 2 || got[0] != r.rt.relocBackoff || got[1] != r.rt.relocBackoff {
		t.Fatalf("waits %v, want 2 × %d ms", got, r.rt.relocBackoff)
	}
}

// 重发用完仍未知：按“可能已提交”处理，提交补偿事务（同样会重发），角色留在源图。
func TestUnknownRelocationExhaustedRollsBack(t *testing.T) {
	r, _ := retryRig(t)
	r.reloc.failWhen = unknownTimes(1<<30, forward)
	r.placeAt(cityMap, 9, cityGate)
	r.expectStays(t)
	calls := r.reloc.list()
	n := r.rt.relocRetries + 1
	if len(calls) != n+1 {
		t.Fatalf("position transactions %+v, want %d sends and a rollback", calls, n)
	}
	sameRequests(t, calls[:n])
	expectRollback(t, []port.Relocation{calls[0], calls[n]})
}

// 补偿事务结果未知同样重发，拿到成功后角色留在源图（不因一次超时被移出所有地图）。
func TestUnknownRollbackIsResent(t *testing.T) {
	r, _ := retryRig(t)
	r.onFirstRelocation(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.reloc.failWhen = unknownTimes(2, rollback)
	r.placeAt(cityMap, 9, cityGate)
	r.expectStays(t)
	calls := r.reloc.list()
	if len(calls) != 4 {
		t.Fatalf("position transactions %+v, want the relocation and 3 sends of its rollback", calls)
	}
	sameRequests(t, calls[1:])
	expectRollback(t, calls[:2])
}

// 被拒（*port.Error）是确定结果：不重发。
func TestRefusedRelocationIsNotResent(t *testing.T) {
	r, p := retryRig(t)
	r.reloc.failWhen = func(port.Relocation) error {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "refused")
	}
	r.placeAt(cityMap, 9, cityGate)
	r.expectStays(t)
	if calls := r.reloc.list(); len(calls) != 1 || len(p.got()) != 0 {
		t.Fatalf("position transactions %+v waits %v, want one send", calls, p.got())
	}
}

// 回城的位置事务结果未知：同样重发，成功后落到营地。
func TestUnknownRecallRelocationIsResent(t *testing.T) {
	r := travelHarness(t)
	p := &pauses{}
	r.s.pause = p.wait
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 45_000, Y: 50_000})
	before := len(r.reloc.list())
	r.reloc.mu.Lock()
	r.reloc.failWhen = unknownTimes(2, func(rl port.Relocation) bool {
		return rl.Reason == pb.MapTransferReason_MAP_TRANSFER_REASON_RECALL
	})
	r.reloc.mu.Unlock()
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	var e entity.Entity
	for range 400 {
		r.settle(1)
		if e, _ = r.playerOn(marshMap, 9); e.Move.Pos() == marshRespawn {
			break
		}
	}
	if e.Move.Pos() != marshRespawn {
		t.Fatalf("recall left the player at %v, want %v", e.Move.Pos(), marshRespawn)
	}
	calls := r.reloc.list()[before:]
	if len(calls) != 3 {
		t.Fatalf("recall position transactions %+v, want 3 sends", calls)
	}
	sameRequests(t, calls)
}
