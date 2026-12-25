import type { ReactElement } from "react";
import { useHudKeys } from "./hud-keys";
import type { SkillSlot } from "./skill-types";

/** 技能栏格子角上的快捷键文字（P1-C18；改键 UI-SET-002 后按当前键位，见 hud-keys.ts）。 */
export function KeyLabel({ slot }: { readonly slot: SkillSlot }): ReactElement {
  const keys = useHudKeys();
  return (
    <span className="hud-skill__key" aria-hidden="true">
      {keys.slots[slot]}
    </span>
  );
}
