import type { ReactNode } from "react";
import { rid } from "../../assets/manifest";
import { tw } from "../../i18n/warehouse";
import { WarehouseWindow, type WarehouseWindowProps } from "../panels/warehouse/WarehouseWindow";
import type { WarehouseItem, WarehouseKind, WarehouseView } from "../panels/warehouse/warehouse-model";
import type { SampleState } from "./gallery-samples";

// P2 界面骨架样张：角色仓库（UI-WH-001）与账号仓库（UI-WH-002）五种状态。数据是写死的示例，不连服务端。
// 图标用已登记的资源 ID（E 线交付的装备、商店药品、材料、兽魂图标）。

const noop = (): void => undefined;

const STORED: readonly WarehouseItem[] = [
  { instanceId: "w1", name: tw("loc.ui.wh.sample.sword"), quality: "bao", category: "equipment", count: 1, bound: false, locked: false, iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001") },
  { instanceId: "w2", name: tw("loc.ui.wh.sample.pill"), quality: "fan", category: "consumable", count: 60, bound: false, locked: false, iconId: rid("EQP_SHOPHP01_DEFAULT_ICON_V001") },
  { instanceId: "w3", name: tw("loc.ui.wh.sample.bone"), quality: "fan", category: "material", count: 999, bound: false, locked: false, iconId: rid("EQP_MATGENERIC_DEFAULT_ICON_V001") },
  { instanceId: "w4", name: tw("loc.ui.wh.sample.soul"), quality: "ling", category: "soul", count: 1, bound: false, locked: false, iconId: rid("SOL_JIUWEI_DEFAULT_ICON_V001") },
];

const CARRIED: readonly WarehouseItem[] = [
  { instanceId: "b1", name: tw("loc.ui.wh.sample.bound_sword"), quality: "bao", category: "equipment", count: 1, bound: true, locked: false, characterBound: true, iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001") },
  { instanceId: "b2", name: tw("loc.ui.wh.sample.pill"), quality: "fan", category: "consumable", count: 12, bound: false, locked: false, iconId: rid("EQP_SHOPHP01_DEFAULT_ICON_V001") },
  { instanceId: "b3", name: tw("loc.ui.wh.sample.bone"), quality: "fan", category: "material", count: 40, bound: false, locked: false, iconId: rid("EQP_MATGENERIC_DEFAULT_ICON_V001") },
];

/** 角色仓库示例容量：基础加一次境界突破赠送（数值是示例，实际由服务端给出）。 */
export const CHARACTER_WAREHOUSE: WarehouseView = {
  capacity: { used: STORED.length, total: 140, sources: [{ kind: "base", slots: 120 }, { kind: "realm", slots: 20 }], nextFreeExpandNode: 12 },
  items: STORED,
};

export const ACCOUNT_WAREHOUSE: WarehouseView = {
  capacity: { used: STORED.length, total: 40, sources: [{ kind: "base", slots: 40 }], nextFreeExpandNode: null },
  items: STORED,
};

export const WAREHOUSE_BAG: WarehouseView = {
  capacity: { used: CARRIED.length, total: 70, sources: [{ kind: "base", slots: 60 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 9 },
  items: CARRIED,
};

function sample(kind: WarehouseKind, state: SampleState): ReactNode {
  const warehouse = kind === "character" ? CHARACTER_WAREHOUSE : ACCOUNT_WAREHOUSE;
  const common: WarehouseWindowProps = { kind, phase: "ready", warehouse, bag: WAREHOUSE_BAG, conflict: false, closedReason: null, inline: true, initial: { x: 0, y: 0 }, onClose: noop, onStore: noop, onTake: noop, onSort: noop };
  switch (state) {
    case "loading":
      return <WarehouseWindow {...common} phase="loading" warehouse={null} bag={null} />;
    case "empty":
      return <WarehouseWindow {...common} warehouse={{ ...warehouse, capacity: { ...warehouse.capacity, used: 0 }, items: [] }} />;
    case "error":
      return <WarehouseWindow {...common} phase="error" warehouse={null} errorText={tw("loc.ui.wh.sample.error")} onRetry={noop} />;
    case "disabled":
      // 角色仓库样张示范“进入战斗自动关闭”，账号仓库样张示范服务端给的禁用原因。
      return kind === "character" ? <WarehouseWindow {...common} closedReason="combat" /> : <WarehouseWindow {...common} phase="disabled" disabledReason={tw("loc.ui.wh.sample.disabled")} />;
    default:
      // 账号仓库的正常态同时示范版本冲突提示与角色绑定物不能存入。
      return <WarehouseWindow {...common} conflict={kind === "account"} />;
  }
}

export const warehouseSample = (state: SampleState): ReactNode => sample("character", state);
export const accountWarehouseSample = (state: SampleState): ReactNode => sample("account", state);
