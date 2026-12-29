import type { ReactElement, ReactNode } from "react";
import { th } from "../../../i18n/hud";
import { useHudKeys } from "./hud-keys";
import "./skill-tip.css";
import type { HudSkill, SkillSlot } from "./skill-types";

const MS_PER_S = 1000;

type TipRow = "cost" | "cooldown" | "range" | "cast" | "damage_type";

const NONE = (): string => th("loc.ui.hud.skill.tip.none");
const seconds = (ms: number): string => th("loc.ui.hud.skill.tip.seconds", { seconds: ms / MS_PER_S });

function costText(skill: HudSkill): string {
  const { tip } = skill;
  if (!tip.known) return NONE();
  if (tip.cost === null) return th("loc.ui.hud.skill.tip.free");
  const resource = tip.cost.resourceId === "mp" ? th("loc.ui.hud.self.mp") : "";
  return th("loc.ui.hud.skill.tip.cost_value", { amount: tip.cost.amount, resource }).trim();
}

function rangeText(rangeM: number): string {
  if (!Number.isFinite(rangeM)) return NONE();
  return rangeM === 0 ? th("loc.ui.hud.skill.tip.self_range") : th("loc.ui.hud.skill.tip.meters", { meters: rangeM });
}

function castText(windupMs: number | null): string {
  if (windupMs === null) return NONE();
  return windupMs === 0 ? th("loc.ui.hud.skill.tip.instant") : seconds(windupMs);
}

/** 伤害类型（后端答复 2026-12-02）：认识的取值用专门文案，开放字符串里新出现的取值回退为“伤害”；服务端没有数据时“—”。 */
function damageTypeText(skill: HudSkill): string {
  const raw = skill.tip.damageType;
  if (!skill.tip.known || raw === null) return NONE();
  if (raw === "DIRECT") return th("loc.ui.hud.skill.tip.dtype_direct");
  if (raw === "PERSISTENT") return th("loc.ui.hud.skill.tip.dtype_persistent");
  return th("loc.ui.hud.skill.tip.dtype_other");
}

function rowsOf(skill: HudSkill): readonly (readonly [TipRow, string])[] {
  const rows: (readonly [TipRow, string])[] = [
    ["cost", costText(skill)],
    ["cooldown", skill.tip.known ? seconds(skill.baseCooldownMs) : NONE()],
    ["range", rangeText(skill.rangeM)],
    ["cast", castText(skill.tip.windupMs)],
  ];
  // 伤害类型为空串＝不造成伤害的技能，整行隐藏；没有显示数据时仍显示一行“—”。
  if (!skill.tip.known || skill.tip.damageType !== null) rows.push(["damage_type", damageTypeText(skill)]);
  return rows;
}

/**
 * 技能格悬停提示（总指挥 2026-12-02 新版式）：名称与快捷键、耗费 / 冷却 / 距离 / 施放 / 伤害类型、预计伤害、描述、附加效果。
 * 数值都是服务端下发的显示数据（预计伤害由服务端按当前属性算出），客户端不算；缺的项显示“—”。
 */
export function SkillTip({ skill, icon }: { readonly skill: HudSkill; readonly icon?: ReactNode }): ReactElement {
  const keys = useHudKeys();
  const { damage, description, effect, conditions } = skill.tip;
  return (
    <div className="skill-tip">
      <div className="skill-tip__head">
        {icon === undefined ? null : (
          <span className="skill-tip__icon" data-testid="skill-tip-icon">
            {icon}
          </span>
        )}
        <span className="ui-tip__title skill-tip__name">{skill.name}</span>
        <kbd className="skill-tip__key" data-testid="skill-tip-key">
          {keys.slots[skill.slot]}
        </kbd>
      </div>
      <dl className="skill-tip__grid">
        {rowsOf(skill).map(([id, value]) => (
          <div key={id} className="skill-tip__row" data-testid={`skill-tip-${id}`}>
            <dt>{th(`loc.ui.hud.skill.tip.${id}`)}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      {conditions === undefined || conditions.length === 0 ? null : (
        <ul className="skill-tip__conds" data-testid="skill-tip-conditions">
          {conditions.map((c) => (
            <li key={c.text} className="skill-tip__cond" data-testid="skill-tip-condition" data-met={c.met === null ? "unknown" : String(c.met)}>
              {c.text}
            </li>
          ))}
        </ul>
      )}
      {damage === null ? null : (
        <div className="skill-tip__damage" data-testid="skill-tip-damage">
          <span className="skill-tip__damage-label">{th("loc.ui.hud.skill.tip.damage")}</span>
          <span className="skill-tip__damage-value">{th("loc.ui.hud.skill.tip.damage_range", { min: damage.min, max: damage.max })}</span>
          <span className="skill-tip__note">{th("loc.ui.hud.skill.tip.damage_note")}</span>
        </div>
      )}
      <p className="skill-tip__desc" data-testid="skill-tip-description">
        {description ?? NONE()}
      </p>
      <p className="skill-tip__effect" data-testid="skill-tip-effect">
        <span className="skill-tip__effect-label">{th("loc.ui.hud.skill.tip.effect")}</span>
        <span>{effect ?? NONE()}</span>
      </p>
    </div>
  );
}

/** 未开放技能位的提示。 */
export function LockedSlotTip({ slot }: { readonly slot: SkillSlot }): ReactElement {
  const keys = useHudKeys();
  return (
    <>
      <span className="ui-tip__title">{th("loc.ui.hud.skill.slot_locked")}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.tip_key", { key: keys.slots[slot] })}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.slot_locked_reason")}</span>
    </>
  );
}
