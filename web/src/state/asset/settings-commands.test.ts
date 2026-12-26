// P2-B16：账号设置与快捷栏布局的写命令（期望版本 target_id 分别为 "settings"、"hotbar"）。
import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { hotbarWriteSpec, settingsWriteSpec } from "./settings-commands";

const ctx = { requestId: "r1", configHash: "h", clientBuild: "b" };
const commandOf = (spec: ReturnType<typeof settingsWriteSpec>) => {
  const env = spec.build(ctx);
  if (env.case !== "assetCommand") throw new Error(String(env.case));
  return env.value;
};

describe("设置与快捷栏写命令", () => {
  it("SettingsWrite：只带改动的键与要恢复默认的键，期望版本 target 为 settings", () => {
    const spec = settingsWriteSpec({ values: [{ key: "auto_attack", value: { case: "boolValue", value: true } }], resetKeys: ["click_move"], expectedVersion: 7n });
    expect(spec.operation).toBe(AssetOperation.SETTINGS_WRITE);
    const cmd = commandOf(spec);
    expect(cmd.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["settings", 7n]]);
    expect(cmd.body.case).toBe("settingsWrite");
    if (cmd.body.case !== "settingsWrite") return;
    expect(cmd.body.value.values.map((v) => [v.key, v.value.case, v.value.value])).toEqual([["auto_attack", "boolValue", true]]);
    expect(cmd.body.value.resetKeys).toEqual(["click_move"]);
  });

  it("HotbarWrite：整份替换，只列有内容的格子，期望版本 target 为 hotbar", () => {
    const spec = hotbarWriteSpec(
      [
        { bar: 0, slot: 0, entry: { case: "skillId", value: "sk_a" } },
        { bar: 1, slot: 3, entry: { case: "itemTemplateId", value: "it_pill" } },
      ],
      0n,
    );
    expect(spec.operation).toBe(AssetOperation.HOTBAR_WRITE);
    const cmd = commandOf(spec);
    expect(cmd.expectedVersions.map((v) => [v.targetId, v.version])).toEqual([["hotbar", 0n]]);
    if (cmd.body.case !== "hotbarWrite") throw new Error(cmd.body.case);
    expect(cmd.body.value.slots.map((s) => [s.bar, s.slot, s.entry.case, s.entry.value])).toEqual([
      [0, 0, "skillId", "sk_a"],
      [1, 3, "itemTemplateId", "it_pill"],
    ]);
  });
});
