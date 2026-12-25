// 账号接口（AccountService，HTTP + JSON）消息的字段表（DEC-2026-118①）。
// 只用 import type 引生成类型，不把 protobuf 运行时带进登录前的分包。
// 字段表与 proto/shj/v1/account.proto、errors.proto 的对照由 account-json.test.ts 读金样例检查。
import type {
  Announcement,
  ListAnnouncementsRequest,
  ListAnnouncementsResponse,
  ListServersRequest,
  ListServersResponse,
  ServerSummary,
  ServerStatus as PbServerStatus,
  GetRegistrationAgreementRequest,
  GetRegistrationAgreementResponse,
  CharacterAppearance,
  CharacterSummary,
  ConfirmTakeoverRequest,
  ConfirmTakeoverResponse,
  CreateCharacterRequest,
  CreateCharacterResponse,
  ListCharactersRequest,
  ListCharactersResponse,
  LoginRequest,
  LoginResponse,
  LogoutRequest,
  LogoutResponse,
  RegisterRequest,
  RegisterResponse,
  SelectCharacterRequest,
  SelectCharacterResponse,
} from "../gen/shj/v1/account_pb";
import type { ErrorReply } from "../gen/shj/v1/errors_pb";
import {
  ERROR_CODE_PREFIX,
  ErrorCode,
  LOGIN_OUTCOME_PREFIX,
  LoginOutcome,
  REAL_NAME_CHECK_PREFIX,
  RealNameCheck,
} from "./enums";
import type { EnumKind, MessageSpec } from "./json-codec";

const ERROR_CODE: EnumKind = { prefix: ERROR_CODE_PREFIX, values: ErrorCode };
const LOGIN_OUTCOME: EnumKind = { prefix: LOGIN_OUTCOME_PREFIX, values: LoginOutcome };
const REAL_NAME_CHECK: EnumKind = { prefix: REAL_NAME_CHECK_PREFIX, values: RealNameCheck };

const T = "shj.v1.";

export const RegisterRequestSpec: MessageSpec<RegisterRequest> = {
  typeName: `${T}RegisterRequest`,
  fields: [["request_id", "string"], ["account_name", "string"], ["password", "string"], ["device_id", "string"], ["client_build", "string"], ["agreement_version", "uint32"]],
};

export const RegisterResponseSpec: MessageSpec<RegisterResponse> = {
  typeName: `${T}RegisterResponse`,
  fields: [["account_id", "string"]],
};

/** P2-B18 区服状态（自己维护的枚举表，同 lifecycle-json 的做法，不进 enums.ts）。 */
export const ServerStatus: {
  readonly UNSPECIFIED: PbServerStatus.UNSPECIFIED;
  readonly NORMAL: PbServerStatus.NORMAL;
  readonly BUSY: PbServerStatus.BUSY;
  readonly MAINTENANCE: PbServerStatus.MAINTENANCE;
  readonly NEW: PbServerStatus.NEW;
} = { UNSPECIFIED: 0, NORMAL: 1, BUSY: 2, MAINTENANCE: 3, NEW: 4 };

const SERVER_STATUS: EnumKind = { prefix: "SERVER_STATUS_", values: ServerStatus };

/** P2-B18：区服列表（登录前可调；带有效会话时当前区服带角色数）。内嵌消息，经外层样例覆盖。 */
export const ServerSummarySpec: MessageSpec<ServerSummary> = {
  typeName: `${T}ServerSummary`,
  fields: [["server_id", "string"], ["name_key", "string"], ["status", SERVER_STATUS], ["recommended", "bool"], ["character_count", "uint32"]],
};

export const ListServersRequestSpec: MessageSpec<ListServersRequest> = { typeName: `${T}ListServersRequest`, fields: [] };

export const ListServersResponseSpec: MessageSpec<ListServersResponse> = {
  typeName: `${T}ListServersResponse`,
  fields: [["servers", ServerSummarySpec, true], ["character_counts_included", "bool"]],
};

/** P2-B18：公告（配置公告用文案键，GM 公告是纯文本）。内嵌消息，经外层样例覆盖。 */
export const AnnouncementSpec: MessageSpec<Announcement> = {
  typeName: `${T}Announcement`,
  fields: [
    ["announcement_id", "string"],
    ["title_key", "string"],
    ["title", "string"],
    ["body_key", "string"],
    ["body", "string"],
    ["published_at_unix_ms", "int64"],
    ["priority", "int32"],
    ["expires_at_unix_ms", "int64"],
  ],
};

export const ListAnnouncementsRequestSpec: MessageSpec<ListAnnouncementsRequest> = { typeName: `${T}ListAnnouncementsRequest`, fields: [] };

export const ListAnnouncementsResponseSpec: MessageSpec<ListAnnouncementsResponse> = {
  typeName: `${T}ListAnnouncementsResponse`,
  fields: [["announcements", AnnouncementSpec, true]],
};

/** P2-B18：注册页打开时取当前协议版本与正文文案键（登录前可调）。 */
export const GetRegistrationAgreementRequestSpec: MessageSpec<GetRegistrationAgreementRequest> = {
  typeName: `${T}GetRegistrationAgreementRequest`,
  fields: [],
};

export const GetRegistrationAgreementResponseSpec: MessageSpec<GetRegistrationAgreementResponse> = {
  typeName: `${T}GetRegistrationAgreementResponse`,
  fields: [["agreement_version", "uint32"], ["document_key", "string"]],
};

export const LoginRequestSpec: MessageSpec<LoginRequest> = {
  typeName: `${T}LoginRequest`,
  fields: [["account_name", "string"], ["password", "string"], ["device_id", "string"], ["client_build", "string"]],
};

export const LoginResponseSpec: MessageSpec<LoginResponse> = {
  typeName: `${T}LoginResponse`,
  fields: [
    ["outcome", LOGIN_OUTCOME],
    ["account_id", "string"],
    ["session_token", "string"],
    ["session_expires_at_unix_ms", "int64"],
    ["takeover_token", "string"],
    ["takeover_expires_at_unix_ms", "int64"],
    ["real_name_check", REAL_NAME_CHECK],
  ],
};

export const LogoutRequestSpec: MessageSpec<LogoutRequest> = { typeName: `${T}LogoutRequest`, fields: [] };
export const LogoutResponseSpec: MessageSpec<LogoutResponse> = { typeName: `${T}LogoutResponse`, fields: [] };
export const ListCharactersRequestSpec: MessageSpec<ListCharactersRequest> = { typeName: `${T}ListCharactersRequest`, fields: [] };

export const CharacterAppearanceSpec: MessageSpec<CharacterAppearance> = {
  typeName: `${T}CharacterAppearance`,
  fields: [["preset_id", "string"]],
};

export const CharacterSummarySpec: MessageSpec<CharacterSummary> = {
  typeName: `${T}CharacterSummary`,
  fields: [
    ["character_id", "string"],
    ["name", "string"],
    ["class_id", "string"],
    ["realm_node", "uint32"],
    ["last_map_id", "string"],
    ["last_login_unix_ms", "int64"],
    ["appearance", CharacterAppearanceSpec],
    ["online", "bool"],
  ],
};

export const ListCharactersResponseSpec: MessageSpec<ListCharactersResponse> = {
  typeName: `${T}ListCharactersResponse`,
  fields: [["characters", CharacterSummarySpec, true], ["slot_count", "uint32"], ["open_class_ids", "string", true]],
};

export const CreateCharacterRequestSpec: MessageSpec<CreateCharacterRequest> = {
  typeName: `${T}CreateCharacterRequest`,
  fields: [["request_id", "string"], ["name", "string"], ["class_id", "string"], ["appearance", CharacterAppearanceSpec]],
};

export const CreateCharacterResponseSpec: MessageSpec<CreateCharacterResponse> = {
  typeName: `${T}CreateCharacterResponse`,
  fields: [["character", CharacterSummarySpec]],
};

export const SelectCharacterRequestSpec: MessageSpec<SelectCharacterRequest> = {
  typeName: `${T}SelectCharacterRequest`,
  fields: [["character_id", "string"]],
};

export const SelectCharacterResponseSpec: MessageSpec<SelectCharacterResponse> = {
  typeName: `${T}SelectCharacterResponse`,
  fields: [["connection_ticket", "string"], ["ticket_expires_at_unix_ms", "int64"], ["gateway_path", "string"]],
};

export const ConfirmTakeoverRequestSpec: MessageSpec<ConfirmTakeoverRequest> = {
  typeName: `${T}ConfirmTakeoverRequest`,
  fields: [["takeover_token", "string"], ["confirm", "bool"]],
};

export const ConfirmTakeoverResponseSpec: MessageSpec<ConfirmTakeoverResponse> = {
  typeName: `${T}ConfirmTakeoverResponse`,
  fields: [["session_token", "string"], ["session_expires_at_unix_ms", "int64"]],
};

export const ErrorReplySpec: MessageSpec<ErrorReply> = {
  typeName: `${T}ErrorReply`,
  fields: [["code", ERROR_CODE], ["detail", "string"], ["field_paths", "string", true]],
};

/** 金样例对照测试用：全部账号消息的字段表。 */
export const ACCOUNT_SPECS: readonly MessageSpec<unknown>[] = [
  RegisterRequestSpec,
  RegisterResponseSpec,
  GetRegistrationAgreementRequestSpec,
  GetRegistrationAgreementResponseSpec,
  ListServersRequestSpec,
  ListServersResponseSpec,
  ListAnnouncementsRequestSpec,
  ListAnnouncementsResponseSpec,
  LoginRequestSpec,
  LoginResponseSpec,
  LogoutRequestSpec,
  LogoutResponseSpec,
  ListCharactersRequestSpec,
  ListCharactersResponseSpec,
  CreateCharacterRequestSpec,
  CreateCharacterResponseSpec,
  SelectCharacterRequestSpec,
  SelectCharacterResponseSpec,
  ConfirmTakeoverRequestSpec,
  ConfirmTakeoverResponseSpec,
  ErrorReplySpec,
];
