// “控制”页签：暂停、单步、倍速（TR-20），固定种子与强制暴击（TR-21），无敌与清冷却（TR-22），重新加载配置（TR-23）。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { RANGE_TEXT } from "../i18n/range";
import { gm, reloadConfig } from "./api";
import { characterTarget, type TabProps } from "./tab";
import { Act, CallView, Input, optionalInt, useCall } from "./ui";

const CRIT = [
  ["RANGE_CRIT_CONTROL_NONE", RANGE_TEXT.critNone],
  ["RANGE_CRIT_CONTROL_FORCE_CRIT", RANGE_TEXT.critForce],
  ["RANGE_CRIT_CONTROL_FORCE_NO_CRIT", RANGE_TEXT.critNever],
] as const;

export function ControlTab({ conn, session }: TabProps): ReactNode {
  const [steps, setSteps] = useState("");
  const [speed, setSpeed] = useState("");
  const [seed, setSeed] = useState("");
  const [crit, setCrit] = useState<string>(CRIT[0][0]);
  const [state, fire] = useCall();
  const off = !session;
  const inst = session?.instance ?? "";
  const target = characterTarget(session?.characterId ?? "");
  const noChar = off || session?.characterId === "";
  const time = (body: JsonObject): void => void fire(() => gm(conn, "SetRangeTime", { mapInstanceId: inst, ...body }));
  return (
    <div className="range-tab">
      <section className="range-block range-row">
        <Act label={RANGE_TEXT.pause} disabled={off} onClick={() => time({ paused: true })} />
        <Act label={RANGE_TEXT.resume} disabled={off} onClick={() => time({ paused: false })} />
        <Input id="step-ticks" label={RANGE_TEXT.stepTicks} value={steps} onChange={setSteps} />
        <Act label={RANGE_TEXT.step} disabled={off} onClick={() => time({ paused: true, stepTicks: Number(optionalInt(steps) ?? 1) })} />
      </section>
      <section className="range-block range-row">
        <Input id="speed-bps" label={RANGE_TEXT.speedBps} value={speed} onChange={setSpeed} />
        <Act label={RANGE_TEXT.setSpeed} disabled={off || !optionalInt(speed)} onClick={() => time({ paused: false, speedBps: Number(optionalInt(speed)) })} />
      </section>
      <section className="range-block range-row">
        <Input id="fixed-seed" label={RANGE_TEXT.fixedSeed} value={seed} onChange={setSeed} />
        <label className="field" htmlFor="crit-control">
          <span className="field-label">{RANGE_TEXT.critControl}</span>
          <select id="crit-control" value={crit} onChange={(e) => setCrit(e.target.value)}>
            {CRIT.map(([v, label]) => (
              <option key={v} value={v}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <Act
          label={RANGE_TEXT.setRandom}
          disabled={off}
          onClick={() => void fire(() => gm(conn, "SetRangeRandom", { mapInstanceId: inst, fixedSeed: optionalInt(seed) ?? "0", critControl: crit }))}
        />
      </section>
      <section className="range-block range-row">
        <Act label={RANGE_TEXT.invincibleOn} disabled={noChar} onClick={() => void fire(() => gm(conn, "SetInvincible", { target, enabled: true }))} />
        <Act label={RANGE_TEXT.invincibleOff} disabled={noChar} onClick={() => void fire(() => gm(conn, "SetInvincible", { target, enabled: false }))} />
        <Act label={RANGE_TEXT.clearCooldowns} disabled={noChar} onClick={() => void fire(() => gm(conn, "ClearCooldowns", { target }))} />
      </section>
      <p className="page-note">{RANGE_TEXT.cheatTodo}</p>
      <section className="range-block">
        <Act label={RANGE_TEXT.reloadConfig} disabled={conn.kind !== "local"} onClick={() => void fire(reloadConfig)} />
        {conn.kind !== "local" ? <p className="page-note">{RANGE_TEXT.reloadDevTodo}</p> : null}
      </section>
      <p className="page-note">{RANGE_TEXT.autoLoopTodo}</p>
      <CallView state={state} disabled={off && conn.kind !== "local"} />
    </div>
  );
}
