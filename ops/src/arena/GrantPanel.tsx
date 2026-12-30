// 发放（GrantTestItems）：堆叠、一件装备（模板、品阶、等级、资质、词条）、货币、修为。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { newRequestId } from "./api";
import { EquipSection } from "./EquipSection";
import { buildGrant, type EquipInput } from "./forms";
import { ArenaResult, Field, list, Table, text, useArena, yesNo, type PanelProps } from "./ui";

const NO_EQUIP: EquipInput = { templateId: "", qualityId: "", itemLevel: "", aptitude: "", affixes: "", slot: "", bound: false };

/** 到账行与刷新标志（发放与成长面板共用）。 */
export function GrantView({ json }: { json: JsonObject }): ReactNode {
  const result = typeof json.result === "object" && json.result !== null && !Array.isArray(json.result) ? json.result : {};
  return (
    <div className="range-tab">
      <p>
        {T.requestId} <code>{text(result.requestId)}</code>
      </p>
      <Table head={[T.template, T.amount, T.bound, T.capped]} rows={list(result.grants).map((g) => [text(g.refId || g.nameKey), text(g.amount ?? 0), yesNo(g.bound), yesNo(g.capped)])} />
      <p>
        {T.viewRefreshed} {yesNo(json.viewRefreshed)} · {T.progressRefreshed} {yesNo(json.progressRefreshed)}
      </p>
    </div>
  );
}

export function GrantPanel({ ctx, characterId }: PanelProps): ReactNode {
  const [stacks, setStacks] = useState("");
  const [equip, setEquip] = useState<EquipInput>(NO_EQUIP);
  const [currencies, setCurrencies] = useState("");
  const [cultivation, setCultivation] = useState("");
  const [state, run] = useArena(ctx);
  const set = (k: keyof EquipInput) => (v: string) => setEquip({ ...equip, [k]: v });
  const grant = (): void => {
    void run("GrantTestItems", () => buildGrant({ characterId, stacks, equipment: equip, currencies, cultivation }, newRequestId("grant")));
  };
  return (
    <div className="range-tab">
      <Field id="g-stacks" label={T.stacksLabel} value={stacks} onChange={setStacks} multiline />
      <h3>{T.equipTitle}</h3>
      <div className="range-row">
        <Field id="g-eq-tpl" label={T.equipTemplate} value={equip.templateId} onChange={set("templateId")} />
        <Field id="g-eq-q" label={T.equipQuality} value={equip.qualityId} onChange={set("qualityId")} />
        <Field id="g-eq-lv" label={T.equipLevel} value={equip.itemLevel} onChange={set("itemLevel")} />
        <Field id="g-eq-apt" label={T.equipAptitude} value={equip.aptitude} onChange={set("aptitude")} />
        <Field id="g-eq-aff" label={T.equipAffixes} value={equip.affixes} onChange={set("affixes")} />
        <Field id="g-eq-slot" label={T.equipSlot} value={equip.slot} onChange={set("slot")} />
        <label className="field field-inline">
          <input type="checkbox" checked={equip.bound} onChange={(e) => setEquip({ ...equip, bound: e.target.checked })} />
          <span className="field-label">{T.bound}</span>
        </label>
      </div>
      <Field id="g-cur" label={T.currenciesLabel} value={currencies} onChange={setCurrencies} multiline />
      <Field id="g-cult" label={T.cultivationLabel} value={cultivation} onChange={setCultivation} />
      <div>
        <button type="button" className="btn btn-primary" onClick={grant}>
          {T.grant}
        </button>
      </div>
      <ArenaResult state={state}>{(json) => <GrantView json={json} />}</ArenaResult>
      <EquipSection ctx={ctx} characterId={characterId} />
    </div>
  );
}
