package main

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Verdicts of the asset suites (P2-D11). The suites gather what the dev
// host answered; these rules decide pass or fail.

// caseVerdict is a suite case's outcome and, when it failed, why.
type caseVerdict struct {
	Pass bool     `json:"pass"`
	Why  []string `json:"why,omitempty"`
}

func (v *caseVerdict) fail(format string, a ...any) { v.Why = append(v.Why, fmt.Sprintf(format, a...)) }

func (v caseVerdict) done() caseVerdict {
	v.Pass = len(v.Why) == 0
	return v
}

// assetDelta is the change one command made: wallet balance and bag item
// count (stack amounts and instances).
type assetDelta struct {
	wallet int64
	items  int64
}

// replayRecord is one TX-001 case: the same command sent Sent times at
// once, every answer to its request_id, the result query afterwards, and
// the measured against the expected change of one application.
type replayRecord struct {
	Sent    int
	Answers []*pb.AssetCommandResult
	Query   *pb.AssetResultQueryReply
	Delta   assetDelta
	Want    assetDelta
}

// sameResult compares what makes a result "the original": outcome, code,
// commit time and root event (views differ between replays).
func sameResult(a, b *pb.AssetCommandResult) bool {
	return a.GetResult() == b.GetResult() && a.GetErrorCode() == b.GetErrorCode() &&
		a.GetCommittedAtUnixMs() == b.GetCommittedAtUnixMs() && a.GetRootEventId() == b.GetRootEventId() &&
		pickupsEqual(a.GetPickups(), b.GetPickups())
}

func pickupsEqual(a, b []*pb.PickupItemResult) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !proto.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

// judgeReplay: one commit (the change equals one application), every
// answer is the original result, which succeeded, and the query finds it.
func judgeReplay(r replayRecord) caseVerdict {
	var v caseVerdict
	if r.Sent < 2 {
		v.fail("只发了 %d 次，不是重放", r.Sent)
	}
	if len(r.Answers) == 0 {
		v.fail("%d 次提交没有任何结果", r.Sent)
		return v.done()
	}
	first := r.Answers[0]
	if first.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		v.fail("第一个结果不是成功：%s %s（命令本身不成立，不能证明只生效一次）", first.GetResult(), codeName(first.GetErrorCode()))
	}
	for i, a := range r.Answers[1:] {
		if !sameResult(first, a) {
			v.fail("第 %d 个结果与原结果不同：%s %s", i+2, a.GetResult(), codeName(a.GetErrorCode()))
		}
	}
	switch {
	case r.Query.GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND:
		v.fail("查询没有找到结果：%s", r.Query.GetStatus())
	case !sameResult(first, r.Query.GetResult()):
		v.fail("查询结果与原结果不同")
	}
	if r.Delta != r.Want {
		v.fail("资产变化 钱包 %+d 物品 %+d，应为一次的 钱包 %+d 物品 %+d", r.Delta.wallet, r.Delta.items, r.Want.wallet, r.Want.items)
	}
	return v.done()
}

// raceOutcome is one bot's answer for the contested drop.
type raceOutcome struct {
	Bot  string
	Item *pb.PickupItemResult
	// Retries are the answers to the bot's retries after ASSET_PENDING
	// (each a new request_id, ISS-409), in order.
	Retries []*pb.PickupItemResult
}

// pendingLoss: the answer says the other pick was in flight.
func pendingLoss(it *pb.PickupItemResult) bool {
	return it.GetErrorCode() == pb.ErrorCode_ERROR_CODE_ASSET_PENDING && it.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS
}

// takenAnswer: the drop was taken by someone else (LOOT_ALREADY_PICKED).
func takenAnswer(it *pb.PickupItemResult) bool {
	return it.GetErrorCode() == pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED && it.GetResult() == pb.AssetResult_ASSET_RESULT_REJECTED
}

// raceLoss are the answers of a bot that lost the race: someone else took
// it, it was already gone, or the other pick was in flight.
func raceLoss(it *pb.PickupItemResult) bool {
	switch it.GetErrorCode() {
	case pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED, pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND, pb.ErrorCode_ERROR_CODE_ASSET_PENDING:
		return it.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS
	}
	return false
}

// judgeRace (ITEM-001): exactly one bot got the drop and holds it, every
// other bot lost the race (not refused for range or protection, which
// would mean there was no race). A bot told ASSET_PENDING retried with new
// request_ids until it was told LOOT_ALREADY_PICKED (ISS-409).
func judgeRace(out []raceOutcome, holders int) caseVerdict {
	var v caseVerdict
	wins := 0
	for _, o := range out {
		switch {
		case o.Item == nil:
			v.fail("%s 没有拿到拾取结果", o.Bot)
		case o.Item.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS:
			wins++
		case !raceLoss(o.Item):
			v.fail("%s 不是输在抢拾取：%s %s", o.Bot, o.Item.GetResult(), codeName(o.Item.GetErrorCode()))
		case pendingLoss(o.Item):
			judgePendingRetry(&v, o)
		}
	}
	if wins != 1 {
		v.fail("%d 人拾取成功，应为 1", wins)
	}
	if holders != 1 {
		v.fail("%d 人的背包里有这件，应为 1", holders)
	}
	return v.done()
}

// judgePendingRetry: the retries after ASSET_PENDING end on
// LOOT_ALREADY_PICKED, every earlier one still pending.
func judgePendingRetry(v *caseVerdict, o raceOutcome) {
	if len(o.Retries) == 0 {
		v.fail("%s 收到 ASSET_PENDING 后没有重试", o.Bot)
		return
	}
	for i, r := range o.Retries[:len(o.Retries)-1] {
		if !pendingLoss(r) {
			v.fail("%s 第 %d 次重试得到 %s %s，应为 ASSET_PENDING 或 LOOT_ALREADY_PICKED", o.Bot, i+1, r.GetResult(), codeName(r.GetErrorCode()))
		}
	}
	if last := o.Retries[len(o.Retries)-1]; !takenAnswer(last) {
		v.fail("%s 收到 ASSET_PENDING 后重试 %d 次，最后得到 %s %s，应为 LOOT_ALREADY_PICKED", o.Bot, len(o.Retries),
			last.GetResult(), codeName(last.GetErrorCode()))
	}
}

// reconnectRecord is one disconnect case: the queries after reconnecting,
// in order, the answer to the resend when the command never arrived, and
// whether the assets agree with the final result.
type reconnectRecord struct {
	Queries      []*pb.AssetResultQueryReply
	Resent       *pb.AssetCommandResult
	StateMatches bool
}

func terminal(r *pb.AssetCommandResult) bool {
	switch r.GetResult() {
	case pb.AssetResult_ASSET_RESULT_SUCCESS, pb.AssetResult_ASSET_RESULT_REJECTED,
		pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, pb.AssetResult_ASSET_RESULT_FAILED_FINAL:
		return true
	}
	return false
}

// finalResult is the definite result the record ends on, or nil.
func (r reconnectRecord) finalResult() *pb.AssetCommandResult {
	if len(r.Queries) == 0 {
		return nil
	}
	last := r.Queries[len(r.Queries)-1]
	switch last.GetStatus() {
	case pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND:
		if terminal(last.GetResult()) {
			return last.GetResult()
		}
	case pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND:
		if terminal(r.Resent) {
			return r.Resent
		}
	}
	return nil
}

// judgeReconnect: the queries end on a definite result (found and final,
// or never received and settled by resending the same request_id), and the
// assets agree with it.
func judgeReconnect(r reconnectRecord) caseVerdict {
	var v caseVerdict
	if len(r.Queries) == 0 {
		v.fail("重连后没有查询结果")
		return v.done()
	}
	if r.finalResult() == nil {
		last := r.Queries[len(r.Queries)-1]
		v.fail("结果悬空：最后一次查询 %s %s", last.GetStatus(), last.GetResult().GetResult())
	}
	if !r.StateMatches {
		v.fail("资产状态与结果不符")
	}
	return v.done()
}
