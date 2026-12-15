package protogolden

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Sample values of the character delete and restore flow (P2-B16).
const (
	sampleReverify = "再验 令牌"
	sampleDeleteMs = int64(1764400000000)
	samplePurgeMs  = int64(1765004800000)
)

// lifecycleCases are the samples of the delete, restore and re-verification
// messages (account.proto, P2-B16), so the web client checks its JSON against
// protojson like the other account messages.
func lifecycleCases() []Case {
	var out []Case
	out = append(out, lifecycleListCases()...)
	out = append(out, deleteViewCases()...)
	out = append(out, reverifyCases()...)
	out = append(out, deleteRestoreCases()...)
	return out
}

func pendingLifecycle() *pb.CharacterLifecycle {
	return &pb.CharacterLifecycle{
		CharacterId: sampleCharID, State: pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_PENDING_DELETE,
		PurgeAtUnixMs: samplePurgeMs, RestoreBlock: pb.RestoreBlockReason_RESTORE_BLOCK_REASON_NO_SLOT,
		DeletedAtUnixMs: sampleDeleteMs,
	}
}

func lifecycleListCases() []Case {
	return []Case{
		{Name: "ListCharacterLifecyclesRequest/empty", Message: &pb.ListCharacterLifecyclesRequest{}},
		{Name: "ListCharacterLifecyclesResponse/empty", Message: &pb.ListCharacterLifecyclesResponse{}},
		{Name: "ListCharacterLifecyclesResponse/full", Message: &pb.ListCharacterLifecyclesResponse{
			Lifecycles: []*pb.CharacterLifecycle{
				{CharacterId: "chr-0002", State: pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_ACTIVE},
				pendingLifecycle(),
			},
		}},
	}
}

func deleteViewCases() []Case {
	return []Case{
		{Name: "GetCharacterDeleteViewRequest/empty", Message: &pb.GetCharacterDeleteViewRequest{}},
		{Name: "GetCharacterDeleteViewRequest/full", Message: &pb.GetCharacterDeleteViewRequest{CharacterId: sampleCharID}},
		{Name: "GetCharacterDeleteViewResponse/empty", Message: &pb.GetCharacterDeleteViewResponse{}},
		{Name: "GetCharacterDeleteViewResponse/full", Message: &pb.GetCharacterDeleteViewResponse{
			View: &pb.CharacterDeleteView{
				CharacterId: sampleCharID, Name: sampleName, RecycleDays: 7,
				Blocks: []pb.DeleteBlockReason{
					pb.DeleteBlockReason_DELETE_BLOCK_REASON_SECT_LEADER, pb.DeleteBlockReason_DELETE_BLOCK_REASON_BOUNTY,
					pb.DeleteBlockReason_DELETE_BLOCK_REASON_VEIN_ROSTER, pb.DeleteBlockReason_DELETE_BLOCK_REASON_ONLINE,
					pb.DeleteBlockReason_DELETE_BLOCK_REASON_QUOTA,
				},
				Quota: &pb.DeleteQuota{Used: 3, Limit: 3, WindowDays: 30, NextAvailableAtUnixMs: samplePurgeMs},
				Notices: []pb.DeleteNotice{
					pb.DeleteNotice_DELETE_NOTICE_MARKET_ESCROW, pb.DeleteNotice_DELETE_NOTICE_DIVIDEND,
				},
			},
		}},
		{Name: "GetCharacterDeleteViewResponse/empty-view", Message: &pb.GetCharacterDeleteViewResponse{
			View: &pb.CharacterDeleteView{},
		}},
	}
}

func reverifyCases() []Case {
	return []Case{
		{Name: "ReverifyIdentityRequest/empty", Message: &pb.ReverifyIdentityRequest{}},
		{Name: "ReverifyIdentityRequest/full", Message: &pb.ReverifyIdentityRequest{
			RequestId: sampleRequestID, Password: samplePassword,
			Purpose:     pb.ReverifyPurpose_REVERIFY_PURPOSE_DELETE_CHARACTER,
			CharacterId: sampleCharID, DeviceId: sampleDeviceID,
		}},
		{Name: "ReverifyIdentityResponse/empty", Message: &pb.ReverifyIdentityResponse{}},
		{Name: "ReverifyIdentityResponse/full", Message: &pb.ReverifyIdentityResponse{
			ReverifyToken: sampleReverify, ExpiresAtUnixMs: sampleUnixMs,
		}},
	}
}

func deleteRestoreCases() []Case {
	return []Case{
		{Name: "DeleteCharacterRequest/empty", Message: &pb.DeleteCharacterRequest{}},
		{Name: "DeleteCharacterRequest/full", Message: &pb.DeleteCharacterRequest{
			RequestId: sampleRequestID, CharacterId: sampleCharID, ConfirmName: sampleName, ReverifyToken: sampleReverify,
		}},
		{Name: "DeleteCharacterResponse/empty", Message: &pb.DeleteCharacterResponse{}},
		{Name: "DeleteCharacterResponse/full", Message: &pb.DeleteCharacterResponse{Lifecycle: pendingLifecycle()}},
		{Name: "RestoreCharacterRequest/empty", Message: &pb.RestoreCharacterRequest{}},
		{Name: "RestoreCharacterRequest/full", Message: &pb.RestoreCharacterRequest{
			RequestId: sampleRequestID, CharacterId: sampleCharID,
		}},
		{Name: "RestoreCharacterResponse/empty", Message: &pb.RestoreCharacterResponse{}},
		{Name: "RestoreCharacterResponse/full", Message: &pb.RestoreCharacterResponse{
			Lifecycle: &pb.CharacterLifecycle{
				CharacterId: sampleCharID, State: pb.CharacterLifecycleState_CHARACTER_LIFECYCLE_STATE_ACTIVE,
			},
			Character: summary(sampleCharID, false, nil),
		}},
	}
}
