// P2-B18：登录页区服列表与公告栏由服务端视图映射（ListServers、ListAnnouncements）。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ListAnnouncementsResponseSchema, ListServersResponseSchema, ServerStatus } from "../../gen/shj/v1/account_pb";
import { toAnnouncementList, toServerList } from "./portal-views";

const table: Readonly<Record<string, string>> = { "loc.server.qingqiu.name": "青丘", "loc.notice.a.title": "标题A", "loc.notice.a.body": "正文A" };
const copy = { has: (k: string): boolean => k in table, lookup: (k: string): string => table[k] ?? k };

describe("区服列表：服务端视图 → 登录页", () => {
  it("名称查文案表，状态映射，推荐照原样；不带角色数时没有 roleCount", () => {
    const res = create(ListServersResponseSchema, {
      servers: [
        { serverId: "server_qingqiu", nameKey: "loc.server.qingqiu.name", status: ServerStatus.NEW, recommended: true, characterCount: 0 },
        { serverId: "s2", nameKey: "loc.server.s2.name", status: ServerStatus.MAINTENANCE, recommended: false },
        { serverId: "s3", nameKey: "loc.server.qingqiu.name", status: ServerStatus.BUSY },
        { serverId: "s4", nameKey: "loc.server.qingqiu.name", status: ServerStatus.UNSPECIFIED },
      ],
    });
    const view = toServerList(res, copy);
    expect(view).toEqual({
      view: "ready",
      servers: [
        { id: "server_qingqiu", name: "青丘", status: "new", recommended: true },
        // 缺文案时显示区服 ID，不显示键名
        { id: "s2", name: "s2", status: "maintenance", recommended: false },
        { id: "s3", name: "青丘", status: "busy", recommended: false },
        { id: "s4", name: "青丘", status: "normal", recommended: false },
      ],
    });
  });

  it("带了角色数（登录后）：每个区服给 roleCount", () => {
    const withCounts = create(ListServersResponseSchema, { characterCountsIncluded: true, servers: [{ serverId: "a", nameKey: "loc.server.qingqiu.name", status: ServerStatus.NORMAL, characterCount: 2 }] });
    expect(toServerList(withCounts, copy)).toEqual({ view: "ready", servers: [{ id: "a", name: "青丘", status: "normal", recommended: false, roleCount: 2 }] });
  });
});

describe("公告栏：服务端视图 → 登录页", () => {
  const NOW = 1_800_000_000_000;

  it("配置公告查文案表，GM 公告用原文（纯文本）；过期的不显示；保持服务端顺序", () => {
    const res = create(ListAnnouncementsResponseSchema, {
      announcements: [
        { announcementId: "a", titleKey: "loc.notice.a.title", bodyKey: "loc.notice.a.body", publishedAtUnixMs: BigInt(NOW - 10), priority: 100 },
        { announcementId: "gm1", title: "<b>维护</b>", body: "今晚维护", publishedAtUnixMs: BigInt(NOW - 5), priority: 0, expiresAtUnixMs: BigInt(NOW + 1000) },
        { announcementId: "old", title: "过期", body: "x", publishedAtUnixMs: BigInt(NOW - 99), expiresAtUnixMs: BigInt(NOW - 1) },
      ],
    });
    expect(toAnnouncementList(res, copy, NOW)).toEqual({
      view: "ready",
      items: [
        { id: "a", title: "标题A", body: "正文A", publishedAtMs: NOW - 10, priority: 100 },
        { id: "gm1", title: "<b>维护</b>", body: "今晚维护", publishedAtMs: NOW - 5, priority: 0 },
      ],
    });
  });

  it("配置公告缺文案：整条不显示（不显示键名）", () => {
    const res = create(ListAnnouncementsResponseSchema, { announcements: [{ announcementId: "x", titleKey: "loc.notice.nope.title", bodyKey: "loc.notice.nope.body" }] });
    expect(toAnnouncementList(res, copy, NOW)).toEqual({ view: "ready", items: [] });
  });
});
