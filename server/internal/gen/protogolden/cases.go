package protogolden

import (
	"math"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Sample credential values contain spaces and CJK characters on purpose: they
// exercise UTF-8 round-tripping and are not mistaken for real secrets by the
// public-repo guard.
const (
	samplePassword  = "口令 示例"
	sampleSession   = "会话 令牌"
	sampleTakeover  = "顶号 令牌"
	sampleTicket    = "连接 票据"
	sampleRequestID = "req-0001"
	sampleDeviceID  = "dev-0001"
	sampleBuild     = "build-2026.11"
	sampleAccountID = "acc-0001"
	sampleCharID    = "chr-0001"
	sampleName      = "云游 子"
	sampleClass     = "sword"
	samplePreset    = "default"
	sampleMap       = "w01"
	// sampleUnixMs is a realistic Unix millisecond timestamp.
	sampleUnixMs = int64(1764400000000)
	// bigUnixMs exceeds 2^53: a client parsing int64 as a JSON number loses it.
	bigUnixMs = int64(math.MaxInt64)
)

// Cases lists every golden sample.
func Cases() []Case {
	var out []Case
	out = append(out, registerCases()...)
	out = append(out, loginCases()...)
	out = append(out, emptyBodyCases()...)
	out = append(out, rosterCases()...)
	out = append(out, createCases()...)
	out = append(out, selectCases()...)
	out = append(out, takeoverCases()...)
	out = append(out, lifecycleCases()...)
	out = append(out, portalCases()...)
	out = append(out, errorReplyCases()...)
	return out
}

func registerCases() []Case {
	return []Case{
		{Name: "RegisterRequest/empty", Message: &pb.RegisterRequest{},
			Accepts: []string{`{"requestId":"","accountName":null}`},
			Rejects: []string{`{"accountName":5}`, `{"noSuchField":"x"}`}},
		{Name: "RegisterRequest/full", Message: &pb.RegisterRequest{
			RequestId: sampleRequestID, AccountName: sampleName, Password: samplePassword,
			DeviceId: sampleDeviceID, ClientBuild: sampleBuild, AgreementVersion: 1,
		}, Accepts: []string{`{"request_id":"req-0001","account_name":"云游 子","password":"口令 示例",` +
			`"device_id":"dev-0001","client_build":"build-2026.11","agreement_version":"1"}`}},
		{Name: "RegisterResponse/empty", Message: &pb.RegisterResponse{}},
		{Name: "RegisterResponse/full", Message: &pb.RegisterResponse{AccountId: sampleAccountID},
			Accepts: []string{`{"account_id":"acc-0001"}`}},
		{Name: "LoginRequest/empty", Message: &pb.LoginRequest{}},
		{Name: "LoginRequest/full", Message: &pb.LoginRequest{
			AccountName: sampleName, Password: samplePassword, DeviceId: sampleDeviceID, ClientBuild: sampleBuild,
		}},
	}
}

func loginCases() []Case {
	return []Case{
		{Name: "LoginResponse/empty", Message: &pb.LoginResponse{},
			Accepts: []string{
				`{"outcome":"LOGIN_OUTCOME_UNSPECIFIED","sessionExpiresAtUnixMs":"0","realNameCheck":0}`,
				`{"outcome":null,"sessionToken":null,"takeoverExpiresAtUnixMs":0}`,
			},
			Rejects: []string{
				`{"outcome":"NOT_A_VALUE"}`,
				`{"sessionExpiresAtUnixMs":"abc"}`,
				`{"sessionExpiresAtUnixMs":1.5}`,
				`{"outcome":true}`,
				`[]`,
			}},
		{Name: "LoginResponse/ready-verified", Message: &pb.LoginResponse{
			Outcome: pb.LoginOutcome_LOGIN_OUTCOME_READY, AccountId: sampleAccountID,
			SessionToken: sampleSession, SessionExpiresAtUnixMs: sampleUnixMs,
			RealNameCheck: pb.RealNameCheck_REAL_NAME_CHECK_VERIFIED,
		}, Accepts: []string{
			`{"outcome":1,"accountId":"acc-0001","sessionToken":"会话 令牌",` +
				`"sessionExpiresAtUnixMs":1764400000000,"realNameCheck":1}`,
			`{"outcome":"LOGIN_OUTCOME_READY","account_id":"acc-0001","session_token":"会话 令牌",` +
				`"session_expires_at_unix_ms":"1764400000000","real_name_check":"REAL_NAME_CHECK_VERIFIED"}`,
		}},
		{Name: "LoginResponse/takeover-skipped-dev", Message: &pb.LoginResponse{
			Outcome: pb.LoginOutcome_LOGIN_OUTCOME_TAKEOVER_REQUIRED, AccountId: sampleAccountID,
			TakeoverToken: sampleTakeover, TakeoverExpiresAtUnixMs: sampleUnixMs + 60000,
			RealNameCheck: pb.RealNameCheck_REAL_NAME_CHECK_SKIPPED_DEV,
		}, Accepts: []string{`{"outcome":2,"accountId":"acc-0001","takeoverToken":"顶号 令牌",` +
			`"takeoverExpiresAtUnixMs":"1764400060000","realNameCheck":2}`}},
		{Name: "LoginResponse/all-fields-big-int64", Message: &pb.LoginResponse{
			Outcome: pb.LoginOutcome_LOGIN_OUTCOME_READY, AccountId: sampleAccountID,
			SessionToken: sampleSession, SessionExpiresAtUnixMs: bigUnixMs,
			TakeoverToken: sampleTakeover, TakeoverExpiresAtUnixMs: -1,
			RealNameCheck: pb.RealNameCheck_REAL_NAME_CHECK_VERIFIED,
		}},
		// An enum number the client does not know (server is newer) is kept as a number.
		{Name: "LoginResponse/unknown-enum-number", Message: &pb.LoginResponse{Outcome: pb.LoginOutcome(77)}},
	}
}

func emptyBodyCases() []Case {
	return []Case{
		{Name: "LogoutRequest/empty", Message: &pb.LogoutRequest{}},
		{Name: "LogoutResponse/empty", Message: &pb.LogoutResponse{}},
		{Name: "ListCharactersRequest/empty", Message: &pb.ListCharactersRequest{}},
	}
}

func summary(id string, online bool, appearance *pb.CharacterAppearance) *pb.CharacterSummary {
	return &pb.CharacterSummary{
		CharacterId: id, Name: sampleName, ClassId: sampleClass, RealmNode: math.MaxUint32,
		LastMapId: sampleMap, LastLoginUnixMs: sampleUnixMs, Appearance: appearance, Online: online,
	}
}

func rosterCases() []Case {
	return []Case{
		{Name: "ListCharactersResponse/empty", Message: &pb.ListCharactersResponse{},
			Accepts: []string{`{"characters":[],"openClassIds":null,"slotCount":0}`},
			Rejects: []string{`{"characters":{}}`, `{"slotCount":-1}`, `{"slotCount":"x"}`}},
		{Name: "ListCharactersResponse/full", Message: &pb.ListCharactersResponse{
			Characters: []*pb.CharacterSummary{
				summary(sampleCharID, true, &pb.CharacterAppearance{PresetId: samplePreset}),
				// Appearance present but empty: protojson writes {} and the client must keep it.
				summary("chr-0002", false, &pb.CharacterAppearance{}),
				// Appearance absent and every other field at its zero value.
				{},
			},
			SlotCount:    4,
			OpenClassIds: []string{sampleClass, "spear"},
		}, Accepts: []string{`{"characters":[{"characterId":"chr-0001","name":"云游 子","classId":"sword",` +
			`"realmNode":"4294967295","lastMapId":"w01","lastLoginUnixMs":1764400000000,` +
			`"appearance":{"preset_id":"default"},"online":true},` +
			`{"character_id":"chr-0002","name":"云游 子","class_id":"sword","realm_node":4294967295,` +
			`"last_map_id":"w01","last_login_unix_ms":"1764400000000","appearance":{},"online":false},` +
			`{"appearance":null}],"slot_count":"4","open_class_ids":["sword","spear"]}`}},
	}
}

func createCases() []Case {
	return []Case{
		{Name: "CreateCharacterRequest/empty", Message: &pb.CreateCharacterRequest{}},
		{Name: "CreateCharacterRequest/full", Message: &pb.CreateCharacterRequest{
			RequestId: sampleRequestID, Name: sampleName, ClassId: sampleClass,
			Appearance: &pb.CharacterAppearance{PresetId: samplePreset},
		}},
		{Name: "CreateCharacterRequest/empty-appearance", Message: &pb.CreateCharacterRequest{
			Name: sampleName, Appearance: &pb.CharacterAppearance{},
		}},
		{Name: "CreateCharacterResponse/empty", Message: &pb.CreateCharacterResponse{}},
		{Name: "CreateCharacterResponse/full", Message: &pb.CreateCharacterResponse{
			Character: summary(sampleCharID, false, &pb.CharacterAppearance{PresetId: samplePreset}),
		}, Rejects: []string{`{"character":"chr-0001"}`, `{"character":{"online":"yes"}}`}},
	}
}

func selectCases() []Case {
	return []Case{
		{Name: "SelectCharacterRequest/empty", Message: &pb.SelectCharacterRequest{}},
		{Name: "SelectCharacterRequest/full", Message: &pb.SelectCharacterRequest{CharacterId: sampleCharID}},
		{Name: "SelectCharacterResponse/empty", Message: &pb.SelectCharacterResponse{}},
		{Name: "SelectCharacterResponse/full", Message: &pb.SelectCharacterResponse{
			ConnectionTicket: sampleTicket, TicketExpiresAtUnixMs: sampleUnixMs, GatewayPath: "/ws",
		}},
	}
}

func takeoverCases() []Case {
	return []Case{
		{Name: "ConfirmTakeoverRequest/empty", Message: &pb.ConfirmTakeoverRequest{},
			Accepts: []string{`{"takeoverToken":"","confirm":false}`},
			Rejects: []string{`{"confirm":"true"}`, `{"confirm":1}`}},
		{Name: "ConfirmTakeoverRequest/full", Message: &pb.ConfirmTakeoverRequest{
			TakeoverToken: sampleTakeover, Confirm: true,
		}},
		{Name: "ConfirmTakeoverResponse/empty", Message: &pb.ConfirmTakeoverResponse{}},
		{Name: "ConfirmTakeoverResponse/full", Message: &pb.ConfirmTakeoverResponse{
			SessionToken: sampleSession, SessionExpiresAtUnixMs: sampleUnixMs,
		}},
	}
}
