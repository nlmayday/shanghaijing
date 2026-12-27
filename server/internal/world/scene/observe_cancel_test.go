package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ISS-367⑤ (总指挥 2026-12-28): RecallCancel (Esc) cancels a hold-to-observe
// as it cancels a recall channel: the hold ends with ChannelInterrupted
// {OBSERVE, CANCEL}, no MECHANIC fact goes out and nothing is kept (a new
// hold starts from zero). Without a channel the cancel is still
// RECALL_NOT_CHANNELING. The recall channel's own cancel is
// TestRecallInterruptions/escape.
func TestRecallCancelEndsObservation(t *testing.T) {
	o := newObsRig(t)
	st := o.start(t)
	o.tick()
	o.tick(recallCancel("esc"))
	s := seeChannels(o.fr.takeFor("c9"))
	if len(s.interrupted) != 1 || s.interrupted[0].Kind != pb.ChannelKind_CHANNEL_KIND_OBSERVE ||
		s.interrupted[0].Reason != pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CANCEL ||
		s.interrupted[0].ChannelId != st.ChannelId || s.errs["esc"] != 0 {
		t.Fatalf("interrupted %v errs %v, want the hold cancelled", s.interrupted, s.errs)
	}
	if o.pl.Channel.Active() {
		t.Fatal("hold still on after the cancel")
	}
	for o.at() < num.Millis(st.EndsAtUnixMs)+1_000 {
		o.tick()
	}
	if len(o.facts) != 0 {
		t.Fatalf("a cancelled hold handed out %+v", o.facts)
	}
	o.fr.take()
	o.tick(observeReq("ob2", uint64(o.dummy.ID)))
	if s := seeChannels(o.fr.takeFor("c9")); len(s.started) != 1 ||
		s.started[0].EndsAtUnixMs-s.started[0].StartedAtUnixMs != int64(obsHold) {
		t.Fatalf("restart after cancel %v (errs %v)", s.started, s.errs)
	}
}

func TestRecallCancelWithoutChannelStillRefused(t *testing.T) {
	o := newObsRig(t)
	o.fr.take()
	o.tick(recallCancel("nothing"))
	if s := seeChannels(o.fr.takeFor("c9")); s.errs["nothing"] != pb.ErrorCode_ERROR_CODE_RECALL_NOT_CHANNELING ||
		len(s.interrupted) != 0 {
		t.Fatalf("errs %v interrupted %v", s.errs, s.interrupted)
	}
}
