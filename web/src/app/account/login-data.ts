// 登录页用到的区服列表、公告的视图形状，以及协议到位之前的假数据（P2-B18 的字段到了再接真数据）。
import { ta } from "../../i18n/account";

export type ServerStatus = "normal" | "busy" | "maintenance" | "new";

export interface ServerEntry {
  readonly id: string;
  /** 已经过文案表的名称（协议给的是文案键，接入时用 lookupCopy 转）。 */
  readonly name: string;
  readonly status: ServerStatus;
  readonly recommended: boolean;
  /** 登录后才有：玩家在该区的角色数。 */
  readonly roleCount?: number;
}

export type ServerListView =
  | { readonly view: "loading" }
  | { readonly view: "error" }
  | { readonly view: "ready"; readonly servers: readonly ServerEntry[] };

export interface Announcement {
  readonly id: string;
  readonly title: string;
  readonly body: string;
  readonly publishedAtMs: number;
  /** 越大越靠前；大于 0 的显示“置顶”。 */
  readonly priority: number;
}

export type AnnouncementListView =
  | { readonly view: "loading" }
  | { readonly view: "error" }
  | { readonly view: "ready"; readonly items: readonly Announcement[] };

/** 默认选中：推荐且未维护 → 第一个未维护 → 第一个；没有区服为 null。 */
export function defaultServerId(servers: readonly ServerEntry[]): string | null {
  const open = servers.filter((s) => s.status !== "maintenance");
  return (open.find((s) => s.recommended) ?? open[0] ?? servers[0])?.id ?? null;
}

export function sortAnnouncements(items: readonly Announcement[]): readonly Announcement[] {
  return [...items].sort((a, b) => b.priority - a.priority || b.publishedAtMs - a.publishedAtMs);
}

const FAKE_NOW = Date.UTC(2026, 11, 1, 4);
const DAY = 86_400_000;

/** 假区服：P2 只有一个正式区服，另两个只用来看列表与状态样式。 */
export function fakeServers(): ServerListView {
  return {
    view: "ready",
    servers: [
      { id: "s1", name: ta("loc.ui.login.fake.server_1"), status: "normal", recommended: true },
      { id: "s2", name: ta("loc.ui.login.fake.server_2"), status: "maintenance", recommended: false },
      { id: "s3", name: ta("loc.ui.login.fake.server_3"), status: "new", recommended: false },
    ],
  };
}

export function fakeAnnouncements(): AnnouncementListView {
  return {
    view: "ready",
    items: [
      { id: "n1", title: ta("loc.ui.login.fake.notice_1_title"), body: ta("loc.ui.login.fake.notice_1_body"), publishedAtMs: FAKE_NOW - 3 * DAY, priority: 2 },
      { id: "n2", title: ta("loc.ui.login.fake.notice_2_title"), body: ta("loc.ui.login.fake.notice_2_body"), publishedAtMs: FAKE_NOW - DAY, priority: 0 },
      { id: "n3", title: ta("loc.ui.login.fake.notice_3_title"), body: ta("loc.ui.login.fake.notice_3_body"), publishedAtMs: FAKE_NOW - 5 * DAY, priority: 0 },
    ],
  };
}

/** 假的协议版本号；协议到位后由服务端给。 */
export const FAKE_AGREEMENT_VERSION = "1.0";
