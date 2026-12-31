// “场地”（TR-02）与“装配”（TR-05、TR-06、TR-09）页签：放木桩、刷怪、重置场地；切功法、装技能、改属性。
import { useState, type ReactNode } from "react";
import { RANGE_TEXT } from "../i18n/range";
import { gm } from "./api";
import { characterTarget, type TabProps } from "./tab";
import { Act, CallView, Input, optionalInt, splitList, useCall } from "./ui";

interface FieldProps extends TabProps {
  readonly reconnect: () => void;
}

function position(x: string, y: string): { xMm: number; yMm: number } {
  return { xMm: Number(optionalInt(x) ?? 0), yMm: Number(optionalInt(y) ?? 0) };
}

export function FieldTab({ conn, session, reconnect }: FieldProps): ReactNode {
  const [x, setX] = useState("");
  const [y, setY] = useState("");
  const [hp, setHp] = useState("");
  const [def, setDef] = useState("");
  const [tpl, setTpl] = useState("");
  const [count, setCount] = useState("");
  const [state, fire] = useCall();
  const off = !session;
  const inst = session?.instance ?? "";
  const reset = (): void => void fire(() => gm(conn, "CloseRange", { mapInstanceId: inst }), () => reconnect());
  return (
    <div className="range-tab">
      <section className="range-block range-row">
        <Input id="pos-x" label={RANGE_TEXT.posX} value={x} onChange={setX} />
        <Input id="pos-y" label={RANGE_TEXT.posY} value={y} onChange={setY} />
      </section>
      <section className="range-block range-row">
        <Input id="dummy-hp" label={RANGE_TEXT.hpMax} value={hp} onChange={setHp} />
        <Input id="dummy-def" label={RANGE_TEXT.defense} value={def} onChange={setDef} />
        <Act
          label={RANGE_TEXT.placeDummy}
          disabled={off}
          onClick={() =>
            void fire(() =>
              gm(conn, "PlaceDummy", { mapInstanceId: inst, position: position(x, y), hpMax: optionalInt(hp) ?? "0", defense: optionalInt(def) ?? "0" }),
            )
          }
        />
      </section>
      <section className="range-block range-row">
        <Input id="mon-tpl" label={RANGE_TEXT.templateId} value={tpl} onChange={setTpl} />
        <Input id="mon-count" label={RANGE_TEXT.count} value={count} onChange={setCount} />
        <Act
          label={RANGE_TEXT.spawnMonster}
          disabled={off}
          onClick={() =>
            void fire(() => gm(conn, "SpawnMonster", { mapInstanceId: inst, templateId: tpl, count: Number(optionalInt(count) ?? 0), position: position(x, y) }))
          }
        />
      </section>
      <DespawnBlock conn={conn} instance={inst} />
      <section className="range-block">
        <Act label={RANGE_TEXT.resetField} disabled={off} onClick={reset} />
        <p className="page-note">{RANGE_TEXT.resetHint}</p>
      </section>
      <CallView state={state} disabled={off} />
    </div>
  );
}

/** 删除 GM 刷出的怪（DespawnEntity，ISS-411）：结果单独显示，403、404 原样给出（总指挥 2026-12-31）。 */
function DespawnBlock({ conn, instance }: { readonly conn: TabProps["conn"]; readonly instance: string }): ReactNode {
  const [inst, setInst] = useState("");
  const [entity, setEntity] = useState("");
  const [state, fire] = useCall();
  const target = inst.trim() === "" ? instance : inst.trim();
  const id = entity.trim();
  return (
    <section className="range-block">
      <div className="range-row">
        <Input id="despawn-inst" label={RANGE_TEXT.despawnInstance} value={inst} onChange={setInst} />
        <Input id="despawn-entity" label={RANGE_TEXT.despawnEntityId} value={entity} onChange={setEntity} />
        <Act label={RANGE_TEXT.despawn} disabled={id === "" || target === ""} onClick={() => void fire(() => gm(conn, "DespawnEntity", { mapInstanceId: target, entityId: id }))} />
      </div>
      <p className="page-note">{RANGE_TEXT.despawnHint}</p>
      <CallView state={state} />
    </section>
  );
}

export function LoadoutTab({ conn, session }: TabProps): ReactNode {
  const [manual, setManual] = useState("");
  const [skills, setSkills] = useState("");
  const [stat, setStat] = useState("");
  const [value, setValue] = useState("");
  const [state, fire] = useCall();
  const off = !session || session.characterId === "";
  const target = characterTarget(session?.characterId ?? "");
  const unlock = (): void => {
    const ids = splitList(skills);
    void fire(() => gm(conn, "UnlockSkills", ids.length > 0 ? { target, skillIds: ids } : { target, unlockAll: true }));
  };
  return (
    <div className="range-tab">
      <section className="range-block range-row">
        <Input id="manual-id" label={RANGE_TEXT.manualId} value={manual} onChange={setManual} />
        <Act label={RANGE_TEXT.switchManual} disabled={off || manual === ""} onClick={() => void fire(() => gm(conn, "SwitchManual", { target, manualId: manual }))} />
      </section>
      <section className="range-block range-row">
        <Input id="skill-ids" label={RANGE_TEXT.skillIds} value={skills} onChange={setSkills} />
        <Act label={RANGE_TEXT.unlockSkills} disabled={off} onClick={unlock} />
      </section>
      <section className="range-block range-row">
        <Input id="stat-id" label={RANGE_TEXT.statId} value={stat} onChange={setStat} />
        <Input id="stat-value" label={RANGE_TEXT.statValue} value={value} onChange={setValue} />
        <Act
          label={RANGE_TEXT.setAttribute}
          disabled={off || stat === ""}
          onClick={() => void fire(() => gm(conn, "SetAttributes", { target, overrides: [{ statId: stat, value: optionalInt(value) ?? "0" }] }))}
        />
      </section>
      <p className="page-note">{RANGE_TEXT.classTodo}</p>
      <p className="page-note">{RANGE_TEXT.statusTodo}</p>
      <CallView state={state} disabled={off} />
    </div>
  );
}
