// 回收期中的角色卡内容（P2-C11，UI-ROLE-003；02_requirements/15 §3.3）：倒计时按服务端给的绝对到期时刻算（每 30 秒刷新），
// 恢复按钮只报告意图；没有空槽等恢复阻止原因由服务端给出，禁用并说明。恢复命令在账号合同落地后接入。
import { useEffect, useState, type ReactElement } from "react";
import { trd } from "../../../i18n/role-delete";
import { Button } from "../../../ui";
import { formatMoment, remainingParts, type RestoreBlock, type RoleCommand } from "./role-delete-model";
import "./role-delete.css";

export interface RoleRecycleProps {
  readonly characterId: string;
  readonly purgeAtMs: number;
  readonly restoreBlock: RestoreBlock | null;
  readonly command: RoleCommand;
  readonly now: () => number;
  readonly onRestore: (characterId: string, requestId: string) => void;
}

/** 倒计时精确到分，30 秒刷新一次足够（不会晚于一分钟显示）。 */
const TICK_MS = 30_000;

function useNow(now: () => number): number {
  const [ms, setMs] = useState(now);
  useEffect(() => {
    setMs(now());
    const id = setInterval(() => setMs(now()), TICK_MS);
    return () => clearInterval(id);
  }, [now]);
  return ms;
}

export function RoleRecycle(props: RoleRecycleProps): ReactElement {
  const nowMs = useNow(props.now);
  const left = remainingParts(props.purgeAtMs, nowMs);
  const label = trd("loc.ui.role_del.restore");
  const press = (requestId: string): void => props.onRestore(props.characterId, requestId);
  const { command } = props;
  return (
    <div className="role-recycle" data-testid={`role-recycle-${props.characterId}`}>
      <span className="role-recycle__tag">{trd("loc.ui.role_del.recycle_tag")}</span>
      <p className="role-recycle__left">{trd("loc.ui.role_del.left", left)}</p>
      <p className="role-recycle__at">
        {trd("loc.ui.role_del.purge_at")}
        <span className="role-recycle__time">{formatMoment(props.purgeAtMs)}</span>
      </p>
      {props.restoreBlock !== null ? (
        <Button label={label} variant="secondary" state="disabled" disabledReason={trd(`loc.ui.role_del.restore_block.${props.restoreBlock}`)} onPress={press} />
      ) : command.state === "error" ? (
        <Button label={label} variant="secondary" state="error" errorText={command.errorText} onPress={press} />
      ) : (
        <Button label={label} variant="secondary" state={command.state === "querying" ? "pending" : command.state} onPress={press} />
      )}
    </div>
  );
}
