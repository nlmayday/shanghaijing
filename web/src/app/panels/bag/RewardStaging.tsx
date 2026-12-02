// 奖励暂存区（UI-MAIL-002 临时放在背包页）：列出来源与内容；领取走资产命令，背包满时禁用并说明。
import { useMemo, useState, type ReactElement } from "react";
import { tb } from "../../../i18n/bag";
import { useAssetCommand, type AssetSession, type ButtonStateProps } from "../../../state/asset";
import { claimSpec } from "../../../state/asset/inventory-commands";
import { Button } from "../../../ui";
import type { StagingEntry, StagingView } from "./bag-staging";

export interface RewardStagingProps {
  readonly session: AssetSession;
  readonly view: StagingView;
  /** 背包已满：领取按钮禁用（服务端对空格不足的条目也会保持未领取）。 */
  readonly bagFull: boolean;
}

function ClaimButton({ session, ids, label, bagFull }: { readonly session: AssetSession; readonly ids: readonly string[]; readonly label: string; readonly bagFull: boolean }): ReactElement {
  const cmd = useAssetCommand(session, useMemo(() => claimSpec(ids), [ids]));
  const state: ButtonStateProps = bagFull ? { state: "disabled", disabledReason: tb("loc.ui.bag.staging.full") } : cmd.button;
  return <Button {...state} label={label} variant="secondary" hideNote onPress={cmd.submit} />;
}

function Entry({ session, entry, bagFull }: { readonly session: AssetSession; readonly entry: StagingEntry; readonly bagFull: boolean }): ReactElement {
  const ids = useMemo(() => [entry.id], [entry.id]);
  return (
    <li className="bag__claim">
      <span className="bag__claim-source">{tb("loc.ui.bag.staging.source", { source: entry.source })}</span>
      <span className="bag__claim-grants">
        {entry.grants.map((g) => (
          <span key={`${g.name}-${g.amount}`} className="bag__claim-grant">
            {g.name} ×{g.amount}
            {g.bound ? ` ${tb("loc.ui.bag.staging.bound")}` : ""}
          </span>
        ))}
      </span>
      <ClaimButton session={session} ids={ids} label={tb("loc.ui.bag.staging.claim")} bagFull={bagFull} />
    </li>
  );
}

const ALL: readonly string[] = [];

/** 默认收起成一行（标题、条数、全部领取、展开），不挤占背包格子区；展开后列出条目。 */
export function RewardStaging({ session, view, bagFull }: RewardStagingProps): ReactElement {
  const [open, setOpen] = useState(false);
  return (
    <section className="bag__staging" data-testid="bag-staging" data-open={open} aria-label={tb("loc.ui.bag.staging.title")}>
      <header className="bag__staging-head" title={bagFull ? tb("loc.ui.bag.staging.full") : undefined}>
        <h3 className="bag__staging-title">
          {tb("loc.ui.bag.staging.title")}
          <span className="bag__staging-count">{tb("loc.ui.bag.staging.count", { count: view.entries.length })}</span>
        </h3>
        <button type="button" className="bag__staging-toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? tb("loc.ui.bag.staging.collapse") : tb("loc.ui.bag.staging.expand")}
        </button>
        <ClaimButton session={session} ids={ALL} label={tb("loc.ui.bag.staging.claim_all")} bagFull={bagFull} />
      </header>
      {open && bagFull ? <p className="bag__note">{tb("loc.ui.bag.staging.full")}</p> : null}
      {open ? (
        <ul className="bag__claims">
          {view.entries.map((e) => (
            <Entry key={e.id} session={session} entry={e} bagFull={bagFull} />
          ))}
        </ul>
      ) : null}
    </section>
  );
}
