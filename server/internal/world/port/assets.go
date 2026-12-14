package port

import pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"

// AssetRequest is one asset request a map loop hands to the asset kernel
// (P2-S04 资产命令流, P2-B04; 05_technology/02 §1.1). Exactly one of
// Command, Query and View is set. The loop has already checked the world
// state preconditions, marked the command's targets pending and reserved
// its debits; the kernel runs one database transaction per command outside
// the loop and never touches world memory.
type AssetRequest struct {
	Character CharacterID
	RequestID string
	// Tick and ReceivedUnixMs: the server tick that accepted the request and
	// when the gateway received it (logs, NFR-OBS-006; never gameplay).
	Tick           uint64
	ReceivedUnixMs int64

	Command *pb.AssetCommand
	Query   *pb.AssetResultQuery
	View    *pb.AssetViewRequest

	// Reserved are the amounts the character's other in-flight commands
	// hold, by currency ID (§1.1 reserved_amount): a debit checks
	// balance − Reserved ≥ its amount inside its transaction.
	Reserved map[string]int64
	// Refused is the code the loop rejected Command with (world precheck, a
	// target held by another pending command): the kernel stores the
	// rejection, or answers the result the request already has, so a resend
	// gets the same answer (05_technology/02 §2).
	Refused pb.ErrorCode
	// NPC is the configured npc_id of the NPC Command names
	// (npc_entity_id), resolved by the loop (ISS-306⑤); empty when it names
	// none. Business events report it; the kernel's rules never read it.
	NPC string
}

// AssetReply is the kernel's answer to one AssetRequest: Result for a
// command (any of the five results), QueryReply for a query, View (or Err)
// for a view load.
type AssetReply struct {
	Result     *pb.AssetCommandResult
	QueryReply *pb.AssetResultQueryReply
	View       *pb.AssetViewSync
	Err        error
}

// AssetKernel is the B line's asset kernel as the map loops use it
// (P2-S04: "提交资产命令", "加载与刷新只读视图"). The world declares it; the
// asset commit pool implements it (wired in cmd/shj-gameserver).
//
// Both methods return at once and never block the loop: done runs exactly
// once, on a kernel goroutine, with the reply; the loop takes the reply back
// on its own goroutine. A full commit queue is an *Error with WORLD_BUSY and
// done is then never called.
type AssetKernel interface {
	// SubmitAsset runs a command (one transaction, the character's commands
	// committed in submission order) or answers a result query.
	SubmitAsset(req AssetRequest, done func(AssetReply)) error
	// LoadAssetView reads the character's read-only asset view from the
	// database (entering a map, reconnecting, a refresh notice): the loop
	// never takes another loop's memory as a view (§1.1 failure 5).
	LoadAssetView(req AssetRequest, done func(AssetReply)) error
}
