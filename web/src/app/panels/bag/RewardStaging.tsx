// 奖励暂存区（UI-MAIL-002 临时放在背包页）：列出来源与内容；领取走资产命令，背包满时禁用并说明。
import { useMemo, type ReactElement } from "react";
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

export function RewardStaging({ session, view, bagFull }: RewardStagingProps): ReactElement {
  return (
    <section className="bag__staging" data-testid="bag-staging" aria-label={tb("loc.ui.bag.staging.title")}>
      <header className="bag__staging-head">
        <h3 className="bag__staging-title">{tb("loc.ui.bag.staging.title")}</h3>
        <ClaimButton session={session} ids={ALL} label={tb("loc.ui.bag.staging.claim_all")} bagFull={bagFull} />
      </header>
      {bagFull ? <p className="bag__note">{tb("loc.ui.bag.staging.full")}</p> : null}
      <ul className="bag__claims">
        {view.entries.map((e) => (
          <Entry key={e.id} session={session} entry={e} bagFull={bagFull} />
        ))}
      </ul>
    </section>
  );
}
