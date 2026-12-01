// 角色总览窗口外壳（P2 界面骨架，UI-CHAR-001，04_ux/02 §4.3、§5.2）：PC 三栏——左列角色与八个装备槽，
// 中列属性（当前有效值 / 上限，溢出行），右列所选装备详情。只显示传进来的服务端视图；穿戴、卸下在 P2-C04 接入。
import { useState, type ReactElement } from "react";
import { hasCopy, lookupCopy, t } from "../../../i18n";
import { tc } from "../../../i18n/character";
import { realmNodeLabel } from "../../../i18n/realm";
import { ItemSlot, Window, type WindowProps } from "../../../ui";
import { EQUIP_SLOTS, formatAttr, type AttrRow, type CharacterView, type EquipSlot, type EquippedItem } from "./character-model";
import "./character.css";

/** 窗口宽度（设计单位，HUD 的 1280×720 设计视口）：三栏。 */
const WIDTH_U = 700;

export interface CharacterWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly character: CharacterView | null;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
}

export function CharacterWindow(props: CharacterWindowProps): ReactElement {
  const common = { title: tc("loc.ui.char.title"), initial: props.initial, widthU: WIDTH_U, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.character === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <CharacterBody character={props.character} />
    </Window>
  );
}

const className = (classId: string): string => {
  const key = `loc.class.${classId}.name`;
  return hasCopy(key) ? lookupCopy(key) : "";
};

function CharacterBody({ character }: { readonly character: CharacterView }): ReactElement {
  const [selected, setSelected] = useState<EquipSlot | null>(null);
  const picked = selected === null ? undefined : character.equipped[selected];
  return (
    <div className="char" data-screen="UI-CHAR-001">
      <section className="char__col char__col--slots" aria-label={tc("loc.ui.char.slots")}>
        <header className="char__who">
          <span className="char__name">{character.name}</span>
          <span className="char__meta">
            {className(character.classId)} {realmNodeLabel(character.realmNode)}
          </span>
        </header>
        <div className="char__slots" data-testid="char-slots">
          {EQUIP_SLOTS.map((slot) => (
            <SlotCell key={slot} slot={slot} item={character.equipped[slot]} active={slot === selected} onPick={() => setSelected(slot)} />
          ))}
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
        {selected !== null && picked !== undefined ? <Detail slot={selected} item={picked} /> : <p className="char__hint">{tc("loc.ui.char.detail_hint")}</p>}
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
    <div className="char__slot" data-slot={slot} data-active={active ? true : undefined}>
      {item === undefined ? <ItemSlot view="empty" /> : <ItemSlot view="ready" item={item} onPress={onPick} />}
      <span className="char__slot-text">
        <span className="char__slot-name">{tc(`loc.item.slot.${slot}`)}</span>
        {item === undefined ? null : <span className="char__slot-item">{item.name}</span>}
      </span>
    </div>
  );
}

function Attr({ attr }: { readonly attr: AttrRow }): ReactElement {
  const value = formatAttr(attr.effective, attr.unit);
  return (
    <>
      <div className="char__attr" data-testid={`char-attr-${attr.id}`}>
        <dt>{tc(`loc.ui.char.attr.${attr.id}`)}</dt>
        <dd>{attr.cap === null ? value : `${value} / ${formatAttr(attr.cap, attr.unit)}`}</dd>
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

function Detail({ slot, item }: { readonly slot: EquipSlot; readonly item: EquippedItem }): ReactElement {
  return (
    <div className="char__item" data-quality={item.quality}>
      <span className="char__item-name">{item.name}</span>
      <span className="char__item-quality">{t(`loc.ui.quality.${item.quality}`)}</span>
      <span>{tc("loc.ui.char.detail_slot", { slot: tc(`loc.item.slot.${slot}`) })}</span>
      {item.bound ? <span>{tc("loc.ui.char.detail_bound")}</span> : null}
    </div>
  );
}
