package main

import (
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Unit tests of the asset suites' verdicts (P2-D11): the suites run against
// the dev host, their pass/fail rules are judged here without a server.

func ok(rid string) *pb.AssetCommandResult {
	return &pb.AssetCommandResult{RequestId: rid, Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: 5, RootEventId: "ev"}
}

func found(r *pb.AssetCommandResult) *pb.AssetResultQueryReply {
	return &pb.AssetResultQueryReply{RequestId: r.GetRequestId(), Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND, Result: r}
}

// TX-001: one commit, every replay gets the original result.
func TestJudgeReplay(t *testing.T) {
	want := assetDelta{wallet: -10, items: 1}
	good := replayRecord{Sent: 100, Answers: []*pb.AssetCommandResult{ok("r"), ok("r"), ok("r")}, Query: found(ok("r")), Delta: want, Want: want}
	if v := judgeReplay(good); !v.Pass {
		t.Fatalf("good replay failed: %v", v.Why)
	}
	cases := map[string]func(r *replayRecord){
		"applied twice": func(r *replayRecord) { r.Delta = assetDelta{wallet: -20, items: 2} },
		"no answer":     func(r *replayRecord) { r.Answers = nil },
		"answers differ": func(r *replayRecord) {
			r.Answers = append(r.Answers, &pb.AssetCommandResult{RequestId: "r", Result: pb.AssetResult_ASSET_RESULT_REJECTED})
		},
		"other commit": func(r *replayRecord) { x := ok("r"); x.RootEventId = "ev2"; r.Answers = append(r.Answers, x) },
		"first refused": func(r *replayRecord) {
			r.Answers = []*pb.AssetCommandResult{{RequestId: "r", Result: pb.AssetResult_ASSET_RESULT_REJECTED}}
		},
		"query not found": func(r *replayRecord) {
			r.Query = &pb.AssetResultQueryReply{Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND}
		},
		"query differs":    func(r *replayRecord) { x := ok("r"); x.CommittedAtUnixMs = 9; r.Query = found(x) },
		"nothing replayed": func(r *replayRecord) { r.Sent = 1 },
	}
	for name, mutate := range cases {
		r := good
		r.Answers = append([]*pb.AssetCommandResult(nil), good.Answers...)
		mutate(&r)
		if v := judgeReplay(r); v.Pass || len(v.Why) == 0 {
			t.Errorf("%s: passed", name)
		}
	}
}

func pick(code pb.ErrorCode) *pb.PickupItemResult {
	r := pb.AssetResult_ASSET_RESULT_REJECTED
	if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		r = pb.AssetResult_ASSET_RESULT_SUCCESS
	}
	return &pb.PickupItemResult{DropId: "d", Result: r, ErrorCode: code}
}

// ITEM-001: one legal owner.
func TestJudgeRace(t *testing.T) {
	won := pick(pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	taken := pick(pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED)
	if v := judgeRace([]raceOutcome{{Bot: "a", Item: won}, {Bot: "b", Item: taken}}, 1); !v.Pass {
		t.Fatalf("clean race failed: %v", v.Why)
	}
	pending := &pb.PickupItemResult{DropId: "d", Result: pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_PENDING}
	// ISS-409: a loser that saw the pick in flight retries (new request_id,
	// bounded backoff) until it is told the drop was taken.
	retried := raceOutcome{Bot: "a", Item: pending, Retries: []*pb.PickupItemResult{pending, taken}}
	if v := judgeRace([]raceOutcome{retried, {Bot: "b", Item: won}}, 1); !v.Pass {
		t.Fatalf("loser saw the pick in flight, retried until taken: %v", v.Why)
	}
	bad := map[string]struct {
		out     []raceOutcome
		holders int
	}{
		"pending, no retry": {[]raceOutcome{{Bot: "a", Item: pending}, {Bot: "b", Item: won}}, 1},
		"pending, retries end pending": {[]raceOutcome{{Bot: "a", Item: pending, Retries: []*pb.PickupItemResult{pending, pending}},
			{Bot: "b", Item: won}}, 1},
		"pending, retry not taken": {[]raceOutcome{{Bot: "a", Item: pending,
			Retries: []*pb.PickupItemResult{pick(pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND)}}, {Bot: "b", Item: won}}, 1},
		"pending, retry won": {[]raceOutcome{{Bot: "a", Item: pending, Retries: []*pb.PickupItemResult{won}},
			{Bot: "b", Item: won}}, 1},
		"both won":       {[]raceOutcome{{Bot: "a", Item: won}, {Bot: "b", Item: won}}, 2},
		"nobody won":     {[]raceOutcome{{Bot: "a", Item: taken}, {Bot: "b", Item: taken}}, 0},
		"two holders":    {[]raceOutcome{{Bot: "a", Item: won}, {Bot: "b", Item: taken}}, 2},
		"not a race":     {[]raceOutcome{{Bot: "a", Item: won}, {Bot: "b", Item: pick(pb.ErrorCode_ERROR_CODE_LOOT_OUT_OF_RANGE)}}, 1},
		"answer missing": {[]raceOutcome{{Bot: "a", Item: won}, {Bot: "b"}}, 1},
	}
	for name, c := range bad {
		if v := judgeRace(c.out, c.holders); v.Pass {
			t.Errorf("%s: passed", name)
		}
	}
}

// ISS-409: the loser's retries back off, doubling up to a cap, and stop
// after a bounded number of tries.
func TestRaceRetryBackoff(t *testing.T) {
	prev := time.Duration(0)
	for i := range raceRetries {
		d := raceBackoff(i)
		if d < prev || d <= 0 || d > raceRetryMax {
			t.Errorf("retry %d waits %v (previous %v, cap %v)", i, d, prev, raceRetryMax)
		}
		prev = d
	}
	if raceBackoff(0) != raceRetryBase || raceBackoff(60) != raceRetryMax {
		t.Errorf("backoff %v .. %v, want %v .. %v", raceBackoff(0), raceBackoff(60), raceRetryBase, raceRetryMax)
	}
	if raceRetries < 1 || raceRetries > 20 {
		t.Errorf("retries %d not bounded", raceRetries)
	}
}

// After a drop right after the send, the query settles on a definite result.
func TestJudgeReconnect(t *testing.T) {
	inProgress := &pb.AssetResultQueryReply{Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS}
	notFound := &pb.AssetResultQueryReply{Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND}
	rejected := &pb.AssetCommandResult{RequestId: "r", Result: pb.AssetResult_ASSET_RESULT_REJECTED, ErrorCode: pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT}
	unknown := &pb.AssetCommandResult{RequestId: "r", Result: pb.AssetResult_ASSET_RESULT_UNKNOWN}
	good := []reconnectRecord{
		{Queries: []*pb.AssetResultQueryReply{inProgress, found(ok("r"))}, StateMatches: true},
		{Queries: []*pb.AssetResultQueryReply{found(rejected)}, StateMatches: true},
		{Queries: []*pb.AssetResultQueryReply{notFound}, Resent: ok("r"), StateMatches: true},
	}
	for i, r := range good {
		if v := judgeReconnect(r); !v.Pass {
			t.Errorf("good %d failed: %v", i, v.Why)
		}
	}
	bad := map[string]reconnectRecord{
		"dangling":             {Queries: []*pb.AssetResultQueryReply{inProgress, inProgress}, StateMatches: true},
		"unknown is final":     {Queries: []*pb.AssetResultQueryReply{found(unknown)}, StateMatches: true},
		"never queried":        {StateMatches: true},
		"not found, no resend": {Queries: []*pb.AssetResultQueryReply{notFound}, StateMatches: true},
		"state differs":        {Queries: []*pb.AssetResultQueryReply{found(ok("r"))}},
	}
	for name, r := range bad {
		v := judgeReconnect(r)
		if v.Pass {
			t.Errorf("%s: passed", name)
		}
		if strings.Join(v.Why, "") == "" {
			t.Errorf("%s: no reason", name)
		}
	}
}

// The sale case takes any sellable bag piece, whatever its quality, and
// never a starter, test-marked or equipped one.
func TestSaleItemAnyQuality(t *testing.T) {
	piece := func(id, q string, src pb.SourceClass, loc pb.ItemLocation) *pb.ItemInstanceView {
		return &pb.ItemInstanceView{InstanceId: id, QualityId: q, ItemClass: pb.ItemClass_ITEM_CLASS_EQUIPMENT, SourceClass: src, Location: loc}
	}
	bag, nat := pb.ItemLocation_ITEM_LOCATION_BAG, pb.SourceClass_SOURCE_CLASS_NATURAL
	a := &actor{c: &ch1State{items: map[string]*pb.ItemInstanceView{
		"a": piece("a", "fan", pb.SourceClass_SOURCE_CLASS_STARTER, bag),
		"b": piece("b", "fan", nat, pb.ItemLocation_ITEM_LOCATION_EQUIPPED),
		"c": piece("c", "liang", nat, bag),
	}}}
	if got := saleItem(a); len(got) != 1 || got[0].id != "c" {
		t.Fatalf("sale %v", got)
	}
	delete(a.c.items, "c")
	if got := saleItem(a); got != nil {
		t.Fatalf("nothing sellable, got %v", got)
	}
}
