// 角色删除与恢复（P2-B16）消息的字段表与枚举表。
// 金样例（proto/shj/v1/testdata/account_golden.json）里还没有这几条消息与枚举，所以不进 ACCOUNT_SPECS 与 enums.ts
// （两处都按金样例逐条对照）；对照改用 protobuf 运行时（lifecycle-json.test.ts）。金样例补上后并入那两处。
import type {
  CharacterDeleteView,
  CharacterLifecycle,
  DeleteCharacterRequest,
  DeleteCharacterResponse,
  DeleteQuota,
  GetCharacterDeleteViewRequest,
  GetCharacterDeleteViewResponse,
  ListCharacterLifecyclesRequest,
  ListCharacterLifecyclesResponse,
  CharacterLifecycleState as PbCharacterLifecycleState,
  DeleteBlockReason as PbDeleteBlockReason,
  DeleteNotice as PbDeleteNotice,
  RestoreBlockReason as PbRestoreBlockReason,
  ReverifyPurpose as PbReverifyPurpose,
  RestoreCharacterRequest,
  RestoreCharacterResponse,
  ReverifyIdentityRequest,
  ReverifyIdentityResponse,
} from "../gen/shj/v1/account_pb";
import { CharacterSummarySpec } from "./account-json";
import type { EnumKind, MessageSpec } from "./json-codec";

export const CharacterLifecycleState: {
  readonly UNSPECIFIED: PbCharacterLifecycleState.UNSPECIFIED;
  readonly ACTIVE: PbCharacterLifecycleState.ACTIVE;
  readonly PENDING_DELETE: PbCharacterLifecycleState.PENDING_DELETE;
} = { UNSPECIFIED: 0, ACTIVE: 1, PENDING_DELETE: 2 };

export const RestoreBlockReason: {
  readonly UNSPECIFIED: PbRestoreBlockReason.UNSPECIFIED;
  readonly NO_SLOT: PbRestoreBlockReason.NO_SLOT;
} = { UNSPECIFIED: 0, NO_SLOT: 1 };

export const DeleteBlockReason: {
  readonly UNSPECIFIED: PbDeleteBlockReason.UNSPECIFIED;
  readonly SECT_LEADER: PbDeleteBlockReason.SECT_LEADER;
  readonly BOUNTY: PbDeleteBlockReason.BOUNTY;
  readonly VEIN_ROSTER: PbDeleteBlockReason.VEIN_ROSTER;
  readonly ONLINE: PbDeleteBlockReason.ONLINE;
  readonly QUOTA: PbDeleteBlockReason.QUOTA;
} = { UNSPECIFIED: 0, SECT_LEADER: 1, BOUNTY: 2, VEIN_ROSTER: 3, ONLINE: 4, QUOTA: 5 };

export const DeleteNotice: {
  readonly UNSPECIFIED: PbDeleteNotice.UNSPECIFIED;
  readonly MARKET_ESCROW: PbDeleteNotice.MARKET_ESCROW;
  readonly DIVIDEND: PbDeleteNotice.DIVIDEND;
} = { UNSPECIFIED: 0, MARKET_ESCROW: 1, DIVIDEND: 2 };

export const ReverifyPurpose: {
  readonly UNSPECIFIED: PbReverifyPurpose.UNSPECIFIED;
  readonly DELETE_CHARACTER: PbReverifyPurpose.DELETE_CHARACTER;
} = { UNSPECIFIED: 0, DELETE_CHARACTER: 1 };

const kind = (prefix: string, values: Readonly<Record<string, number>>): EnumKind => ({ prefix, values });
const LIFECYCLE_STATE = kind("CHARACTER_LIFECYCLE_STATE_", CharacterLifecycleState);
const RESTORE_BLOCK = kind("RESTORE_BLOCK_REASON_", RestoreBlockReason);
const DELETE_BLOCK = kind("DELETE_BLOCK_REASON_", DeleteBlockReason);
const DELETE_NOTICE = kind("DELETE_NOTICE_", DeleteNotice);
const REVERIFY_PURPOSE = kind("REVERIFY_PURPOSE_", ReverifyPurpose);

const T = "shj.v1.";

export const CharacterLifecycleSpec: MessageSpec<CharacterLifecycle> = {
  typeName: `${T}CharacterLifecycle`,
  fields: [
    ["character_id", "string"],
    ["state", LIFECYCLE_STATE],
    ["purge_at_unix_ms", "int64"],
    ["restore_block", RESTORE_BLOCK],
    ["deleted_at_unix_ms", "int64"],
  ],
};

export const ListCharacterLifecyclesRequestSpec: MessageSpec<ListCharacterLifecyclesRequest> = {
  typeName: `${T}ListCharacterLifecyclesRequest`,
  fields: [],
};

export const ListCharacterLifecyclesResponseSpec: MessageSpec<ListCharacterLifecyclesResponse> = {
  typeName: `${T}ListCharacterLifecyclesResponse`,
  fields: [["lifecycles", CharacterLifecycleSpec, true]],
};

export const GetCharacterDeleteViewRequestSpec: MessageSpec<GetCharacterDeleteViewRequest> = {
  typeName: `${T}GetCharacterDeleteViewRequest`,
  fields: [["character_id", "string"]],
};

export const DeleteQuotaSpec: MessageSpec<DeleteQuota> = {
  typeName: `${T}DeleteQuota`,
  fields: [["used", "uint32"], ["limit", "uint32"], ["window_days", "uint32"], ["next_available_at_unix_ms", "int64"]],
};

export const CharacterDeleteViewSpec: MessageSpec<CharacterDeleteView> = {
  typeName: `${T}CharacterDeleteView`,
  fields: [
    ["character_id", "string"],
    ["name", "string"],
    ["recycle_days", "uint32"],
    ["blocks", DELETE_BLOCK, true],
    ["quota", DeleteQuotaSpec],
    ["notices", DELETE_NOTICE, true],
  ],
};

export const GetCharacterDeleteViewResponseSpec: MessageSpec<GetCharacterDeleteViewResponse> = {
  typeName: `${T}GetCharacterDeleteViewResponse`,
  fields: [["view", CharacterDeleteViewSpec]],
};

export const ReverifyIdentityRequestSpec: MessageSpec<ReverifyIdentityRequest> = {
  typeName: `${T}ReverifyIdentityRequest`,
  fields: [["request_id", "string"], ["password", "string"], ["purpose", REVERIFY_PURPOSE], ["character_id", "string"], ["device_id", "string"]],
};

export const ReverifyIdentityResponseSpec: MessageSpec<ReverifyIdentityResponse> = {
  typeName: `${T}ReverifyIdentityResponse`,
  fields: [["reverify_token", "string"], ["expires_at_unix_ms", "int64"]],
};

export const DeleteCharacterRequestSpec: MessageSpec<DeleteCharacterRequest> = {
  typeName: `${T}DeleteCharacterRequest`,
  fields: [["request_id", "string"], ["character_id", "string"], ["confirm_name", "string"], ["reverify_token", "string"]],
};

export const DeleteCharacterResponseSpec: MessageSpec<DeleteCharacterResponse> = {
  typeName: `${T}DeleteCharacterResponse`,
  fields: [["lifecycle", CharacterLifecycleSpec]],
};

export const RestoreCharacterRequestSpec: MessageSpec<RestoreCharacterRequest> = {
  typeName: `${T}RestoreCharacterRequest`,
  fields: [["request_id", "string"], ["character_id", "string"]],
};

export const RestoreCharacterResponseSpec: MessageSpec<RestoreCharacterResponse> = {
  typeName: `${T}RestoreCharacterResponse`,
  fields: [["lifecycle", CharacterLifecycleSpec], ["character", CharacterSummarySpec]],
};

/** 对照测试用：删除与恢复消息的字段表（含子消息）。 */
export const LIFECYCLE_SPECS: readonly MessageSpec<unknown>[] = [
  ListCharacterLifecyclesRequestSpec,
  ListCharacterLifecyclesResponseSpec,
  CharacterLifecycleSpec,
  GetCharacterDeleteViewRequestSpec,
  GetCharacterDeleteViewResponseSpec,
  CharacterDeleteViewSpec,
  DeleteQuotaSpec,
  ReverifyIdentityRequestSpec,
  ReverifyIdentityResponseSpec,
  DeleteCharacterRequestSpec,
  DeleteCharacterResponseSpec,
  RestoreCharacterRequestSpec,
  RestoreCharacterResponseSpec,
];
