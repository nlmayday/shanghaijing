import type { ReactElement } from "react";
import config from "./hud-config.json";
import type { SkillSlot } from "./skill-types";

/** 技能栏格子角上的快捷键文字（P1-C18，键位见 hud-config.json keyLabels）。 */
export function KeyLabel({ slot }: { readonly slot: SkillSlot }): ReactElement {
  return (
    <span className="hud-skill__key" aria-hidden="true">
      {config.keyLabels[slot]}
    </span>
  );
}
