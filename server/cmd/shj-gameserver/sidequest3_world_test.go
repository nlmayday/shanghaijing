package main

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-D19 world side on the assembled process (dev stores, formal
// configuration, a WebSocket client, the GM debug Teleport): SQ105's echo
// appears when the character stands in its trigger circle; an attack or
// walking out of the observation range breaks the observation and counts
// nothing; a full observation completes the quest. SQ106's weakened yaowei
// appears in its circle once the faction line is heard and its defeat
// counts the KILL objective. Positions are read from the formal w01 source
// through the spawned entities and the configured coordinates below.

// Formal w01 points (data/maps/w01/map.yaml): the echo trigger, the
// carving, the yaowei trigger and the damage sites, in mm.
var (
	sq105EchoAt  = [2]int32{57_000, 93_000}
	sq105ScarAt  = [2]int32{69_000, 84_000}
	sq106GuardAt = [2]int32{160_000, 62_000}
	sq106Damage  = map[string][2]int32{"int_qh_sq106_damage_1": {150_000, 79_000},
		"int_qh_sq106_damage_2": {157_000, 74_000}, "int_qh_sq106_damage_3": {164_000, 70_000}}
)

// await reads envelopes for at most about d until match accepts one; nil
// when d runs out (the caller decides whether that fails). A read whose
// context expires closes the WebSocket, so it never times a read out: it
// sends a heartbeat and reads up to its answer (the gateway answers at
// once), then pauses and repeats. The heartbeats also keep the connection
// past net.disconnect_timeout_ms (15 s) of silence.
func (c *chapterClient) await(d time.Duration, match func(*pb.Envelope) bool) *pb.Envelope {
	c.t.Helper()
	end := time.Now().Add(d)
	for {
		c.beat()
		var hit *pb.Envelope
		c.next(func(e *pb.Envelope) bool {
			if match(e) {
				hit = e
				return true
			}
			return e.GetHeartbeatAck() != nil
		})
		if hit != nil {
			return hit
		}
		if !time.Now().Before(end) {
			return nil
		}
		time.Sleep(min(time.Until(end), 200*time.Millisecond))
	}
}

// beat sends one heartbeat.
func (c *chapterClient) beat() {
	c.t.Helper()
	c.send("", &pb.Envelope{Payload: &pb.Envelope_Heartbeat{Heartbeat: &pb.Heartbeat{
		ClientTimeUnixMs: time.Now().UnixMilli()}}})
}

// teleport puts the character at p (GM debug Teleport); false when p is
// not standable.
func (c *chapterClient) teleport(p [2]int32) bool {
	c.t.Helper()
	code, body := c.gm("Teleport", &pb.TeleportRequest{
		Target:   &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: strconv.FormatInt(c.char, 10)}},
		Position: &pb.Vec2{XMm: p[0], YMm: p[1]}})
	if code != http.StatusOK {
		c.t.Logf("teleport %v: %d %s", p, code, body)
	}
	return code == http.StatusOK
}

// near teleports within d mm of p (the first standable of four sides) and
// returns where the character stands.
func (c *chapterClient) near(p [2]int32, d int32) [2]int32 {
	c.t.Helper()
	for _, off := range [][2]int32{{d, 0}, {-d, 0}, {0, d}, {0, -d}} {
		at := [2]int32{p[0] + off[0], p[1] + off[1]}
		if c.teleport(at) {
			return at
		}
	}
	c.t.Fatalf("no standable point %d mm from %v", d, p)
	return [2]int32{}
}

func (c *chapterClient) gmOK(method string, req proto.Message) {
	c.t.Helper()
	if code, body := c.gm(method, req); code != http.StatusOK {
		c.t.Fatalf("GM %s: %d %s", method, code, body)
	}
}

func (c *chapterClient) target() *pb.GmTarget {
	return &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: strconv.FormatInt(c.char, 10)}}
}

// interactAt interacts with marker (standing at p) and wants it accepted.
func (c *chapterClient) interactAt(marker string, p [2]int32) {
	c.t.Helper()
	c.near(p, 1_000)
	// The world reloads the quest log after the last asset command on its
	// own schedule; until then the point is not watched (CONDITION_UNMET).
	var rc *pb.Envelope
	for range 20 {
		req := fmt.Sprintf("int-%s-%d", marker, c.seq+1)
		c.send(req, &pb.Envelope{Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{MarkerId: marker}}})
		rc = c.next(func(e *pb.Envelope) bool { return e.GetRequestId() == req && e.GetInteractReceipt() != nil })
		if rc.GetInteractReceipt().GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET {
			break
		}
		c.await(250*time.Millisecond, func(*pb.Envelope) bool { return false })
	}
	if !rc.GetInteractReceipt().GetAccepted() {
		c.t.Fatalf("interact %s: %v", marker, rc.GetInteractReceipt())
	}
}

// unitIn waits for the personal unit of template to enter the view.
func (c *chapterClient) unitIn(template string) uint64 {
	c.t.Helper()
	var id uint64
	c.await(10*time.Second, func(e *pb.Envelope) bool {
		for _, a := range append(e.GetWorldSnapshot().GetVisible(), e.GetWorldTickUpdate().GetEntered()...) {
			if a.GetTemplateId() == template {
				id = a.GetRef().GetEntityId()
			}
		}
		return id != 0
	})
	if id == 0 {
		c.t.Fatalf("personal unit %s never appeared", template)
	}
	return id
}

// observe starts observing entity and wants the receipt accepted.
func (c *chapterClient) observe(entity uint64) {
	c.t.Helper()
	req := fmt.Sprintf("obs-%d", c.seq+1)
	c.send(req, &pb.Envelope{Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{
		TargetEntityId: entity}}})
	rc := c.next(func(e *pb.Envelope) bool { return e.GetRequestId() == req && e.GetInteractReceipt() != nil })
	if r := rc.GetInteractReceipt(); !r.GetAccepted() || r.GetChannelId() == 0 {
		c.t.Fatalf("observe %d: %v", entity, r)
	}
}

// channelEnd waits for the observation's end: its interruption (with the
// reason) or its completion.
func (c *chapterClient) channelEnd(d time.Duration) (pb.ChannelInterruptReason, bool) {
	c.t.Helper()
	var reason pb.ChannelInterruptReason
	var done bool
	if c.await(d, func(e *pb.Envelope) bool {
		for _, ev := range e.GetWorldTickUpdate().GetEvents() {
			if x := ev.GetChannelInterrupted(); x != nil && x.GetKind() == pb.ChannelKind_CHANNEL_KIND_OBSERVE {
				reason = x.GetReason()
				return true
			}
			if x := ev.GetChannelCompleted(); x != nil && x.GetKind() == pb.ChannelKind_CHANNEL_KIND_OBSERVE {
				done = true
				return true
			}
		}
		return false
	}) == nil {
		c.t.Fatalf("the observation neither ended nor broke within %v", d)
	}
	return reason, done
}

// moveTo walks from at to p along a straight path (MoveIntent path).
func (c *chapterClient) moveTo(at, p [2]int32) {
	c.t.Helper()
	c.send("", &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: uint32(c.seq + 1),
		Mode:             &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: []*pb.Vec2{{XMm: p[0], YMm: p[1]}}}},
		ReportedPosition: &pb.Vec2{XMm: at[0], YMm: at[1]}}}})
}

func (c *chapterClient) autoAttack(entity uint64, on bool) {
	c.t.Helper()
	c.send("", &pb.Envelope{Payload: &pb.Envelope_AutoAttack{AutoAttack: &pb.AutoAttack{On: on, TargetEntityId: entity}}})
}

// waitObjective polls the log until questID/objectiveID reaches n.
func (r *chapterRig) waitObjective(questID, objectiveID string, n int64) {
	r.t.Helper()
	for range 100 {
		if r.objectiveView(questID, objectiveID).GetCurrent() >= n {
			return
		}
		r.client.await(200*time.Millisecond, func(*pb.Envelope) bool { return false })
	}
	r.t.Fatalf("%s/%s never reached %d: %v", questID, objectiveID, n, r.objectiveView(questID, objectiveID))
}

// SQ105 on the assembled world: the carving at its point, then the echo
// appears in its circle; an auto attack on it breaks the observation, so
// does walking out of the 8 m range; neither counts. Leaving beyond the
// leave radius takes the attacked echo away and a fresh one appears on
// the way back; observing it to the end completes the quest at 白砚.
func TestP2D19SQ105WorldOnDevStores(t *testing.T) {
	r := newClientChapterRig(t)
	c := r.client
	r.throughMQ104()
	r.ok("accept sq105", r.accept("npc_qh_02", "sq105"))
	c.interactAt("int_qh_sq105_scar", sq105ScarAt)
	r.waitObjective("sq105", "obj_sq105_scar", 1)
	c.gmOK("SetInvincible", &pb.SetInvincibleRequest{Target: c.target(), Enabled: true})

	c.near(sq105EchoAt, 2_000)
	echo := c.unitIn("m106_sq105")
	c.observe(echo)
	c.autoAttack(echo, true)
	if reason, done := c.channelEnd(5 * time.Second); done || reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST {
		r.t.Fatalf("attacking: reason %v completed %v, want CAST", reason, done)
	}
	c.autoAttack(echo, false)
	if o := r.objectiveView("sq105", "obj_sq105_watch"); o.GetCurrent() != 0 {
		r.t.Fatalf("the broken observation counted: %v", o)
	}

	// Beyond the 20 m leave radius the echo goes; back in the circle a new one comes.
	away := false
	for _, p := range [][2]int32{{36_000, 96_000}, {35_000, 90_000}, {57_000, 118_000}} {
		if away = c.teleport(p); away {
			break
		}
	}
	if !away {
		r.t.Fatal("no standable point beyond the echo's leave radius")
	}
	c.await(time.Second, func(*pb.Envelope) bool { return false })
	at := c.near(sq105EchoAt, 2_000)
	echo = c.unitIn("m106_sq105")
	c.observe(echo)
	c.moveTo(at, [2]int32{sq105EchoAt[0] + 13_000, sq105EchoAt[1]})
	if reason, done := c.channelEnd(10 * time.Second); done || reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_OUT_OF_RANGE {
		r.t.Fatalf("walking out: reason %v completed %v, want OUT_OF_RANGE", reason, done)
	}
	if o := r.objectiveView("sq105", "obj_sq105_watch"); o.GetCurrent() != 0 {
		r.t.Fatalf("the broken observation counted: %v", o)
	}

	c.near(sq105EchoAt, 2_000)
	c.observe(echo)
	if reason, done := c.channelEnd(25 * time.Second); !done {
		r.t.Fatalf("the full observation broke: %v", reason)
	}
	r.waitObjective("sq105", "obj_sq105_watch", 1)
	r.submitSide("npc_qh_02", "sq105", 30, 12)
}

// SQ106 on the assembled world: damage sites at their points, the talks
// and the faction line at the NPCs (the client's menu path); then the
// weakened yaowei appears in its circle and its defeat counts the KILL.
func TestP2D19SQ106WorldOnDevStores(t *testing.T) {
	r := newClientChapterRig(t)
	c := r.client
	r.throughMQ105()
	r.ok("accept sq106", r.accept("npc_qm_02", "sq106"))
	for _, m := range []string{"int_qh_sq106_damage_1", "int_qh_sq106_damage_2", "int_qh_sq106_damage_3"} {
		c.interactAt(m, sq106Damage[m])
	}
	r.waitObjective("sq106", "obj_sq106_damage_3", 1)
	r.ok("talk 顾长林", r.choose("npc_qh_03", "dlg_sq106_gu", "sq106_gu_nod"))
	r.ok("talk 阿绫", r.choose("npc_qh_04", "dlg_sq106_ling", "sq106_ling_nod"))
	r.ok("listen", r.choose("npc_qh_04", "dlg_sq106_v", "sq106_heard"))

	c.gmOK("SetInvincible", &pb.SetInvincibleRequest{Target: c.target(), Enabled: true})
	c.gmOK("SetAttributes", &pb.SetAttributesRequest{Target: c.target(), Overrides: []*pb.StatEntry{
		{StatId: "ATK_MIN", Value: 1_000_000}, {StatId: "ATK_MAX", Value: 1_000_000}}})
	c.near(sq106GuardAt, 2_000)
	guard := c.unitIn(sq106Guard)
	c.autoAttack(guard, true)
	r.waitObjective("sq106", "obj_sq106_kill", 1)
	r.fact("MECHANIC", "mech_heavy_hit_dodged", fmt.Sprintf("MECHANIC:w01:%d:%d:%d", 323_450, 93, r.char))
	r.submitSide("npc_qm_02", "sq106", 30, 12)
}
