package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// sessionConfig is what one bot needs to reach the server.
type sessionConfig struct {
	base  string // player site, e.g. http://host:18020
	build string
	// netem, when set, delays the uplink (SEC-004 weak network).
	netemLatency time.Duration
	netemLossBps int
	seed         uint64
}

// session is one bot's account, character and current connection. All
// methods run on the bot's own goroutine.
type session struct {
	cfg    sessionConfig
	api    *accountClient
	acct   poolAccount
	token  string
	charID string

	c        *conn
	connID   string // last successful handshake's connection ID
	st       worldState
	stats    *stats
	clockOff time.Duration // server time − local time at handshake
	pathMax  int

	moveSeq     uint32
	castSeq     uint32
	pendingCast map[uint32]time.Time
	pendingReq  map[string]time.Time
	castReq     map[string]uint32
	// castInfo is the send-time context of each cast request in flight.
	castInfo map[string]castCtx
	// safeZone tells whether a point is in a safe zone (the map's; nil when
	// the bot has no map); only the refusal classifier reads it.
	safeZone func(geom.Pt) bool
	// lastCast is the latest CastStarted for this bot (windup+recovery).
	lastCast    *pb.CastStarted
	lastCastAt  time.Time
	lastBasicAt time.Time
	// retryAt holds the next cast back after a cooldown refusal.
	retryAt      time.Time
	corrections  []*pb.PositionCorrection
	errors       []pb.ErrorCode
	disconnected pb.ErrorCode
	snapshots    int
	respawns     int
	takenOver    bool
	// early holds tick updates that arrived before this connection's
	// snapshot; they are applied after it when newer.
	early []inbound
	// snapTick is the connection's snapshot count when it was opened.
	snapAtConnect int
	// worldSkew is world clock minus gateway clock at the last snapshot
	// when they differ by more than a second.
	worldSkew time.Duration
	// noProbe turns the move-latency probe off (floods must stay below the
	// total message rate).
	noProbe bool
	// configHash is the handshake's config hash (asset commands echo it).
	configHash string
	// onFrame, when set, sees every downlink frame after the session
	// applied it (the chapter-one suite tracks quests and tutorial with it).
	onFrame func(inbound)
	// assets times the bot's asset commands (asset_client.go, P2-D11).
	assets *assetTracker
	// lastAssetSeq is the uplink seq of the last asset command sent.
	lastAssetSeq uint64
}

func newSession(cfg sessionConfig, acct poolAccount, st *stats) *session {
	device := "bot-" + strings.TrimPrefix(acct.Name, botAccountPrefix)
	return &session{cfg: cfg, api: newAccountClient(cfg.base, device, cfg.build), acct: acct, charID: acct.CharacterID,
		stats: st, pendingCast: map[uint32]time.Time{}, pendingReq: map[string]time.Time{}, castReq: map[string]uint32{},
		assets: newAssetTracker()}
}

func requestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// login gets a session token.
func (s *session) login(ctx context.Context) error {
	tok, err := s.api.login(ctx, s.acct.Name, s.acct.Password)
	if err != nil {
		return err
	}
	s.token = tok
	return nil
}

// ensureCharacter picks the account's character, creating one of the
// first open class when there is none (the bot's character name carries
// the fixed prefix).
func (s *session) ensureCharacter(ctx context.Context, nameSeed uint64) error {
	list, err := s.api.listCharacters(ctx, s.token)
	if err != nil {
		return err
	}
	if len(list.GetCharacters()) > 0 {
		s.charID = list.GetCharacters()[0].GetCharacterId()
		return nil
	}
	if len(list.GetOpenClassIds()) == 0 {
		return errors.New("没有开放的门派")
	}
	for attempt := uint64(0); attempt < 8; attempt++ {
		ch, err := s.api.createCharacter(ctx, s.token, requestID(), characterName(nameSeed+attempt*104729), list.GetOpenClassIds()[0])
		if errCode(err) == pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN {
			continue
		}
		if err != nil {
			return err
		}
		s.charID = ch.GetCharacterId()
		return nil
	}
	return errors.New("角色名连续重名")
}

// connect selects the character, opens the WebSocket, handshakes (with
// resume_connection_id on a reconnect) and enters the world, returning
// once the snapshot is applied and acknowledged.
func (s *session) connect(ctx context.Context, resume bool) error {
	sel, err := s.api.selectCharacter(ctx, s.token, s.charID)
	if err != nil {
		return err
	}
	prev := ""
	if resume {
		prev = s.connID
	}
	var netem *delayLine
	if s.cfg.netemLatency > 0 {
		netem = newDelayLine(s.cfg.netemLatency, s.cfg.netemLossBps, s.cfg.seed)
	}
	c, err := dialWorld(ctx, s.cfg.base, sel.GetGatewayPath(), sel.GetConnectionTicket(), prev, s.cfg.build, netem)
	if err != nil {
		return err
	}
	s.c, s.connID = c, c.hs.GetConnectionId()
	s.clockOff = time.Duration(c.hs.GetServerTimeUnixMs()-time.Now().UnixMilli()) * time.Millisecond
	s.pathMax = int(c.hs.GetPathMaxPoints())
	s.configHash = c.hs.GetConfigHash()
	s.disconnected = pb.ErrorCode_ERROR_CODE_UNSPECIFIED
	s.moveSeq, s.castSeq = 0, 0
	s.pendingCast, s.castReq = map[uint32]time.Time{}, map[string]uint32{}
	go s.heartbeat(c, time.Duration(c.hs.GetHeartbeatIntervalMs())*time.Millisecond)
	want := s.snapshots + 1
	s.snapAtConnect, s.early = s.snapshots, nil
	rid := requestID()
	s.pendingReq[rid] = time.Now()
	c.send(&pb.Envelope{RequestId: rid, Payload: &pb.Envelope_EnterWorldRequest{EnterWorldRequest: &pb.EnterWorldRequest{}}})
	return s.until(ctx, 15*time.Second, func() bool { return s.snapshots >= want })
}

// heartbeat sends Heartbeat every interval until the connection closes.
func (s *session) heartbeat(c *conn, every time.Duration) {
	if every <= 0 {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-c.closed:
			return
		case <-t.C:
			c.send(&pb.Envelope{Payload: &pb.Envelope_Heartbeat{Heartbeat: &pb.Heartbeat{ClientTimeUnixMs: time.Now().UnixMilli()}}})
		}
	}
}

// awaitingSnapshot is true between connecting and this connection's
// first snapshot.
func (s *session) awaitingSnapshot() bool { return s.snapshots == s.snapAtConnect }

// serverNowMs estimates the server clock.
func (s *session) serverNowMs() int64 { return time.Now().Add(s.clockOff).UnixMilli() }

var errConnClosed = errors.New("connection closed")

// until handles frames until done() holds, the connection closes or the
// timeout passes.
func (s *session) until(ctx context.Context, timeout time.Duration, done func() bool) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for !done() {
		select {
		case m := <-s.c.in:
			s.handle(m)
		case <-s.c.closed:
			s.drain()
			if done() {
				return nil
			}
			return fmt.Errorf("%w: %v (notice %s)", errConnClosed, s.c.closeErr(), s.disconnected)
		case <-deadline.C:
			return fmt.Errorf("timeout after %v", timeout)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// drain handles frames already received before the close.
func (s *session) drain() {
	for {
		select {
		case m := <-s.c.in:
			s.handle(m)
		default:
			return
		}
	}
}

// handle applies one downlink frame and records its measurements.
func (s *session) handle(m inbound) {
	for _, d := range s.c.acked(m.env.GetAck(), m.at) {
		s.stats.latency(classMove, d)
	}
	if rid := m.env.GetRequestId(); rid != "" {
		delete(s.pendingReq, rid)
	}
	if s.onFrame != nil {
		defer s.onFrame(m)
	}
	switch p := m.env.GetPayload().(type) {
	case *pb.Envelope_WorldSnapshot:
		s.handleSnapshot(p.WorldSnapshot, m)
	case *pb.Envelope_WorldTickUpdate:
		if s.awaitingSnapshot() {
			s.early = append(s.early, m)
			return
		}
		s.handleTick(p.WorldTickUpdate, m)
		if s.st.tickHz > 0 {
			s.stats.tickFrame(m.env.GetServerTick(), time.Second/time.Duration(s.st.tickHz), m.at)
		}
	case *pb.Envelope_RespawnResult:
		s.st.applyRespawn(p.RespawnResult)
		s.respawns++
		s.stats.count("respawned")
	case *pb.Envelope_HeartbeatAck:
		s.stats.latency("rtt", m.at.Sub(time.UnixMilli(p.HeartbeatAck.GetClientTimeUnixMs())))
	case *pb.Envelope_AssetCommandResult:
		s.assets.settle(p.AssetCommandResult, m.env.GetRequestId(), m.at, s.stats)
	case *pb.Envelope_Error:
		s.handleError(p.Error, m)
	case *pb.Envelope_DisconnectNotice:
		s.disconnected = p.DisconnectNotice.GetCode()
		s.stats.count("disconnect." + codeName(s.disconnected))
	case *pb.Envelope_SessionTakenOver:
		s.takenOver = true
		s.stats.count("disconnect.taken_over")
	}
}

// handleSnapshot replaces the state, acknowledges the snapshot and applies
// the deltas that overtook it.
func (s *session) handleSnapshot(w *pb.WorldSnapshot, m inbound) {
	s.st.applySnapshot(w, m.env.GetServerTick())
	// World timestamps (cooldown ends, respawnable_at) are map loop tick
	// times; on the dev machine they ran ahead of the gateway's wall clock
	// in the handshake by minutes (A.md 他方请求), so the bot keeps the
	// world clock from the snapshot and counts the skew.
	hsOff := s.clockOff
	s.clockOff = time.Duration(w.GetServerTimeUnixMs()-m.at.UnixMilli()) * time.Millisecond
	if d := s.clockOff - hsOff; d > time.Second || d < -time.Second {
		s.stats.count("warn.world_clock_skew")
		s.worldSkew = d
	}
	s.snapshots++
	s.c.send(&pb.Envelope{Payload: &pb.Envelope_ResumeAck{ResumeAck: &pb.ResumeAck{SnapshotTick: m.env.GetServerTick()}}})
	early := s.early
	s.early = nil
	for _, e := range early { // deltas that overtook the snapshot (C05②)
		if e.env.GetServerTick() > m.env.GetServerTick() {
			s.handleTick(e.env.GetWorldTickUpdate(), e)
		}
	}
}

func (s *session) handleTick(u *pb.WorldTickUpdate, m inbound) {
	for _, ev := range u.GetEvents() {
		if cs := ev.GetCastStarted(); cs != nil && cs.GetCasterEntityId() == s.st.self && cs.GetCastSeq() != 0 {
			if t, ok := s.pendingCast[cs.GetCastSeq()]; ok {
				s.stats.latency(classSkill, m.at.Sub(t))
				delete(s.pendingCast, cs.GetCastSeq())
			}
			s.lastCast, s.lastCastAt = cs, m.at
			if cs.GetSkillId() == s.st.basicSkill {
				s.lastBasicAt = m.at
			}
			s.stats.count("cast.started")
		}
		if d := ev.GetDamageDealt(); d != nil && d.GetSourceEntityId() == s.st.self {
			s.stats.count("damage.dealt")
		}
		if d := ev.GetEntityDied(); d != nil && d.GetEntityId() == s.st.self {
			s.stats.count("died")
		}
	}
	if c := s.st.applyTick(u, m.env.GetServerTick()); c != nil {
		s.corrections = append(s.corrections, c)
		s.stats.count("correction." + strings.TrimPrefix(c.GetReason().String(), "CORRECTION_REASON_"))
		if isRejection(c.GetReason()) {
			s.stats.count("reject." + strings.TrimPrefix(c.GetReason().String(), "CORRECTION_REASON_"))
		}
	}
}

// refusedCodes are gameplay refusals of a skill or respawn: the server
// judged the intent and said no (target moved out of range, cooldown not
// over). They are counted, not errors.
func refused(code pb.ErrorCode) bool {
	n := code.String()
	return code == pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD || strings.HasPrefix(n, "ERROR_CODE_SKILL_") || strings.HasPrefix(n, "ERROR_CODE_TARGET_") ||
		strings.HasPrefix(n, "ERROR_CODE_RESPAWN_")
}

// cooldownRetry is how long the bot waits after a cooldown refusal.
const cooldownRetry = 200 * time.Millisecond

func codeName(c pb.ErrorCode) string { return strings.TrimPrefix(c.String(), "ERROR_CODE_") }

func (s *session) handleError(e *pb.ErrorReply, m inbound) {
	s.errors = append(s.errors, e.GetCode())
	if c, ok := s.castInfo[m.env.GetRequestId()]; ok {
		delete(s.castInfo, m.env.GetRequestId())
		code := e.GetCode()
		if !c.sentAt.IsZero() {
			c.waited = m.at.Sub(c.sentAt)
		}
		if code == pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET || code == pb.ErrorCode_ERROR_CODE_SKILL_OUT_OF_RANGE {
			s.countCastReject(codeName(code), c) // classify before the target is dropped
		}
		if code == pb.ErrorCode_ERROR_CODE_SKILL_INVALID_TARGET {
			s.st.dropTarget(c.target) // do not retry it, pick another
		}
	}
	if seq, ok := s.castReq[m.env.GetRequestId()]; ok { // a refused cast was answered too
		if t, ok := s.pendingCast[seq]; ok {
			s.stats.latency(classSkill, m.at.Sub(t))
			delete(s.pendingCast, seq)
		}
		delete(s.castReq, m.env.GetRequestId())
	}
	if e.GetCode() == pb.ErrorCode_ERROR_CODE_SKILL_ON_COOLDOWN {
		s.retryAt = m.at.Add(cooldownRetry)
	}
	if refused(e.GetCode()) {
		s.stats.count("refused." + codeName(e.GetCode()))
		return
	}
	s.stats.count("error." + codeName(e.GetCode()))
}

// ---- intents (only intents are sent, never results; AGENTS.md §4)

func vec(p geom.Pt) *pb.Vec2 { return &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)} }

func (s *session) sendPath(waypoints []geom.Pt, reported geom.Pt) {
	s.moveSeq++
	s.stats.count("move.intents")
	wp := make([]*pb.Vec2, len(waypoints))
	for i, w := range waypoints {
		wp[i] = vec(w)
	}
	s.c.send(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: s.moveSeq,
		Mode: &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: wp}}, ReportedPosition: vec(reported)}}})
	s.probe()
}

// sendDirection sends a direction intent; repeat marks the per-tick resend
// of an unchanged direction, which is not timed (only changes are).
func (s *session) sendDirection(angle uint32, reported geom.Pt, repeat bool) {
	s.moveSeq++
	s.stats.count("move.intents")
	env := &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: s.moveSeq,
		Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: angle}}, ReportedPosition: vec(reported)}}}
	if repeat {
		s.c.sendUntimed(env)
		return
	}
	s.c.send(env)
	s.probe()
}

func (s *session) sendStop(reported geom.Pt, angle uint32) {
	s.moveSeq++
	s.stats.count("move.intents")
	s.c.send(&pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: s.moveSeq,
		ReportedPosition: vec(reported), Facing: &pb.Direction{AngleMdeg: angle}}}})
	s.probe()
}

// probe sends a Heartbeat right after a move intent: the gateway answers
// at once and the answer's ack covers the intent, so the move acceptance
// latency does not wait for the next world frame (sparse when the bot is
// alone). Heartbeats only count against the total message rate.
func (s *session) probe() {
	if s.noProbe {
		return
	}
	s.c.send(&pb.Envelope{Payload: &pb.Envelope_Heartbeat{Heartbeat: &pb.Heartbeat{ClientTimeUnixMs: time.Now().UnixMilli()}}})
}

// submitSkill sends a SkillSubmit on a target and returns its cast_seq.
func (s *session) submitSkill(skill string, target uint64) uint32 {
	return s.submitSkillVia(castPathSubmit, skill, target)
}

// submitSkillVia is submitSkill that records which code path sent it.
func (s *session) submitSkillVia(path, skill string, target uint64) uint32 {
	s.castSeq++
	s.pendingCast[s.castSeq] = time.Now()
	rid := requestID()
	s.castReq[rid] = s.castSeq
	rng := int64(0)
	if skill == s.st.basicSkill {
		rng = s.st.basicRange
	}
	s.noteCast(rid, s.newCastCtx(path, skill, target, rng))
	s.c.send(&pb.Envelope{RequestId: rid, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: s.castSeq, SkillId: skill, TargetEntityId: target}}})
	return s.castSeq
}

func (s *session) requestRespawn() {
	s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{
		Choice: pb.RespawnChoice_RESPAWN_CHOICE_NEAREST_POINT}}})
}

// castLocked reports whether the bot's latest cast is still in windup or
// recovery (moving then is refused with ACTION_LOCKED).
func (s *session) castLocked(now time.Time) bool {
	if s.st.locked {
		return true
	}
	if s.lastCast == nil {
		return false
	}
	end := s.lastCastAt.Add(time.Duration(s.lastCast.GetWindupMs()+s.lastCast.GetRecoveryMs()) * time.Millisecond)
	return now.Before(end)
}

func (s *session) closeConn() {
	if s.c != nil {
		s.c.close()
	}
}
