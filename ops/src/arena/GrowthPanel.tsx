// 成长：设境界节点（SetTestRealmNode，只写审计）；给修为与灵石（GrantTestItems 的 cultivation 与 currencies，写 TEST 分录）。
import { useState, type ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { newRequestId } from "./api";
import { buildGrant, buildRealmNode } from "./forms";
import { GrantView } from "./GrantPanel";
import { ArenaResult, Field, text, useArena, type PanelProps } from "./ui";

const NO_EQUIP = { templateId: "", qualityId: "", itemLevel: "", aptitude: "", affixes: "", slot: "", bound: false };
const DEFAULT_CURRENCY = "SPIRIT_STONE";

export function GrowthPanel({ ctx, characterId }: PanelProps): ReactNode {
  const [node, setNode] = useState("");
  const [cultivation, setCultivation] = useState("");
  const [currency, setCurrency] = useState(DEFAULT_CURRENCY);
  const [amount, setAmount] = useState("");
  const [nodeState, runNode] = useArena(ctx);
  const [giveState, runGive] = useArena(ctx);
  const setRealm = (): void => {
    void runNode("SetTestRealmNode", () => buildRealmNode(characterId, node, newRequestId("node")));
  };
  const give = (): void => {
    const currencies = amount.trim() ? `${currency.trim()} ${amount.trim()}` : "";
    void runGive("GrantTestItems", () => buildGrant({ characterId, stacks: "", equipment: NO_EQUIP, currencies, cultivation }, newRequestId("growth")));
  };
  return (
    <div className="range-tab">
      <div className="range-row">
        <Field id="gr-node" label={T.node} value={node} onChange={setNode} />
        <button type="button" className="btn btn-primary" onClick={setRealm}>
          {T.setNode}
        </button>
      </div>
      <ArenaResult state={nodeState}>
        {(json) => (
          <p>
            {T.fromTo} <code>{`${text(json.fromNode ?? 0)} → ${text(json.toNode ?? 0)}`}</code>
          </p>
        )}
      </ArenaResult>
      <h3>{T.growthGrantTitle}</h3>
      <div className="range-row">
        <Field id="gr-cult" label={T.cultivationLabel} value={cultivation} onChange={setCultivation} />
        <Field id="gr-cur" label={T.currencyId} value={currency} onChange={setCurrency} />
        <Field id="gr-amt" label={T.amount} value={amount} onChange={setAmount} />
        <button type="button" className="btn btn-primary" onClick={give}>
          {T.give}
        </button>
      </div>
      <ArenaResult state={giveState}>{(json) => <GrantView json={json} />}</ArenaResult>
    </div>
  );
}
