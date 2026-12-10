package world

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-B17 他方请求（DEC-2026-151①）：port.Profile.IsTest 是账号级测试标记，网关进入世界时填入；世界据此给
// 该角色的埋点置测试标记（telemetry.Event.TestMarked），正式账号不置。

// joinAs joins c with a profile of the given test mark.
func (h *harness) joinAs(c port.CharacterID, conn port.ConnID, test bool) (port.JoinResult, error) {
	return await(h, func() (port.JoinResult, error) {
		return h.s.Join(context.Background(), port.JoinRequest{Character: c, Conn: conn, RequestID: "enter",
			Profile: port.Profile{Account: 7, Name: "青云", ClassID: "qmj", AppearanceID: "p1", IsTest: test}})
	})
}

// 进入与离开世界：测试账号的 world.session.entered、world.session.ended 带测试标记，正式账号不带。
func TestSessionEventsCarryTheTestMark(t *testing.T) {
	for _, test := range []bool{true, false} {
		h := newHarness(t, newMemStore(), epoch)
		if _, err := h.joinAs(char, "c1", test); err != nil {
			t.Fatal(err)
		}
		if _, err := h.leave(char, "c1", port.LeaveLogout); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"world.session.entered", "world.session.ended"} {
			if ev := h.ev.named(name); len(ev) != 1 || ev[0].TestMarked != test {
				t.Fatalf("test account %v: %s %+v", test, name, ev)
			}
		}
	}
}

// 补偿传送的 transport.trip.completed 也带测试标记（总指挥 2026-12-10）。
func TestCompensatedTripCarriesTheTestMark(t *testing.T) {
	r := travelHarness(t)
	if _, err := r.leave(9, "c-9", port.LeaveLogout); err != nil {
		t.Fatal(err)
	}
	if _, err := r.joinAs(9, "c-9", true); err != nil {
		t.Fatal(err)
	}
	r.dl.take("c-9")
	r.placeAt(cityMap, 9, geom.Pt{X: courierStand.X, Y: courierStand.Y - 1500})
	r.sendTeleport()
	r.onMap(cityMap, func(_ zone.Tick, sc *scene.Scene) { kill(sc, 9) })
	r.kernel.release()
	r.settle(20)
	got := r.ev.named(eventTripCompleted)
	if len(got) != 1 || !got[0].TestMarked || !field(got[0], "compensated").Bool {
		t.Fatalf("trip events %+v, want one test-marked compensated trip", got)
	}
}
