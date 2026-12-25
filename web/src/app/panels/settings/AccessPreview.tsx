import type { ReactElement } from "react";
import { tset } from "../../../i18n/settings";
import { DangerPrompt } from "../hud/DangerPrompt";

const RELATIONS = [
  { id: "self", label: "loc.ui.settings.access_preview_self" },
  { id: "party", label: "loc.ui.settings.access_preview_party" },
  { id: "enemy", label: "loc.ui.settings.access_preview_enemy" },
] as const;

// 可访问性页的实时预览（UI-SET-003）：设置改了立即作用到页面根节点，这里放几样最受影响的东西对照着看——
// 预警提示、敌我关系色、正文字号。
export function AccessPreview(): ReactElement {
  return (
    <section className="settings__preview" data-testid="settings-access-preview" aria-label={tset("loc.ui.settings.access_preview")}>
      <h3 className="settings__preview-title">{tset("loc.ui.settings.access_preview")}</h3>
      <DangerPrompt danger={{ kind: "area", remainingMs: 1200 }} inline />
      <ul className="settings__preview-rel">
        {RELATIONS.map((r) => (
          <li key={r.id} className="settings__preview-chip" data-rel={r.id}>
            {tset(r.label)}
          </li>
        ))}
      </ul>
      <p className="settings__preview-body">{tset("loc.ui.settings.access_preview_body")}</p>
    </section>
  );
}
