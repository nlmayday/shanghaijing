import { useEffect, useState, type ReactElement } from "react";
import type { CharacterSummary } from "../../../gen/shj/v1/account_pb";
import { lookupCopy, t } from "../../../i18n";
import { trd } from "../../../i18n/role-delete";
import type { AccountError, RosterState } from "../../../state/account";
import { Button, Frame, StateView } from "../../../ui";
import { KeyArtBackdrop } from "../../account/KeyArtBackdrop";
import { motionAttrs, useMotionState } from "../../account/useMotionState";
import type { RoleCommand, RoleLifecycle } from "./role-delete-model";
import { EmptySlotRow, RoleRow } from "./RoleList";
import { RoleInfo } from "./RoleInfo";
import { RoleShowcase } from "./RoleShowcase";
import "./roster.css";
import "./roster-skin.css";

export const ROSTER_SCREEN_ID = "UI-ROLE-001";

/** 删除与恢复（P2-C11，UI-ROLE-003）：服务端给的每个角色的生命周期视图与命令状态。不给时不显示删除入口（账号合同未接）。 */
export interface RosterLifecycle {
  readonly roles: Readonly<Record<string, RoleLifecycle>>;
  readonly restoring: Readonly<Record<string, RoleCommand>>;
  readonly now: () => number;
  /** 点“删除角色”：调用方取服务端的删除视图后打开确认框。 */
  readonly onDelete: (characterId: string) => void;
  readonly onRestore: (characterId: string, requestId: string) => void;
}

export interface RosterScreenProps {
  /** 刚才进入世界的角色（世界页刷新后回选角时默认选中它）；不在列表里就照旧选最近登录的。 */
  readonly preferredId?: string | null;
  readonly roster: RosterState;
  /** 正在换连接票据的角色 ID。 */
  readonly selectingId: string | null;
  /** 上一次进入失败的角色与原因：该角色显示恢复入口。 */
  readonly enterFailure: { readonly characterId: string; readonly error: Pick<AccountError, "copyKey"> } | null;
  readonly onEnter: (characterId: string) => void;
  readonly onCreate: () => void;
  readonly onRetry: () => void;
  readonly onLogout: () => void;
  readonly lifecycle?: RosterLifecycle;
}

/** 最近登录的角色；没有登录记录时取第一个。 */
function latest(characters: readonly CharacterSummary[]): CharacterSummary | null {
  return characters.reduce<CharacterSummary | null>((best, c) => (best === null || c.lastLoginUnixMs > best.lastLoginUnixMs ? c : best), null);
}

const TEXT_TARGETS = new Set(["INPUT", "TEXTAREA", "SELECT", "BUTTON", "A"]);

interface Keys {
  readonly ids: readonly string[];
  readonly selectedId: string | null;
  readonly locked: boolean;
  readonly canEnter: boolean;
  readonly pick: (id: string) => void;
  readonly onEnter: () => void;
  readonly onLogout: () => void;
}

// 键盘：上下键换角色，Enter 进入，Esc 返回登录（有对话框打开时 Esc 留给对话框）。
function useRosterKeys(k: Keys): void {
  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      if (k.locked) return;
      const target = e.target instanceof HTMLElement ? e.target : null;
      if (e.key === "ArrowUp" || e.key === "ArrowDown") {
        const at = k.ids.indexOf(k.selectedId ?? "");
        const next = k.ids[at + (e.key === "ArrowDown" ? 1 : -1)];
        if (next !== undefined) k.pick(next);
      } else if (e.key === "Enter" && k.canEnter && (target === null || !TEXT_TARGETS.has(target.tagName))) {
        k.onEnter();
      } else if (e.key === "Escape" && document.querySelector('[role="dialog"]') === null) {
        k.onLogout();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [k]);
}

interface FooterProps {
  readonly selected: CharacterSummary | null;
  readonly selectingId: string | null;
  readonly recycling: boolean;
  readonly failure: Pick<AccountError, "copyKey"> | null;
  readonly lifecycle: RosterLifecycle | undefined;
  /** 空槽数；角色列表还没读到时为 0。 */
  readonly freeSlots: number;
  readonly onEnter: () => void;
  readonly onCreate: () => void;
  readonly onLogout: () => void;
}

function EnterButton({ selected, selectingId, recycling, failure, onEnter }: Pick<FooterProps, "selected" | "selectingId" | "recycling" | "failure" | "onEnter">): ReactElement {
  const label = failure !== null ? t("loc.ui.role.recover") : t("loc.ui.role.enter");
  const hero = { size: "hero", hotkey: "Enter", label, onPress: onEnter } as const;
  if (selectingId !== null) return <Button {...hero} state="pending" />;
  if (selected === null) return <Button {...hero} state="disabled" awaiting disabledReason={t("loc.ui.role.pick_hint")} />;
  if (recycling) return <Button {...hero} state="disabled" disabledReason={trd("loc.ui.role_del.enter_blocked")} />;
  return <Button {...hero} state="idle" />;
}

function CreateButton({ selectingId, freeSlots, onCreate }: Pick<FooterProps, "selectingId" | "freeSlots" | "onCreate">): ReactElement {
  const label = t("loc.ui.role.create_slot");
  if (selectingId !== null) return <Button state="disabled" variant="secondary" disabledReason={t("loc.ui.role.busy_reason")} label={label} onPress={onCreate} />;
  if (freeSlots === 0) return <Button state="disabled" variant="secondary" disabledReason={t("loc.ui.role.slots_full")} label={label} onPress={onCreate} />;
  return <Button state="idle" variant="secondary" label={label} onPress={onCreate} />;
}

interface DeleteProps {
  readonly lifecycle: RosterLifecycle | undefined;
  readonly selected: CharacterSummary | null;
  readonly recycling: boolean;
  readonly selectingId: string | null;
}

// 右下“删除角色”：没有生命周期数据（合同未接）时置灰并提示“即将开放”；回收期中的角色不显示（它有“恢复角色”）。
function DeleteButton({ lifecycle, selected, recycling, selectingId }: DeleteProps): ReactElement | null {
  const label = trd("loc.ui.role_del.open");
  if (lifecycle === undefined) {
    const soon = t("loc.ui.role.delete_soon");
    return (
      <span title={soon}>
        <Button state="disabled" variant="danger" hideNote disabledReason={soon} label={label} onPress={() => undefined} />
      </span>
    );
  }
  if (selected === null || recycling) return null;
  if (selectingId !== null) return <Button state="disabled" variant="danger" hideNote disabledReason={t("loc.ui.role.busy_reason")} label={label} onPress={() => undefined} />;
  return <Button state="idle" variant="danger" label={label} onPress={() => lifecycle.onDelete(selected.characterId)} />;
}

// 底部操作区：左“返回登录”，中“进入游戏”（全屏最醒目，出错时在上方说明），右“创建角色”“删除角色”。
function RosterFooter(p: FooterProps): ReactElement {
  const del = p.lifecycle;
  return (
    <footer className="role-footer" data-testid="role-actions">
      <div className="role-footer__side">
        {/* 外层类名留给端到端测试量宽度；按钮本身是通用次按钮。 */}
        <span className="role-screen__logout">
          <Button state="idle" variant="secondary" label={t("loc.ui.role.logout")} hotkey="Esc" onPress={() => p.onLogout()} />
        </span>
      </div>
      <div className="role-footer__center">
        {p.failure !== null ? (
          <p className="role-footer__error" role="alert">
            {lookupCopy(p.failure.copyKey)}
          </p>
        ) : null}
        <EnterButton selected={p.selected} selectingId={p.selectingId} recycling={p.recycling} failure={p.failure} onEnter={p.onEnter} />
      </div>
      <div className="role-footer__side role-footer__side--end">
        <CreateButton selectingId={p.selectingId} freeSlots={p.freeSlots} onCreate={p.onCreate} />
        <DeleteButton lifecycle={del} selected={p.selected} recycling={p.recycling} selectingId={p.selectingId} />
      </div>
    </footer>
  );
}

// UI-ROLE-001 角色选择：中间大幅展示所选角色，右侧列表（含空槽），底部居中“进入游戏”。
export function RosterScreen(props: RosterScreenProps): ReactElement {
  const { roster, selectingId, enterFailure, lifecycle } = props;
  const motion = useMotionState();
  const [pickedId, setPickedId] = useState<string | null>(props.preferredId ?? null);
  const characters = roster.status === "ready" ? roster.characters : [];
  const selected = characters.find((c) => c.characterId === pickedId) ?? latest(characters);
  const selectedId = selected?.characterId ?? null;
  const recycling = selectedId !== null && lifecycle?.roles[selectedId]?.state === "pending_delete";
  const enterSelected = (): void => (selectedId === null ? undefined : props.onEnter(selectedId));
  useRosterKeys({
    ids: characters.map((c) => c.characterId),
    selectedId,
    locked: selectingId !== null,
    canEnter: selectedId !== null && !recycling,
    pick: setPickedId,
    onEnter: enterSelected,
    onLogout: props.onLogout,
  });

  let side: ReactElement;
  if (roster.status === "idle" || roster.status === "loading") {
    side = <StateView state={{ view: "loading" }} />;
  } else if (roster.status === "error") {
    side = <StateView state={{ view: "error", errorText: lookupCopy(roster.error.copyKey), onRetry: props.onRetry }} />;
  } else {
    const empty = Math.max(0, roster.slotCount - roster.characters.length);
    side = (
      <ul className="role-list">
        {roster.characters.map((c) => (
          <RoleRow key={c.characterId} character={c} selected={c.characterId === selectedId} locked={selectingId !== null} lifecycle={lifecycle} onSelect={setPickedId} />
        ))}
        {Array.from({ length: empty }, (_, i) => (
          <EmptySlotRow key={`empty-${i}`} index={roster.characters.length + i + 1} locked={selectingId !== null} onCreate={props.onCreate} />
        ))}
      </ul>
    );
  }
  const failure = enterFailure !== null && enterFailure.characterId === selectedId ? enterFailure.error : null;
  const freeSlots = roster.status === "ready" ? Math.max(0, roster.slotCount - roster.characters.length) : 0;
  return (
    <main className="role-screen" data-screen={ROSTER_SCREEN_ID} {...motionAttrs(motion)}>
      <KeyArtBackdrop variant="dim" motion={motion} />
      <header className="role-screen__bar">
        <h1 className="role-screen__title">{t("loc.ui.role.title")}</h1>
      </header>
      <div className="role-stage">
        <RoleShowcase character={selected} />
        <div className="role-side">
          <Frame as="aside" variant="glass" className="role-list-panel">
            <h2 className="role-side__title">{t("loc.ui.role.list_title")}</h2>
            {side}
          </Frame>
          <RoleInfo character={selected} />
        </div>
      </div>
      <RosterFooter
        selected={selected}
        selectingId={selectingId}
        recycling={recycling}
        failure={failure}
        lifecycle={lifecycle}
        freeSlots={freeSlots}
        onEnter={enterSelected}
        onCreate={props.onCreate}
        onLogout={props.onLogout}
      />
    </main>
  );
}
