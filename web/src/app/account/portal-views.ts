// P2-B18：登录页区服列表与公告栏的视图映射（纯函数）。服务端给文案键或原文，这里只查表、不改顺序。
import type { ListAnnouncementsResponse, ListServersResponse } from "../../gen/shj/v1/account_pb";
import { ServerStatus as Status } from "../../protocol/account-json";
import type { Announcement, AnnouncementListView, ServerListView, ServerStatus } from "./login-data";

export interface PortalCopy {
  has(key: string): boolean;
  lookup(key: string): string;
}

function statusOf(s: number): ServerStatus {
  if (s === Status.BUSY) return "busy";
  if (s === Status.MAINTENANCE) return "maintenance";
  if (s === Status.NEW) return "new";
  return "normal";
}

/** 区服名查文案表，缺文案时显示区服 ID（不显示键名）；角色数只在服务端带了（登录后）时给。 */
export function toServerList(res: ListServersResponse, copy: PortalCopy): ServerListView {
  return {
    view: "ready",
    servers: res.servers.map((s) => ({
      id: s.serverId,
      name: copy.has(s.nameKey) ? copy.lookup(s.nameKey) : s.serverId,
      status: statusOf(s.status),
      recommended: s.recommended,
      ...(res.characterCountsIncluded ? { roleCount: s.characterCount } : {}),
    })),
  };
}

/** 配置公告给文案键、GM 公告给原文（按纯文本显示）；配置公告缺文案、或已过期（expires_at 非 0 且不晚于现在）的不显示。 */
export function toAnnouncementList(res: ListAnnouncementsResponse, copy: PortalCopy, nowMs: number): AnnouncementListView {
  const items: Announcement[] = [];
  for (const a of res.announcements) {
    const expires = Number(a.expiresAtUnixMs);
    if (expires > 0 && expires <= nowMs) continue;
    const text = textOf(a.titleKey, a.title, a.bodyKey, a.body, copy);
    if (text === null) continue;
    items.push({ id: a.announcementId, ...text, publishedAtMs: Number(a.publishedAtUnixMs), priority: a.priority });
  }
  return { view: "ready", items };
}

function textOf(titleKey: string, title: string, bodyKey: string, body: string, copy: PortalCopy): { readonly title: string; readonly body: string } | null {
  if (titleKey === "" && bodyKey === "") return title === "" && body === "" ? null : { title, body };
  if (!copy.has(titleKey) || (bodyKey !== "" && !copy.has(bodyKey))) return null;
  return { title: copy.lookup(titleKey), body: bodyKey === "" ? "" : copy.lookup(bodyKey) };
}
