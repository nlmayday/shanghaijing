import { useState, type DragEvent, type ReactElement, type ReactNode } from "react";
import { t } from "../i18n";
import { cssNumbers, cssVars } from "./css-vars";
import type { ResourceId } from "../assets/manifest";
import { Icon } from "./Icon";
import { encodeItemDrag, ITEM_DRAG_TYPE, type ItemDragPayload } from "./item-drag";
import type { ItemGlyphCategory, QualityId } from "./types";
import "./shared.css";
import "./item-slot.css";

export interface SlotItem {
  readonly name: string;
  /** 品阶；null 表示服务端还没给（模板数据未录入），不画品阶色框与标记。 */
  readonly quality: QualityId | null;
  readonly count?: number;
  /** 名称拿不到、显示兜底名（“未鉴定物品”）：右下淡灰角标。 */
  readonly unnamed?: boolean;
  /** 阶数（分阶的材料与药品，1 起）；没有阶数不画角标。 */
  readonly tier?: number;
  readonly bound?: boolean;
  readonly locked?: boolean;
  /** 服务端标记为待处理（命令进行中、等待结算）的实例。 */
  readonly pending?: boolean;
  /** 新获得、还没查看过。 */
  readonly isNew?: boolean;
  /** 冷却中（药品共享冷却）：剩余与总时长，毫秒，由调用方按服务端到期时刻算好。 */
  readonly cooldown?: { readonly leftMs: number; readonly totalMs: number };
}

const MS_PER_S = 1000;
const coolingSeconds = (item: SlotItem): number | null => (item.cooldown !== undefined && item.cooldown.leftMs > 0 ? Math.ceil(item.cooldown.leftMs / MS_PER_S) : null);

/** 没有图标时的占位（总指挥 2026-12-14）：有类别画类别字，没有画名称首字。 */
export interface SlotPlaceholder {
  readonly category?: ItemGlyphCategory;
  readonly name: string;
}

/** 占位字：类别字来自文案表；类别未知时取名称的第一个字（按码点，不拆代理对）。 */
export function placeholderGlyph(p: SlotPlaceholder): string {
  return p.category !== undefined ? t(`loc.ui.item.glyph.${p.category}`) : ([...p.name][0] ?? "");
}

function Glyph({ placeholder }: { readonly placeholder: SlotPlaceholder }): ReactElement {
  return (
    <span className="ui-slot__glyph" data-placeholder aria-hidden="true">
      {placeholderGlyph(placeholder)}
    </span>
  );
}

interface SlotIconProps {
  readonly icon: ReactNode;
  readonly iconId: ResourceId | undefined;
  readonly name: string;
  readonly placeholder: SlotPlaceholder | undefined;
}

/** 格子里的图：给了 icon 用 icon；给了 iconId 画图标、图未就绪时画占位字；都没有时只画占位字。 */
function SlotIcon({ icon, iconId, name, placeholder }: SlotIconProps): ReactElement | null {
  const glyph = placeholder === undefined ? undefined : <Glyph placeholder={placeholder} />;
  if (icon) return <span className="ui-slot__icon">{icon}</span>;
  if (iconId !== undefined) {
    return (
      <span className="ui-slot__icon">
        <Icon id={iconId} label={name} {...(glyph === undefined ? {} : { fallback: glyph })} />
      </span>
    );
  }
  return glyph ?? null;
}

interface SlotBase {
  readonly icon?: ReactNode;
  /** 没有 icon 时画的占位；有 icon 时不画。空格不画。 */
  readonly placeholder?: SlotPlaceholder;
  /** 物品图标资源 ID（服务端 icon_asset_id）：图就绪前与清单里没有时画占位字。给了 icon 时以 icon 为准。 */
  readonly iconId?: ResourceId;
  readonly onPress?: () => void;
  /** 多选里已选中（例如商店停靠背包里将出售的物品）；给了才是可切换的选择格（aria-pressed）。 */
  readonly picked?: boolean;
  /** 拖放用的格 ID（P1-C19）；和 onMoveItem 一起给时，这格可拖起（有物品且未锁定）、可放入。 */
  readonly slotId?: string;
  /** 把物品从一格拖到另一格：只报告意图，移动是否成立由服务端判定。 */
  readonly onMoveItem?: (fromSlotId: string, toSlotId: string) => void;
  /** 鼠标移到这格上（例如清除“新获得”标记）。 */
  readonly onHover?: () => void;
  /** 右键（或菜单键）：只在有物品的格上报告，坐标为视口像素；浏览器自带菜单被拦下。 */
  readonly onContextMenu?: (at: { readonly x: number; readonly y: number }) => void;
  /** 双击有物品的格（例如双击消耗品使用）。 */
  readonly onDoubleClick?: () => void;
  /** 拖起时一并带出的物品身份（P2-C17，快捷栏等其他面板据此判断能不能放）；不影响格间移动。 */
  readonly dragItem?: ItemDragPayload;
}

const DRAG_TYPE = "application/x-shj-slot";

interface DragHandlers {
  readonly draggable: boolean;
  readonly over: boolean;
  readonly handlers: Partial<Record<"onDragStart" | "onDragEnter" | "onDragOver" | "onDragLeave" | "onDrop", (e: DragEvent<HTMLButtonElement>) => void>>;
}

// 原生拖放：拖起时记下来源格 ID，放下时报告“从哪格到哪格”；拖入时高亮目标格。
function useSlotDrag(props: ItemSlotProps): DragHandlers {
  const [over, setOver] = useState(false);
  const { slotId, onMoveItem } = props;
  if (slotId === undefined || onMoveItem === undefined) return { draggable: false, over: false, handlers: {} };
  const draggable = props.view === "ready" && props.item.locked !== true;
  const accept = (e: DragEvent<HTMLButtonElement>): void => {
    e.preventDefault();
    setOver(true);
  };
  return {
    draggable,
    over,
    handlers: {
      onDragStart: (e) => {
        e.dataTransfer.setData(DRAG_TYPE, slotId);
        if (props.dragItem !== undefined) e.dataTransfer.setData(ITEM_DRAG_TYPE, encodeItemDrag(props.dragItem));
        e.dataTransfer.effectAllowed = "move";
      },
      onDragEnter: accept,
      onDragOver: accept,
      onDragLeave: () => setOver(false),
      onDrop: (e) => {
        e.preventDefault();
        setOver(false);
        const from = e.dataTransfer.getData(DRAG_TYPE);
        if (from !== "" && from !== slotId) onMoveItem(from, slotId);
      },
    },
  };
}

export type ItemSlotProps = SlotBase &
  (
    | { readonly view: "loading" | "empty" }
    | { readonly view: "ready"; readonly item: SlotItem }
    | { readonly view: "error"; readonly errorText?: string }
    | { readonly view: "disabled"; readonly disabledReason: string; readonly item?: SlotItem }
  );

const qualityLabel = (q: QualityId): string => t(`loc.ui.quality.${q}`);
type TierDigit = 1 | 2 | 3 | 4 | 5;
const isTierDigit = (n: number): n is TierDigit => Number.isInteger(n) && n >= 1 && n <= 5;
/** 角标上的阶数（loc.ui.item.tier.1–5，阿拉伯数字，总指挥 2026-12-28）；超出时照写数字。 */
const tierText = (tier: number): string => (isTierDigit(tier) ? t(`loc.ui.item.tier.${tier}`) : String(tier));
/** 无障碍名称里的全称“三阶”（loc.ui.item.tier_full.1–5）。 */
const tierFullText = (tier: number): string => (isTierDigit(tier) ? t(`loc.ui.item.tier_full.${tier}`) : String(tier));

function describe(props: ItemSlotProps): string {
  switch (props.view) {
    case "loading":
      return t("loc.ui.common.loading");
    case "empty":
      return t("loc.ui.item.empty_slot");
    case "error":
      return props.errorText ?? t("loc.ui.item.load_failed");
    case "disabled":
      return props.disabledReason;
    case "ready": {
      const { item } = props;
      const parts = item.quality === null ? [item.name] : [item.name, qualityLabel(item.quality)];
      if (item.tier !== undefined) parts.push(t("loc.ui.item.tier_label", { tier: tierFullText(item.tier) }));
      if (item.bound) parts.push(t("loc.ui.item.bound_badge"));
      if (item.locked) parts.push(t("loc.ui.item.locked"));
      if (item.pending) parts.push(t("loc.ui.item.pending"));
      if (item.isNew) parts.push(t("loc.ui.item.new"));
      if (item.unnamed) parts.push(t("loc.ui.item.unnamed"));
      const cd = coolingSeconds(item);
      if (cd !== null) parts.push(t("loc.ui.item.cooldown", { seconds: cd }));
      return parts.join(" ");
    }
  }
}

// 标记都是界面叠层，不画进图标（03_content/13 §6.1），并尽量少遮图标（图标主体至少露出七成，总指挥 2026-12-02）：
// 只有“绑”是右上角的文字角标；“新”是左上角品阶标记旁的小圆点；“待处理”是格子状态（虚线边框、灰色遮罩、右下小标记）。
function SlotBadges({ item }: { readonly item: SlotItem }): ReactElement {
  return (
    <>
      {item.bound ? (
        <span className="ui-slot__badge ui-slot__badge--bound" data-badge="bound" aria-hidden="true">
          {t("loc.ui.item.bound_badge")}
        </span>
      ) : null}
      {item.isNew ? <span className="ui-slot__dot" data-badge="new" aria-hidden="true" /> : null}
      {item.pending ? <span className="ui-slot__pending" data-badge="pending" aria-hidden="true" /> : null}
      {item.tier !== undefined ? (
        <span className="ui-slot__badge ui-slot__badge--tier" data-badge="tier" aria-hidden="true">
          {tierText(item.tier)}
        </span>
      ) : null}
      {item.unnamed ? (
        <span className="ui-slot__badge ui-slot__badge--unnamed" data-badge="unnamed" aria-hidden="true">
          {t("loc.ui.item.unnamed_badge")}
        </span>
      ) : null}
    </>
  );
}

// 物品格：品阶同时用颜色、边框纹样与形状标识（04_ux/02 §10），绑定、锁定、待处理、新获得用角标。
export function ItemSlot(props: ItemSlotProps): ReactElement {
  const item = props.view === "ready" || props.view === "disabled" ? props.item : undefined;
  const style =
    item && item.quality !== null
    ? cssVars({
        "--slot-color": `var(--q-${item.quality})`,
        "--slot-border": `var(--q-${item.quality}-border)`,
      })
    : undefined;
  const label = describe(props);
  const drag = useSlotDrag(props);
  return (
    <button
      type="button"
      className="ui-slot"
      draggable={drag.draggable ? true : undefined}
      data-drop-over={drag.over ? true : undefined}
      {...drag.handlers}
      data-state={props.view}
      data-quality={item?.quality ?? undefined}
      data-pending={item?.pending ? true : undefined}
      data-picked={props.picked === true ? true : undefined}
      aria-pressed={props.picked}
      style={style}
      aria-label={label}
      aria-busy={props.view === "loading"}
      aria-disabled={props.view === "disabled" || props.view === "loading"}
      title={props.view === "disabled" ? props.disabledReason : undefined}
      onClick={props.view === "ready" ? props.onPress : undefined}
      onPointerEnter={props.onHover}
      onDoubleClick={item && props.onDoubleClick ? props.onDoubleClick : undefined}
      onContextMenu={
        item && props.onContextMenu
          ? (e) => {
              e.preventDefault();
              props.onContextMenu?.({ x: e.clientX, y: e.clientY });
            }
          : undefined
      }
    >
      <SlotIcon icon={props.icon} iconId={item ? props.iconId : undefined} name={item?.name ?? ""} placeholder={item ? props.placeholder : undefined} />
      {/* 品阶形状标记：凡品是默认档不画，灵品以上贴在边框左上角（总指挥 2026-12-16）。 */}
      {item && item.quality !== null && item.quality !== "fan" ? (
        <span
          className="ui-slot__mark"
          data-mark="quality"
          style={cssVars({ "--mark-shape": `var(--q-${item.quality}-mark)` })}
          aria-hidden="true"
        />
      ) : null}
      {item?.count !== undefined && item.count > 1 ? <span className="ui-slot__count">{item.count}</span> : null}
      {item ? <SlotBadges item={item} /> : null}
      {item?.locked ? <span className="ui-slot__lock" data-badge="locked" aria-hidden="true" /> : null}
      {item ? <SlotCooldown item={item} /> : null}
      {props.view === "error" ? <span className="ui-slot__error" aria-hidden="true" /> : null}
    </button>
  );
}

/** 冷却遮罩：按剩余比例（--cd，0 到 1）从顶部起顺时针消退，剩余秒数叠在中央（与技能键同一种表达）。 */
function SlotCooldown({ item }: { readonly item: SlotItem }): ReactElement | null {
  const seconds = coolingSeconds(item);
  if (seconds === null || item.cooldown === undefined) return null;
  const ratio = item.cooldown.totalMs > 0 ? Math.min(1, item.cooldown.leftMs / item.cooldown.totalMs) : 1;
  return (
    <span className="ui-slot__cd" data-badge="cooldown" aria-hidden="true" style={cssNumbers({ "--cd": Math.round(ratio * 100) / 100 })}>
      {seconds}
    </span>
  );
}
