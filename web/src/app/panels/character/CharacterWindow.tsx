// 角色总览窗口（UI-CHAR-001，04_ux/02 §4.3、§5.2；窗口规格 2–6）：两栏——左列角色与八个装备槽，右列属性
// （当前有效值 / 上限，溢出行）。看装备详情靠悬停提示；右键或双击已穿戴的装备卸下（总指挥 2026-12-16 去掉详情栏）。
import { useEffect, useRef, useState, type ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { tc } from "../../../i18n/character";
import { realmNodeLabel } from "../../../i18n/realm";
import { ArtImage, Button, ItemHoverTip, ItemSlot, Window, type WindowProps } from "../../../ui";
import { sectArt } from "../roster/sect-art";
import { WINDOW_SIZE } from "../window-layout";
import { formatAttr, SLOT_SIDES, type AttrRow, type CharacterView, type EquipSlot, type EquippedItem } from "./character-model";
import "./character.css";

/** 窗口尺寸（设计单位）：两栏，默认落点按它避开 HUD。 */
const SIZE = WINDOW_SIZE.character;

export interface CharacterWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly character: CharacterView | null;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  /** 右键或双击已穿戴的装备：报告卸下意图（P2-C04 由 Connected 发资产命令）。 */
  readonly onUnequip?: (slot: EquipSlot, item: EquippedItem) => void;
  /** 最近一次卸下被拒的原因（服务端原因码对应的文案）；就地显示一行，可收起。 */
  readonly notice?: string | undefined;
  readonly onDismissNotice?: () => void;
  /** 打开一件装备的详情（选中变化时报一次），调用方发 asset.instance.inspected。 */
  readonly onInspect?: ((instanceId: string) => void) | undefined;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
}

export function CharacterWindow(props: CharacterWindowProps): ReactElement {
  const common = { title: tc("loc.ui.char.title"), help: tc("loc.ui.char.help"), initial: props.initial, memoryKey: "character", widthU: SIZE.w, heightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.character === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <CharacterBody character={props.character} onUnequip={props.onUnequip} onInspect={props.onInspect} />
      {props.notice === undefined ? null : <Notice text={props.notice} onDismiss={props.onDismissNotice} />}
    </Window>
  );
}

const className = (classId: string): string => {
  const key = `loc.class.${classId}.name`;
  return hasCopy(key) ? lookupCopy(key) : "";
};

interface CharacterBodyProps {
  readonly character: CharacterView;
  readonly onUnequip: CharacterWindowProps["onUnequip"];
  readonly onInspect: CharacterWindowProps["onInspect"];
}

function CharacterBody({ character, onUnequip, onInspect }: CharacterBodyProps): ReactElement {
  const [selected, setSelected] = useState<EquipSlot | null>(null);
  const pick = (slot: EquipSlot): void => {
    const item = character.equipped[slot];
    if (item !== undefined && item.instanceId !== (selected === null ? undefined : character.equipped[selected]?.instanceId)) onInspect?.(item.instanceId);
    setSelected(slot);
  };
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
                <SlotCell key={slot} slot={slot} item={character.equipped[slot]} active={slot === selected} onPick={() => pick(slot)} onUnequip={onUnequip} />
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
    </div>
  );
}

interface SlotCellProps {
  readonly slot: EquipSlot;
  readonly item: EquippedItem | undefined;
  readonly active: boolean;
  readonly onPick: () => void;
  readonly onUnequip: CharacterWindowProps["onUnequip"];
}

function SlotCell({ slot, item, active, onPick, onUnequip }: SlotCellProps): ReactElement {
  const unequip = item === undefined || onUnequip === undefined ? undefined : (): void => onUnequip(slot, item);
  return (
    <div className="char__slot" data-slot={slot} data-active={active ? true : undefined} title={item?.detail === undefined ? item?.name : undefined}>
      {item === undefined ? (
        <ItemSlot view="empty" />
      ) : (
        <ItemHoverTip tip={item.detail === undefined ? null : { kind: "equipment", detail: item.detail }}>
          <ItemSlot view="ready" item={item} onPress={onPick} {...(unequip === undefined ? {} : { onContextMenu: unequip, onDoubleClick: unequip })} {...(item.iconId === undefined ? {} : { iconId: item.iconId })} placeholder={{ category: "equipment", name: item.name }} />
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

function Notice({ text, onDismiss }: { readonly text: string; readonly onDismiss: (() => void) | undefined }): ReactElement {
  return (
    <div className="char__notice" role="alert" data-testid="char-notice">
      <span>{text}</span>
      {onDismiss === undefined ? null : <Button label={tc("loc.ui.char.notice_dismiss")} state="idle" variant="secondary" hideNote onPress={onDismiss} />}
    </div>
  );
}
