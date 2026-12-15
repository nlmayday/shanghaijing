// 角色总览窗口外壳（P2 界面骨架，UI-CHAR-001，04_ux/02 §4.3、§5.2）：PC 三栏——左列角色与八个装备槽，
// 中列属性（当前有效值 / 上限，溢出行），右列所选装备详情。只显示传进来的服务端视图；穿戴、卸下在 P2-C04 接入。
import { useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { hasCopy, lookupCopy, t } from "../../../i18n";
import { tc } from "../../../i18n/character";
import { realmNodeLabel } from "../../../i18n/realm";
import { ArtImage, ItemHoverTip, ItemSlot, ItemTooltip, Window, type WindowProps } from "../../../ui";
import { sectArt } from "../roster/sect-art";
import { WINDOW_SIZE } from "../window-layout";
import { formatAttr, SLOT_SIDES, type AttrRow, type CharacterView, type EquipSlot, type EquippedItem } from "./character-model";
import "./character.css";

/** 窗口尺寸（设计单位）：三栏，默认落点按它避开 HUD。 */
const SIZE = WINDOW_SIZE.character;

export interface CharacterWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly character: CharacterView | null;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  /** 所选装备详情下方的操作区（卸下等资产命令按钮，P2-C04 由 Connected 包装给）；不给则不显示。 */
  readonly renderActions?: (slot: EquipSlot, item: EquippedItem) => ReactNode;
  /** 打开一件装备的详情（选中变化时报一次），调用方发 asset.instance.inspected。 */
  readonly onInspect?: ((instanceId: string) => void) | undefined;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
}

export function CharacterWindow(props: CharacterWindowProps): ReactElement {
  const common = { title: tc("loc.ui.char.title"), initial: props.initial, widthU: SIZE.w, heightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.character === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <CharacterBody character={props.character} renderActions={props.renderActions} onInspect={props.onInspect} />
    </Window>
  );
}

const className = (classId: string): string => {
  const key = `loc.class.${classId}.name`;
  return hasCopy(key) ? lookupCopy(key) : "";
};

interface CharacterBodyProps {
  readonly character: CharacterView;
  readonly renderActions: CharacterWindowProps["renderActions"];
  readonly onInspect: CharacterWindowProps["onInspect"];
}

function CharacterBody({ character, renderActions, onInspect }: CharacterBodyProps): ReactElement {
  const [selected, setSelected] = useState<EquipSlot | null>(null);
  const pick = (slot: EquipSlot): void => {
    const item = character.equipped[slot];
    if (item !== undefined && item.instanceId !== (selected === null ? undefined : character.equipped[selected]?.instanceId)) onInspect?.(item.instanceId);
    setSelected(slot);
  };
  const picked = selected === null ? undefined : character.equipped[selected];
  const portrait = sectArt(character.classId)?.portrait;
  return (
    <div className="char" data-screen="UI-CHAR-001">
      <section className="char__col char__col--figure" aria-label={tc("loc.ui.char.slots")}>
        <header className="char__who">
          <span className="char__name">{character.name}</span>
          <span className="char__meta">
            {className(character.classId)} {realmNodeLabel(character.realmNode)}
          </span>
        </header>
        {/* 左列为角色与八装备槽（04_ux/02 §5.2）：门派半身立绘居中，装备槽分列两侧。 */}
        <div className="char__figure" data-testid="char-slots">
          {SLOT_SIDES.map(({ side, slots }) => (
            <div key={side} className="char__side" data-side={side}>
              {slots.map((slot) => (
                <SlotCell key={slot} slot={slot} item={character.equipped[slot]} active={slot === selected} onPick={() => pick(slot)} />
              ))}
            </div>
          ))}
          <div className="char__portrait">{portrait === undefined ? null : <ArtImage id={portrait} className="char__portrait-img" />}</div>
        </div>
      </section>
      <section className="char__col" aria-label={tc("loc.ui.char.attrs")}>
        <h3 className="char__heading">{tc("loc.ui.char.attrs")}</h3>
        <dl className="char__attrs">
          {character.attrs.map((a) => (
            <Attr key={a.id} attr={a} />
          ))}
        </dl>
      </section>
      <section className="char__col char__col--detail" aria-label={tc("loc.ui.char.detail")} data-testid="char-detail">
        <h3 className="char__heading">{tc("loc.ui.char.detail")}</h3>
        {selected !== null && picked !== undefined ? <Detail slot={selected} item={picked} actions={renderActions?.(selected, picked)} /> : <p className="char__hint">{tc("loc.ui.char.detail_hint")}</p>}
      </section>
    </div>
  );
}

interface SlotCellProps {
  readonly slot: EquipSlot;
  readonly item: EquippedItem | undefined;
  readonly active: boolean;
  readonly onPick: () => void;
}

function SlotCell({ slot, item, active, onPick }: SlotCellProps): ReactElement {
  return (
    <div className="char__slot" data-slot={slot} data-active={active ? true : undefined} title={item?.detail === undefined ? item?.name : undefined}>
      {item === undefined ? (
        <ItemSlot view="empty" />
      ) : (
        <ItemHoverTip tip={item.detail === undefined ? null : { kind: "equipment", detail: item.detail }}>
          <ItemSlot view="ready" item={item} onPress={onPick} {...(item.iconId === undefined ? {} : { iconId: item.iconId })} placeholder={{ category: "equipment", name: item.name }} />
        </ItemHoverTip>
      )}
      <span className="char__slot-name">{tc(`loc.item.slot.${slot}`)}</span>
    </div>
  );
}

/** 升降标记保留的时长，与 tokens.css 的 --dur-flash 一致。 */
const FLASH_MS = 1000;
type Change = "up" | "down";

/** 数值比上次升或降时返回标记，FLASH_MS 后清掉；首次显示不标。 */
function useChange(score: number): Change | null {
  const prev = useRef(score);
  const [change, setChange] = useState<Change | null>(null);
  useEffect(() => {
    if (score === prev.current) return undefined;
    setChange(score > prev.current ? "up" : "down");
    prev.current = score;
    const timer = setTimeout(() => setChange(null), FLASH_MS);
    return () => clearTimeout(timer);
  }, [score]);
  return change;
}

function Attr({ attr }: { readonly attr: AttrRow }): ReactElement {
  const change = useChange(attr.effective + (attr.max ?? 0));
  const value = attr.max === undefined ? formatAttr(attr.effective, attr.unit) : tc("loc.ui.char.range", { min: formatAttr(attr.effective, attr.unit), max: formatAttr(attr.max, attr.unit) });
  return (
    <>
      <div className="char__attr" data-testid={`char-attr-${attr.id}`}>
        <dt>{tc(`loc.ui.char.attr.${attr.id}`)}</dt>
        <dd data-change={change ?? undefined}>{attr.cap === null ? value : `${value} / ${formatAttr(attr.cap, attr.unit)}`}</dd>
      </div>
      {attr.overflow > 0 ? (
        <div className="char__attr char__attr--overflow" data-testid={`char-attr-${attr.id}-overflow`}>
          <dt />
          <dd>{tc("loc.ui.char.overflow", { value: formatAttr(attr.overflow, attr.unit) })}</dd>
        </div>
      ) : null}
    </>
  );
}

function Detail({ slot, item, actions }: { readonly slot: EquipSlot; readonly item: EquippedItem; readonly actions: ReactNode }): ReactElement {
  if (item.detail !== undefined) {
    return (
      <div className="char__item char__item--full" data-quality={item.quality}>
        <ItemTooltip view="ready" item={item.detail} />
        <span>{tc("loc.ui.char.detail_slot", { slot: tc(`loc.item.slot.${slot}`) })}</span>
        {actions}
      </div>
    );
  }
  return (
    <div className="char__item" data-quality={item.quality}>
      <span className="char__item-name">{item.name}</span>
      <span className="char__item-quality">{t(`loc.ui.quality.${item.quality}`)}</span>
      <span>{tc("loc.ui.char.detail_slot", { slot: tc(`loc.item.slot.${slot}`) })}</span>
      {item.bound ? <span>{tc("loc.ui.char.detail_bound")}</span> : null}
      {actions}
    </div>
  );
}
