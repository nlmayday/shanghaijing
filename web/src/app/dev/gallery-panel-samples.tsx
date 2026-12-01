import type { ReactNode } from "react";
import { tb } from "../../i18n/bag";
import { tc } from "../../i18n/character";
import { BagWindow } from "../panels/bag/BagWindow";
import type { BagItem, BagView } from "../panels/bag/bag-model";
import { CharacterWindow } from "../panels/character/CharacterWindow";
import type { CharacterView } from "../panels/character/character-model";
import type { SampleState } from "./gallery-samples";

// P2 界面骨架样张：背包（UI-BAG-001）与角色总览（UI-CHAR-001）五种状态。数据是写死的示例，不连服务端。

const noop = (): void => undefined;
const AT = { x: 0, y: 0 } as const;

const ITEMS: readonly BagItem[] = [
  { instanceId: "1", name: tb("loc.ui.bag.sample.sword"), quality: "bao", category: "equipment", count: 1, bound: true, locked: true },
  { instanceId: "2", name: tb("loc.ui.bag.sample.robe"), quality: "ling", category: "equipment", count: 1, bound: false, locked: false },
  { instanceId: "3", name: tb("loc.ui.bag.sample.pendant"), quality: "xian", category: "equipment", count: 1, bound: false, locked: false },
  { instanceId: "4", name: tb("loc.ui.bag.sample.soul"), quality: "ling", category: "soul", count: 1, bound: false, locked: false },
  { instanceId: "5", name: tb("loc.ui.bag.sample.pill"), quality: "fan", category: "consumable", count: 37, bound: true, locked: false },
  { instanceId: "6", name: tb("loc.ui.bag.sample.bone"), quality: "fan", category: "material", count: 999, bound: false, locked: false },
];

export const BAG: BagView = {
  capacity: { used: ITEMS.length, total: 70, sources: [{ kind: "base", slots: 60 }, { kind: "realm", slots: 10 }], nextFreeExpandNode: 9 },
  items: ITEMS,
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
      return <BagWindow {...common} phase="ready" bag={BAG} />;
  }
}

export const CHARACTER: CharacterView = {
  name: tc("loc.ui.char.sample.name"),
  classId: "qmj",
  realmNode: 3,
  equipped: {
    weapon: { instanceId: "w", name: tc("loc.ui.char.sample.sword"), quality: "bao", bound: true, locked: false },
    robe: { instanceId: "r", name: tc("loc.ui.char.sample.robe"), quality: "ling", bound: false, locked: false },
    ring: { instanceId: "g", name: tc("loc.ui.char.sample.ring"), quality: "fan", bound: false, locked: true },
  },
  attrs: [
    { id: "hp_max", effective: 1320, cap: null, overflow: 0, unit: "flat" },
    { id: "mp_max", effective: 90, cap: null, overflow: 0, unit: "flat" },
    { id: "attack", effective: 148, cap: null, overflow: 0, unit: "flat" },
    { id: "defense", effective: 62, cap: null, overflow: 0, unit: "flat" },
    { id: "crit_rate", effective: 3000, cap: 3000, overflow: 450, unit: "bps" },
    { id: "crit_damage", effective: 15000, cap: 25000, overflow: 0, unit: "bps" },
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
