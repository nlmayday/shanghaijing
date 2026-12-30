// 穿上装备（EquipTestItem）：列出测试号背包里的装备，选一件穿上，显示面板前后对比与装备预算重查。
// inWorld=false 时面板是离线重算的，明确标注，不和在线战斗数值对比（总指挥 2026-12-31）。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { fromUnit } from "../api/units";
import { ARENA_TEXT as T } from "../i18n/arena";
import { newRequestId } from "./api";
import { bagEquipment, buildEquip, buildInspect, panelDiff, type BagEquipment } from "./forms";
import { ArenaResult, Field, Table, text, useArena, yesNo, type PanelProps } from "./ui";

// proto JSON 不输出值为 0 的字段，缺省即 0。
function epu(v: unknown): string {
  return fromUnit(v === undefined || v === null ? "0" : String(v), "micro");
}

function EquipView({ json }: { json: JsonObject }): ReactNode {
  const budget = typeof json.budget === "object" && json.budget !== null && !Array.isArray(json.budget) ? json.budget : {};
  return (
    <div className="range-tab">
      {json.inWorld === true ? null : <p className="arena-banner">{T.offlinePanel}</p>}
      {json.replayed === true ? <p className="page-note">{T.replayed}</p> : null}
      <p>
        {T.equipSlotDone} <code>{text(json.equipSlot)}</code>
      </p>
      <Table head={[T.statId, T.before, T.after, T.delta]} rows={panelDiff(json.panelBefore, json.panelAfter).map((r) => [r.statId, r.before, r.after, r.delta])} />
      <h3>{T.budgetTitle}</h3>
      <Table
        head={[T.budgetTotal, T.budgetNatural, T.budgetBase, T.budgetAffix, T.budgetReserve, T.withinBudget]}
        rows={[
          [
            epu(budget.totalEpuMicro),
            epu(budget.naturalBudgetEpuMicro),
            epu(budget.baseEpuMicro),
            epu(budget.affixEpuMicro),
            epu(budget.reserveEpuMicro),
            yesNo(budget.withinBudget),
          ],
        ]}
      />
    </div>
  );
}

export function EquipSection({ ctx, characterId }: PanelProps): ReactNode {
  const [bag, setBag] = useState<readonly BagEquipment[]>([]);
  const [itemId, setItemId] = useState("");
  const [slot, setSlot] = useState("");
  const [last, setLast] = useState<JsonObject | undefined>();
  const [listState, runList] = useArena(ctx);
  const [state, run] = useArena(ctx);
  const list = (): void => {
    void runList("InspectCharacter", () => buildInspect(characterId), (json) => {
      const items = bagEquipment(json);
      setBag(items);
      setItemId(items[0]?.itemId ?? "");
    });
  };
  const equip = (): void => {
    void run("EquipTestItem", () => {
      const body = buildEquip(characterId, itemId, slot, newRequestId("equip"));
      setLast(body);
      return body;
    });
  };
  const resend = (): void => {
    if (last) void run("EquipTestItem", () => last);
  };
  return (
    <div className="range-tab">
      <h3>{T.equipTitle2}</h3>
      <div className="range-row">
        <button type="button" className="btn" onClick={list}>
          {T.listBag}
        </button>
        <label className="field" htmlFor="e-item">
          <span className="field-label">{T.bagItem}</span>
          <select id="e-item" value={itemId} onChange={(e) => setItemId(e.target.value)}>
            {bag.length === 0 ? <option value="">{T.bagEmpty}</option> : null}
            {bag.map((b) => (
              <option key={b.itemId} value={b.itemId}>
                {b.testMarked ? `${b.label} · ${T.testTag}` : b.label}
              </option>
            ))}
          </select>
        </label>
        <Field id="e-slot" label={T.equipSlotOptional} value={slot} onChange={setSlot} />
        <button type="button" className="btn btn-primary" onClick={equip}>
          {T.equip}
        </button>
        <button type="button" className="btn" disabled={last === undefined} onClick={resend}>
          {T.resend}
        </button>
      </div>
      {listState.kind === "error" ? <ArenaResult state={listState} /> : null}
      <ArenaResult state={state}>{(json) => <EquipView json={json} />}</ArenaResult>
    </div>
  );
}
