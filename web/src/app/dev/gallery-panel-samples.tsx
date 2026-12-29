import type { ReactNode } from "react";
import { rid } from "../../assets/manifest";
import { tb } from "../../i18n/bag";
import { tc } from "../../i18n/character";
import { BagWindow } from "../panels/bag/BagWindow";
import type { BagItem, BagView } from "../panels/bag/bag-model";
import type { BagOps } from "../panels/bag/bag-ops";
import { CharacterWindow } from "../panels/character/CharacterWindow";
import type { CharacterView } from "../panels/character/character-model";
import type { SampleState } from "./gallery-samples";
import { t } from "../../i18n";
import { SAMPLE_ROLE_NODE } from "./gallery-hud-samples";
import { sampleCompareRows, sampleDetail } from "./gallery-item-samples";

// P2 界面骨架样张：背包（UI-BAG-001）与角色总览（UI-CHAR-001）五种状态。数据是写死的示例，不连服务端。

const noop = (): void => undefined;
const AT = { x: 0, y: 0 } as const;

// 图标用已登记的资源 ID（E 线交付的装备、商店药品、材料、兽魂图标）。
const ITEMS: readonly BagItem[] = [
  { instanceId: "1", name: tb("loc.ui.bag.sample.sword"), quality: "bao", category: "equipment", count: 1, bound: true, locked: true, iconId: rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001"), tip: { kind: "equipment", detail: sampleDetail(), compare: sampleCompareRows() } },
  { instanceId: "2", name: tb("loc.ui.bag.sample.robe"), quality: "ling", category: "equipment", count: 1, bound: false, locked: false, iconId: rid("EQP_EQLQROBE_DEFAULT_ICON_V001") },
  { instanceId: "3", name: tb("loc.ui.bag.sample.pendant"), quality: "xian", category: "equipment", count: 1, bound: false, locked: false, iconId: rid("EQP_EQJDJADE_DEFAULT_ICON_V001") },
  { instanceId: "4", name: tb("loc.ui.bag.sample.soul"), quality: "ling", category: "soul", count: 1, bound: false, locked: false, iconId: rid("SOL_JIUWEI_DEFAULT_ICON_V001") },
  { instanceId: "5", name: tb("loc.ui.bag.sample.pill"), quality: null, tier: 2, category: "consumable", count: 37, bound: true, locked: false, iconId: rid("EQP_SHOPHP01_DEFAULT_ICON_V001") },
  { instanceId: "6", name: tb("loc.ui.bag.sample.bone"), quality: null, category: "material", count: 999, bound: false, locked: false, iconId: rid("EQP_MATGENERIC_DEFAULT_ICON_V001") },
];

export const BAG: BagView = {
  capacity: { used: ITEMS.length, total: 70, sources: [{ kind: "base", slots: 60 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 9 },
  items: ITEMS,
};

/** 装得较满的背包（46 件）：整屏预览用，第 41 格以后要靠格子区滚动才能看到。 */
export const BAG_FULLER: BagView = {
  capacity: { ...BAG.capacity, used: 46 },
  // 药品那一列按行轮换一至五阶，整屏预览里能并排核对五个阶数角标（总指挥 2026-12-08）。
  items: Array.from({ length: 46 }, (_, i) => {
    const base = ITEMS[i % ITEMS.length] as BagItem;
    const tier = base.tier === undefined ? {} : { tier: (Math.floor(i / ITEMS.length) % 5) + 1 };
    return { ...base, ...tier, instanceId: `f${i}` };
  }),
};

/** 样张用的物品操作：全部空转，状态恒为可执行（真正的命令由 ConnectedBagWindow 接）。 */
export const SAMPLE_BAG_OPS: BagOps = {
  state: () => ({ state: "idle" }),
  sortState: { state: "idle" },
  notice: null,
  onMove: noop,
  onUse: noop,
  onEquip: noop,
  onLock: noop,
  onUnlock: noop,
  onSplit: noop,
  onDiscard: noop,
  onSort: noop,
  onDismiss: noop,
  onDismissNotice: noop,
};

export function bagSample(state: SampleState): ReactNode {
  const common = { inline: true, initial: AT, onClose: noop, onGoWarehouse: noop, onGoSell: noop } as const;
  switch (state) {
    case "loading":
      return <BagWindow {...common} phase="loading" bag={null} />;
    case "empty":
      return <BagWindow {...common} phase="ready" bag={{ capacity: { ...BAG.capacity, used: 0 }, items: [] }} />;
    case "error":
      return <BagWindow {...common} phase="error" bag={null} errorText={tb("loc.ui.bag.sample.error")} onRetry={noop} />;
    case "disabled":
      return <BagWindow {...common} phase="disabled" bag={BAG} disabledReason={tb("loc.ui.bag.sample.disabled")} />;
    default:
      return <BagWindow {...common} phase="ready" bag={BAG} ops={SAMPLE_BAG_OPS} />;
  }
}

// 与 HUD 自身状态是同一个示例角色（名字、境界），同一屏前后一致。
export const CHARACTER: CharacterView = {
  name: t("loc.ui.gallery.sample.role_a"),
  classId: "qmj",
  realmNode: SAMPLE_ROLE_NODE,
  equipped: {
    weapon: { instanceId: "w", name: tc("loc.ui.char.sample.sword"), quality: "bao", bound: true, locked: false, iconId: rid("EQP_EQZJWPNQM_DEFAULT_ICON_V001") },
    robe: { instanceId: "r", name: tc("loc.ui.char.sample.robe"), quality: "ling", bound: false, locked: false, iconId: rid("EQP_EQZJROBE_DEFAULT_ICON_V001") },
    ring: { instanceId: "g", name: tc("loc.ui.char.sample.ring"), quality: "fan", bound: false, locked: true, iconId: rid("EQP_EQZJRING_DEFAULT_ICON_V001") },
  },
  attrs: [
    { id: "hp_max", effective: 1320, cap: null, overflow: 0, unit: "flat" },
    { id: "mp_max", effective: 90, cap: null, overflow: 0, unit: "flat" },
    { id: "attack", effective: 148, cap: null, overflow: 0, unit: "flat" },
    { id: "defense", effective: 62, cap: null, overflow: 0, unit: "flat" },
    { id: "crit_rate", effective: 3000, cap: 3000, overflow: 450, unit: "bps" },
    { id: "crit_damage", effective: 15000, cap: 25000, overflow: 0, unit: "bps" },
  ],
  // 二级属性样张（巡检 2026-12-29）：数值是演示用的服务端原值形状。
  secondary: [
    { id: "offense", stats: [{ statId: "ATTACK_SPEED", value: 500, unit: "bps" }, { statId: "COOLDOWN_REDUCTION", value: 0, unit: "bps" }, { statId: "FLAT_PEN", value: 12, unit: "flat" }, { statId: "PERCENT_PEN", value: 0, unit: "bps" }, { statId: "DAMAGE_BONUS", value: 300, unit: "bps" }, { statId: "BASIC_LIFESTEAL", value: 0, unit: "bps" }] },
    { id: "defense", stats: [{ statId: "CRIT_RESIST", value: 200, unit: "bps" }, { statId: "DAMAGE_REDUCTION", value: 0, unit: "bps" }, { statId: "BLOCK_CHANCE", value: 0, unit: "bps" }, { statId: "TENACITY", value: 1000, unit: "bps" }] },
    { id: "other", stats: [{ statId: "MOVE_SPEED", value: 4000, unit: "mm_s" }, { statId: "MP_REGEN", value: 150, unit: "bps" }, { statId: "HEAL_RECEIVED", value: 0, unit: "bps" }] },
  ],
};

export function characterSample(state: SampleState): ReactNode {
  const common = { inline: true, initial: AT, onClose: noop } as const;
  switch (state) {
    case "loading":
      return <CharacterWindow {...common} phase="loading" character={null} />;
    case "empty":
      return <CharacterWindow {...common} phase="ready" character={{ ...CHARACTER, equipped: {} }} />;
    case "error":
      return <CharacterWindow {...common} phase="error" character={null} errorText={tc("loc.ui.char.sample.error")} onRetry={noop} />;
    case "disabled":
      return <CharacterWindow {...common} phase="disabled" character={CHARACTER} disabledReason={tc("loc.ui.char.sample.disabled")} />;
    default:
      return <CharacterWindow {...common} phase="ready" character={CHARACTER} />;
  }
}
