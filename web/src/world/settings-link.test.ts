// 账号设置与资产会话的连接（P2-B16）：一次只在途一条 SettingsWrite；在途时的改动合并（同键取最后一次，恢复默认的键取并集），
// 等在途的那条有了结果、视图版本更新后再按新版本发；每次发新命令前收起旧结果，可重试失败不会把旧内容重发。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { SettingsViewSchema, type SettingsView } from "../gen/shj/v1/asset_pb";
import type { AssetCommandSpec } from "../state/asset/command";
import { createSettingsLink, linkSessionOf, type SettingsLinkSession } from "./settings-link";

const bool = (key: string, b: boolean) => ({ key, value: { case: "boolValue" as const, value: b } });

function fakeSession() {
  let settings: SettingsView | null = create(SettingsViewSchema, { version: 1n });
  let state: "active" | "succeeded" | "failed" | "none" = "none";
  const listeners = new Set<() => void>();
  const sent: { readonly spec: AssetCommandSpec; readonly version: bigint; readonly keys: readonly string[]; readonly reset: readonly string[] }[] = [];
  const dismissed: string[] = [];
  const session: SettingsLinkSession = {
    settings: () => settings,
    commandState: () => state,
    subscribe: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    submit: (spec) => {
      const env = spec.build({ requestId: "r", configHash: "", clientBuild: "" });
      if (env.case !== "assetCommand" || env.value.body.case !== "settingsWrite") throw new Error("not settings");
      const body = env.value.body.value;
      sent.push({ spec, version: env.value.expectedVersions[0]?.version ?? -1n, keys: body.values.map((v) => `${v.key}=${String(v.value.value)}`), reset: body.resetKeys });
      state = "active";
    },
    dismiss: (key) => void dismissed.push(key),
  };
  const emit = (): void => listeners.forEach((l) => l());
  return {
    session,
    sent,
    dismissed,
    finish: (nextVersion: bigint | null) => {
      state = nextVersion === null ? "failed" : "succeeded";
      if (nextVersion !== null) settings = create(SettingsViewSchema, { version: nextVersion });
      emit();
    },
    /** 成功结果先到、视图还是旧版本。 */
    succeedBeforeView: () => {
      state = "succeeded";
      emit();
    },
    setView: (v: SettingsView | null) => {
      settings = v;
      emit();
    },
  };
}

describe("设置连接：一次一条，在途时合并", () => {
  it("没连上会话：视图为 null，发送丢弃", () => {
    const link = createSettingsLink();
    expect(link.view()).toBeNull();
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 0n });
  });

  it("连上后视图取会话里的设置；按当前视图版本发，发前收起旧结果", () => {
    const f = fakeSession();
    const link = createSettingsLink();
    link.attach(f.session);
    expect(link.view()?.version).toBe(1n);
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 99n });
    expect(f.sent.map((s) => [s.version, s.keys])).toEqual([[1n, ["auto_attack=true"]]]);
    expect(f.dismissed).toEqual(["settings-write"]);
  });

  it("在途时的改动合并，等结果与新版本到了再发一条", () => {
    const f = fakeSession();
    const link = createSettingsLink();
    link.attach(f.session);
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 1n });
    link.send({ values: [bool("click_move", false)], resetKeys: [], expectedVersion: 1n });
    link.send({ values: [bool("click_move", true)], resetKeys: ["confirm_hostile"], expectedVersion: 1n });
    expect(f.sent).toHaveLength(1);
    f.finish(2n);
    expect(f.sent.map((s) => [s.version, s.keys, s.reset])).toEqual([
      [1n, ["auto_attack=true"], []],
      [2n, ["click_move=true"], ["confirm_hostile"]],
    ]);
  });

  it("成功结果先于新视图到：等视图版本更新后再发，不按旧版本发", () => {
    const f = fakeSession();
    const link = createSettingsLink();
    link.attach(f.session);
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 1n });
    link.send({ values: [bool("click_move", false)], resetKeys: [], expectedVersion: 1n });
    f.succeedBeforeView();
    expect(f.sent).toHaveLength(1);
    f.setView(create(SettingsViewSchema, { version: 2n }));
    expect(f.sent.map((s) => s.version)).toEqual([1n, 2n]);
  });

  it("在途的那条失败（版本没变）：照样把合并的改动按当前版本发出", () => {
    const f = fakeSession();
    const link = createSettingsLink();
    link.attach(f.session);
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 1n });
    link.send({ values: [bool("click_move", false)], resetKeys: [], expectedVersion: 1n });
    f.finish(null);
    expect(f.sent.map((s) => [s.version, s.keys])).toEqual([
      [1n, ["auto_attack=true"]],
      [1n, ["click_move=false"]],
    ]);
  });

  it("同步中的键：在途与合并中的键（恢复默认的也算），了结后清空；同一状态返回同一数组", () => {
    const f = fakeSession();
    const link = createSettingsLink();
    link.attach(f.session);
    expect(link.pendingKeys()).toEqual([]);
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 1n });
    link.send({ values: [], resetKeys: ["click_move"], expectedVersion: 1n });
    expect(link.pendingKeys()).toEqual(["auto_attack", "click_move"]);
    expect(link.pendingKeys()).toBe(link.pendingKeys());
    f.finish(2n);
    expect(link.pendingKeys()).toEqual(["click_move"]);
    f.finish(3n);
    expect(link.pendingKeys()).toEqual([]);
  });

  it("断开后视图回到 null，订阅者收到通知；合并中的改动丢弃", () => {
    const f = fakeSession();
    const link = createSettingsLink();
    let calls = 0;
    link.subscribe(() => (calls += 1));
    link.attach(f.session);
    link.send({ values: [bool("auto_attack", true)], resetKeys: [], expectedVersion: 1n });
    link.send({ values: [bool("click_move", false)], resetKeys: [], expectedVersion: 1n });
    link.detach();
    expect(link.view()).toBeNull();
    expect(calls).toBeGreaterThan(0);
    f.finish(2n);
    expect(f.sent).toHaveLength(1);
  });
});

describe("资产会话适配", () => {
  it("设置视图取会话快照；命令状态按阶段映射（可重试失败按失败）", () => {
    const settings = create(SettingsViewSchema, { version: 3n });
    const phases = new Map([["settings-write", { key: "settings-write", phase: "retryable" }]]);
    const session = {
      get: () => ({ assets: { settings }, commands: phases }),
      subscribe: () => () => undefined,
      submit: () => "sent",
      dismiss: () => undefined,
    } as unknown as Parameters<typeof linkSessionOf>[0];
    const linked = linkSessionOf(session);
    expect(linked.settings()?.version).toBe(3n);
    expect(linked.commandState("settings-write")).toBe("failed");
    expect(linked.commandState("other")).toBe("none");
  });
});
