// 账号设置与快捷栏布局的写命令（P2-B16）：期望版本写在 expected_versions，target_id 分别为 "settings"、"hotbar"（从未写过为 0）。
// 键与取值范围、格子与内容是否合法由服务端判（SETTINGS_KEY_UNKNOWN、SETTINGS_VALUE_INVALID、SETTINGS_HOTBAR_*），客户端不预判。
import { create } from "@bufbuild/protobuf";
import { ExpectedVersionSchema } from "../../gen/shj/v1/asset_pb";
import { HotbarWriteSchema, SettingsWriteSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation, type HotbarSlot, type SettingValue } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";

/** 一次 SettingsWrite：只写改动的键；resetKeys 恢复为服务端默认。 */
export interface AccountSettingsWrite {
  readonly values: readonly Pick<SettingValue, "key" | "value">[];
  readonly resetKeys: readonly string[];
  readonly expectedVersion: bigint;
}

export type HotbarSlotInput = Pick<HotbarSlot, "bar" | "slot" | "entry">;

export function settingsWriteSpec(write: AccountSettingsWrite): AssetCommandSpec {
  const values = write.values.map((v) => ({ key: v.key, value: v.value }));
  const body = { case: "settingsWrite", value: create(SettingsWriteSchema, { values, resetKeys: [...write.resetKeys] }) } as const;
  return assetCommandSpec("settings-write", AssetOperation.SETTINGS_WRITE, [], body, [create(ExpectedVersionSchema, { targetId: "settings", version: write.expectedVersion })]);
}

/** 整份替换本角色的快捷栏布局：只列有内容的格子。 */
export function hotbarWriteSpec(slots: readonly HotbarSlotInput[], expectedVersion: bigint): AssetCommandSpec {
  const body = { case: "hotbarWrite", value: create(HotbarWriteSchema, { slots: slots.map((s) => ({ bar: s.bar, slot: s.slot, entry: s.entry })) }) } as const;
  return assetCommandSpec("hotbar-write", AssetOperation.HOTBAR_WRITE, [], body, [create(ExpectedVersionSchema, { targetId: "hotbar", version: expectedVersion })]);
}
