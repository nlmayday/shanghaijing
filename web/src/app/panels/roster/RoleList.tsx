import type { ReactElement } from "react";
import type { CharacterSummary } from "../../../gen/shj/v1/account_pb";
import { t } from "../../../i18n";
import { ArtImage, Frame } from "../../../ui";
import { realmNodeName } from "./roster-data";
import { RoleRecycle } from "./RoleRecycle";
import type { RosterLifecycle } from "./RosterScreen";
import { sectArt } from "./sect-art";
import "./roster-list.css";

const IDLE = { state: "idle" } as const;

interface RowProps {
  readonly character: CharacterSummary;
  readonly selected: boolean;
  /** 正在进入世界：整列禁用。 */
  readonly locked: boolean;
  readonly lifecycle: RosterLifecycle | undefined;
  readonly onSelect: (characterId: string) => void;
}

// 角色列表的一行：头像（立绘取头部）、名字、境界；选中项金框。回收期角色在行内显示倒计时与恢复。
export function RoleRow({ character, selected, locked, lifecycle, onSelect }: RowProps): ReactElement {
  const id = character.characterId;
  const art = sectArt(character.classId);
  const life = lifecycle?.roles[id];
  const recycling = lifecycle !== undefined && life?.state === "pending_delete" ? { lifecycle, life } : null;
  return (
    <Frame
      as="li"
      className="role-row"
      data-testid={`role-card-${id}`}
      data-sect={art?.tone}
      data-selected={selected}
      data-disabled={locked}
      data-life={life?.state}
      onClick={() => (locked ? undefined : onSelect(id))}
    >
      <button type="button" className="role-row__main" aria-pressed={selected} aria-disabled={locked}>
        <span className="role-row__avatar" aria-hidden="true">
          {art !== null ? <ArtImage id={art.portrait} className="role-row__avatar-img ui-art--face" /> : null}
          {art !== null ? (
            <span className="role-row__emblem">
              <ArtImage id={art.emblem} className="role-row__emblem-img" />
            </span>
          ) : null}
        </span>
        <span className="role-row__body">
          <span className="role-row__name">{character.name}</span>
          <span className="role-row__line">{realmNodeName(character.realmNode)}</span>
        </span>
        {character.online ? <span className="role-row__tag">{t("loc.ui.role.online")}</span> : null}
      </button>
      {recycling !== null ? (
        <RoleRecycle
          characterId={id}
          purgeAtMs={recycling.life.purgeAtMs}
          restoreBlock={recycling.life.restoreBlock}
          command={recycling.lifecycle.restoring[id] ?? IDLE}
          now={recycling.lifecycle.now}
          onRestore={recycling.lifecycle.onRestore}
        />
      ) : null}
    </Frame>
  );
}

interface SlotProps {
  readonly index: number;
  readonly locked: boolean;
  readonly onCreate: () => void;
}

// 空槽：虚线框，写序号；点一下进入创建页（右下“创建角色”是同一个入口）。
export function EmptySlotRow({ index, locked, onCreate }: SlotProps): ReactElement {
  return (
    <li className="role-row role-row--empty" data-disabled={locked} onClick={() => (locked ? undefined : onCreate())}>
      <span className="role-row__slot">{t("loc.ui.role.slot_empty", { n: index })}</span>
    </li>
  );
}
