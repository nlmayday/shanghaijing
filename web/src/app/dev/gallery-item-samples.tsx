import { useState, type ReactElement, type ReactNode } from "react";
import { ti } from "../../i18n/item-tip";
import { rid } from "../../assets/manifest";
import { t } from "../../i18n";
import { ComparePanel, ConfirmDialog, type CompareRow, Icon, ItemSlot, ItemTooltip, QuantitySelector, StackTooltip, VirtualList, type ItemDetailView, type StackDetailView } from "../../ui";
import type { SampleState } from "./gallery-samples";

// P2-C02 物品类通用控件样张：物品格角标、物品提示、对比面板、数量选择器、确认框事实表、虚拟滚动列表。

const noop = (): void => undefined;
const SWORD_ICON = rid("EQP_EQLQWPNQM_DEFAULT_ICON_V001");
const POTION_ICON = rid("EQP_SHOPHP01_DEFAULT_ICON_V001");
const SOUL_ICON = rid("SOL_JIUWEI_DEFAULT_ICON_V001");
const MAX_COUNT = 9999;
const LIST_SIZE = 10_000;
/** 冷却中的药品（共享冷却 30 秒，还剩 12.3 秒）。 */
const SAMPLE_COOLDOWN = { leftMs: 12_300, totalMs: 30_000 } as const;

const sword = () => ({ name: t("loc.ui.gallery.sample.sword"), quality: "bao" as const, count: 1, bound: true });

export function slotSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
    case "empty":
      return <ItemSlot view={state} />;
    case "error":
      return <ItemSlot view="error" />;
    case "disabled":
      return <ItemSlot view="disabled" disabledReason={t("loc.ui.gallery.sample.listed")} item={{ ...sword(), locked: true }} />;
    default:
      return <SlotReady />;
  }
}

/** 正常态：五个品阶各一格；再加绑定、新获得、待处理、锁定全角标，满数量、冷却中与长名称各一格。 */
function SlotReady(): ReactElement {
  const swordName = t("loc.ui.gallery.sample.sword");
  return (
    <span className="gallery-row">
      {(["fan", "ling", "bao", "xian", "shen"] as const).map((q) => (
        <ItemSlot key={q} view="ready" icon={<Icon id={SWORD_ICON} label={swordName} />} item={{ name: swordName, quality: q, count: 3 }} />
      ))}
      <ItemSlot view="ready" icon={<Icon id={SWORD_ICON} label={swordName} />} item={{ ...sword(), isNew: true, pending: true, locked: true }} />
      <ItemSlot view="ready" icon={<Icon id={POTION_ICON} label={t("loc.ui.gallery.sample.potion")} />} item={{ name: t("loc.ui.gallery.sample.potion"), quality: "fan", count: MAX_COUNT, isNew: true }} />
      <ItemSlot view="ready" icon={<Icon id={POTION_ICON} label={t("loc.ui.gallery.sample.potion")} />} item={{ name: t("loc.ui.gallery.sample.potion"), quality: null, count: 12, tier: 1, cooldown: SAMPLE_COOLDOWN }} />
      <ItemSlot view="ready" icon={<Icon id={SOUL_ICON} label={t("loc.ui.gallery.sample.soul")} />} item={{ name: t("loc.ui.gallery.sample.long_name"), quality: "shen", bound: true }} />
    </span>
  );
}

export const sampleDetail = (): ItemDetailView => ({
  name: t("loc.ui.gallery.sample.long_name"),
  quality: "xian",
  aptitudeText: t("loc.ui.gallery.sample.aptitude"),
  baseStats: [
    { label: t("loc.ui.gallery.sample.stat_attack"), value: t("loc.ui.gallery.sample.stat_attack_value") },
    { label: t("loc.ui.gallery.sample.stat_hit"), value: t("loc.ui.gallery.sample.stat_hit_value") },
  ],
  affixes: [
    { label: t("loc.ui.gallery.sample.affix_crit"), value: t("loc.ui.gallery.sample.affix_crit_value"), tierText: t("loc.ui.gallery.sample.tier_3") },
    { label: t("loc.ui.gallery.sample.affix_attack"), value: t("loc.ui.gallery.sample.affix_attack_value"), tierText: t("loc.ui.gallery.sample.tier_1") },
  ],
  sourceText: t("loc.ui.gallery.sample.source"),
  bound: true,
  classText: t("loc.ui.gallery.sample.class"),
  realmText: t("loc.ui.gallery.sample.realm"),
});

export function itemTooltipSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <ItemTooltip view="loading" />;
    case "empty":
      return <ItemTooltip view="empty" emptyText={t("loc.ui.item.empty_slot")} />;
    case "error":
      return <ItemTooltip view="error" errorText={t("loc.ui.item.load_failed")} />;
    case "disabled":
      return <ItemTooltip view="disabled" disabledReason={t("loc.ui.gallery.sample.listed")} />;
    default:
      return <ItemTooltip view="ready" item={{ ...sampleDetail(), slotText: ti("loc.ui.item_tip.slot_name.weapon"), setText: ti("loc.set.set_qm.name"), enhanceLevel: 3, locked: true }} />;
  }
}

/** 堆叠样张只用今天服务端已经下发的字段（后端将补的堆叠上限、售价等不画）。 */
const sampleStack = (): StackDetailView => ({ name: t("loc.ui.gallery.sample.potion"), quality: "fan", categoryText: t("loc.ui.item.glyph.consumable"), amount: 12, bound: true });

export function stackTooltipSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <StackTooltip view="loading" />;
    case "empty":
      return <StackTooltip view="empty" emptyText={t("loc.ui.item.empty_slot")} />;
    case "error":
      return <StackTooltip view="error" errorText={t("loc.ui.item.load_failed")} />;
    case "disabled":
      return <StackTooltip view="disabled" disabledReason={t("loc.ui.gallery.sample.listed")} />;
    default:
      return <StackTooltip view="ready" stack={sampleStack()} />;
  }
}

/** 对比示例行：攻击 +12、暴击 -1.5%、命中持平（样张与背包整屏预览共用）。 */
export const sampleCompareRows = (): readonly CompareRow[] => [
  { label: t("loc.ui.gallery.sample.stat_attack"), delta: 12, unit: "flat" },
  { label: t("loc.ui.gallery.sample.stat_crit"), delta: -150, unit: "bps" },
  { label: t("loc.ui.gallery.sample.stat_hit"), delta: 0, unit: "flat" },
];

export function compareSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <ComparePanel view="loading" />;
    case "empty":
      return <ComparePanel view="empty" emptyText={t("loc.ui.gallery.sample.compare_empty")} />;
    case "error":
      return <ComparePanel view="error" errorText={t("loc.ui.gallery.sample.load_failed")} onRetry={noop} />;
    case "disabled":
      return <ComparePanel view="disabled" disabledReason={t("loc.ui.gallery.sample.in_combat")} />;
    default:
      return (
        <ComparePanel
          view="ready"
          recommendation="situational"
          rows={sampleCompareRows()}
        />
      );
  }
}

const QTY_MAX = 20;

/** 数量选择器样张：带本地状态，正常态可直接点按试用。 */
function QuantityDemo({ state }: { readonly state: SampleState }): ReactElement {
  const [value, setValue] = useState(1);
  const base = { label: t("loc.ui.gallery.sample.quantity"), value, min: 1, max: QTY_MAX, maxReason: t("loc.ui.gallery.sample.quantity_max"), onChange: setValue };
  switch (state) {
    case "loading":
      return <QuantitySelector {...base} view="loading" />;
    case "empty":
      return <QuantitySelector {...base} view="empty" emptyText={t("loc.ui.gallery.sample.quantity_empty")} />;
    case "error":
      return <QuantitySelector {...base} view="error" errorText={t("loc.ui.gallery.sample.quantity_error")} />;
    case "disabled":
      return <QuantitySelector {...base} view="disabled" disabledReason={t("loc.ui.gallery.sample.listed")} />;
    default:
      return <QuantitySelector {...base} view="ready" />;
  }
}

export function quantitySample(state: SampleState): ReactNode {
  return <QuantityDemo state={state} />;
}

export function confirmSample(state: SampleState): ReactNode {
  const base = { title: t("loc.ui.gallery.sample.confirm_title"), inline: true, onConfirm: noop, onCancel: noop, danger: true };
  const facts = { object: t("loc.ui.gallery.sample.sword"), quantity: t("loc.ui.gallery.sample.fact_quantity"), cost: t("loc.ui.gallery.sample.fact_cost"), result: t("loc.ui.gallery.sample.fact_result") };
  const body = <p>{t("loc.ui.gallery.sample.confirm_body")}</p>;
  switch (state) {
    case "loading":
      // 结果未知（断线、超时）时正在查询原请求的结果：确认、取消都不可用（P2-C02 验收意见）。
      return <ConfirmDialog {...base} facts={facts} state="querying">{body}</ConfirmDialog>;
    case "empty":
      return <ConfirmDialog {...base} danger={false} state="idle">{<p>{t("loc.ui.gallery.sample.confirm_empty")}</p>}</ConfirmDialog>;
    case "error":
      return <ConfirmDialog {...base} facts={facts} state="error" errorText={t("loc.ui.gallery.sample.confirm_error")}>{body}</ConfirmDialog>;
    case "disabled":
      return <ConfirmDialog {...base} facts={facts} state="disabled" disabledReason={t("loc.ui.gallery.sample.confirm_locked")}>{body}</ConfirmDialog>;
    default:
      return (
        <ConfirmDialog {...base} facts={facts} state="idle" acknowledgements={[t("loc.ui.gallery.sample.confirm_ack")]} confirmPhrase={t("loc.ui.gallery.sample.sword")}>
          {body}
        </ConfirmDialog>
      );
  }
}

const LIST_ITEMS: readonly number[] = Array.from({ length: LIST_SIZE }, (_, i) => i + 1);
const listCommon = { label: t("loc.ui.gallery.control.virtual_list"), rowHeightU: 28, heightU: 196, renderRow: (n: number) => <span>{t("loc.ui.gallery.sample.list_row", { n })}</span> };

export function virtualListSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <VirtualList {...listCommon} items={[]} view="loading" />;
    case "empty":
      return <VirtualList {...listCommon} items={[]} view="empty" emptyText={t("loc.ui.gallery.sample.list_empty")} />;
    case "error":
      return <VirtualList {...listCommon} items={[]} view="error" errorText={t("loc.ui.gallery.sample.load_failed")} onRetry={noop} />;
    case "disabled":
      return <VirtualList {...listCommon} items={[]} view="disabled" disabledReason={t("loc.ui.gallery.sample.in_combat")} />;
    default:
      return <VirtualList {...listCommon} items={LIST_ITEMS} view="ready" getKey={(n) => String(n)} />;
  }
}
