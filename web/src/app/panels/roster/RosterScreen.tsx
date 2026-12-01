import type { ReactElement } from "react";
import type { CharacterSummary } from "../../../gen/shj/v1/account_pb";
import { lookupCopy, t } from "../../../i18n";
import type { AccountError, RosterState } from "../../../state/account";
import { ArtImage, Button, Frame, StateView } from "../../../ui";
import { KeyArtBackdrop } from "../../account/KeyArtBackdrop";
import { classView, mapName, realmNodeName } from "./roster-data";
import { sectArt } from "./sect-art";
import { trd } from "../../../i18n/role-delete";
import type { RoleCommand, RoleLifecycle } from "./role-delete-model";
import { RoleRecycle } from "./RoleRecycle";
import "./roster.css";
import "./roster-skin.css";

export const ROSTER_SCREEN_ID = "UI-ROLE-001";

/** 删除与恢复（P2-C11，UI-ROLE-003）：服务端给的每个角色的生命周期视图与命令状态。不给时不显示删除入口（账号合同未接）。 */
export interface RosterLifecycle {
  readonly roles: Readonly<Record<string, RoleLifecycle>>;
  readonly restoring: Readonly<Record<string, RoleCommand>>;
  readonly now: () => number;
  /** 点角色卡上的“删除角色”：调用方取服务端的删除视图后打开确认框。 */
  readonly onDelete: (characterId: string) => void;
  readonly onRestore: (characterId: string, requestId: string) => void;
}

export interface RosterScreenProps {
  readonly roster: RosterState;
  /** 正在换连接票据的角色 ID。 */
  readonly selectingId: string | null;
  /** 上一次进入失败的角色与原因：该角色卡显示恢复入口。 */
  readonly enterFailure: { readonly characterId: string; readonly error: Pick<AccountError, "copyKey"> } | null;
  readonly onEnter: (characterId: string) => void;
  readonly onCreate: () => void;
  readonly onRetry: () => void;
  readonly onLogout: () => void;
  readonly lifecycle?: RosterLifecycle;
}

const pad = (n: number): string => String(n).padStart(2, "0");

function formatLogin(ms: number): string {
  if (ms <= 0) return t("loc.ui.role.never_entered");
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

interface CardProps {
  readonly character: CharacterSummary;
  readonly selectingId: string | null;
  readonly failure: Pick<AccountError, "copyKey"> | null;
  readonly onEnter: (characterId: string) => void;
  readonly lifecycle: RosterLifecycle | undefined;
}

const IDLE: RoleCommand = { state: "idle" };

function DeleteEntry({ id, lifecycle, busy }: { readonly id: string; readonly lifecycle: RosterLifecycle; readonly busy: boolean }): ReactElement {
  return (
    <button type="button" className="role-card__delete" aria-disabled={busy} onClick={() => (busy ? undefined : lifecycle.onDelete(id))}>
      {trd("loc.ui.role_del.open")}
    </button>
  );
}

function EnterButton({ id, selectingId, recover, onEnter }: { readonly id: string; readonly selectingId: string | null; readonly recover: boolean; readonly onEnter: () => void }): ReactElement {
  const label = recover ? t("loc.ui.role.recover") : t("loc.ui.role.enter");
  if (selectingId === id) return <Button state="pending" label={label} onPress={onEnter} />;
  if (selectingId === null) return <Button state="idle" label={label} onPress={onEnter} />;
  return <Button state="disabled" disabledReason={t("loc.ui.role.busy_reason")} label={label} onPress={onEnter} />;
}

function RoleCard({ character, selectingId, failure, onEnter, lifecycle }: CardProps): ReactElement {
  const id = character.characterId;
  const press = (): void => onEnter(id);
  const idle = selectingId === null;
  const art = sectArt(character.classId);
  const life = lifecycle?.roles[id];
  const pending = lifecycle !== undefined && life?.state === "pending_delete" ? { lifecycle, life } : null;
  return (
    <Frame as="li" className="role-card" data-testid={`role-card-${id}`} data-sect={art?.tone} data-life={life?.state}>
      <div className="role-card__art" aria-hidden="true">
        {art !== null ? <ArtImage id={art.portrait} className="role-card__portrait" /> : null}
        {art !== null ? <ArtImage id={art.emblem} className="role-card__emblem" /> : null}
      </div>
      <h3 className="role-card__name">{character.name}</h3>
      {character.online ? <span className="role-card__tag">{t("loc.ui.role.online")}</span> : null}
      <p className="role-card__line">
        <span>{classView(character.classId).name}</span>
        <span>{realmNodeName(character.realmNode)}</span>
      </p>
      <dl className="role-card__facts">
        <dt>{t("loc.ui.role.last_map")}</dt>
        <dd>{mapName(character.lastMapId)}</dd>
        <dt>{t("loc.ui.role.last_login")}</dt>
        <dd>{formatLogin(Number(character.lastLoginUnixMs))}</dd>
      </dl>
      {failure !== null ? (
        <p className="role-card__error" role="alert">
          {lookupCopy(failure.copyKey)}
        </p>
      ) : null}
      {pending !== null ? (
        <RoleRecycle characterId={id} purgeAtMs={pending.life.purgeAtMs} restoreBlock={pending.life.restoreBlock} command={pending.lifecycle.restoring[id] ?? IDLE} now={pending.lifecycle.now} onRestore={pending.lifecycle.onRestore} />
      ) : (
        <EnterButton id={id} selectingId={selectingId} recover={failure !== null} onEnter={press} />
      )}
      {lifecycle !== undefined && pending === null ? <DeleteEntry id={id} lifecycle={lifecycle} busy={!idle} /> : null}
    </Frame>
  );
}

// UI-ROLE-001 角色选择：每个槽一张角色卡或一个“创建”入口。删除与恢复入口（P2-C11）只在给了生命周期视图时显示。
export function RosterScreen(props: RosterScreenProps): ReactElement {
  const { roster, selectingId, enterFailure } = props;
  let body: ReactElement;
  if (roster.status === "idle" || roster.status === "loading") {
    body = <StateView state={{ view: "loading" }} />;
  } else if (roster.status === "error") {
    body = <StateView state={{ view: "error", errorText: lookupCopy(roster.error.copyKey), onRetry: props.onRetry }} />;
  } else {
    const empty = Math.max(0, roster.slotCount - roster.characters.length);
    body = (
      <ul className="role-slots">
        {roster.characters.map((c) => (
          <RoleCard
            key={c.characterId}
            character={c}
            selectingId={selectingId}
            failure={enterFailure?.characterId === c.characterId ? enterFailure.error : null}
            onEnter={props.onEnter}
            lifecycle={props.lifecycle}
          />
        ))}
        {Array.from({ length: empty }, (_, i) => (
          <li key={`empty-${i}`} className="role-slot role-slot--empty">
            {selectingId === null ? (
              <Button state="idle" variant="secondary" label={t("loc.ui.role.create_slot")} onPress={props.onCreate} />
            ) : (
              <Button
                state="disabled"
                variant="secondary"
                disabledReason={t("loc.ui.role.busy_reason")}
                label={t("loc.ui.role.create_slot")}
                onPress={props.onCreate}
              />
            )}
          </li>
        ))}
      </ul>
    );
  }
  return (
    <main className="role-screen" data-screen={ROSTER_SCREEN_ID}>
      <KeyArtBackdrop variant="dim" />
      <header className="role-screen__bar">
        <h1 className="role-screen__title">{t("loc.ui.role.title")}</h1>
        <button type="button" className="role-screen__logout" onClick={props.onLogout}>
          {t("loc.ui.role.logout")}
        </button>
      </header>
      {body}
    </main>
  );
}
