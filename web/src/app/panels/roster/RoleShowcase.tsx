import type { ReactElement } from "react";
import type { CharacterSummary } from "../../../gen/shj/v1/account_pb";
import { t } from "../../../i18n";
import { ArtImage } from "../../../ui";
import { sectArt } from "./sect-art";
import "./roster-showcase.css";

// 选角页中间的大幅展示：所选角色的门派立绘（名字等文字在右侧信息卡）。没有角色时给引导。
export function RoleShowcase({ character }: { readonly character: CharacterSummary | null }): ReactElement {
  const art = character === null ? null : sectArt(character.classId);
  return (
    <section className="role-showcase" data-testid="role-showcase" data-sect={art?.tone}>
      <span className="role-showcase__glow" aria-hidden="true" />
      <span className="role-showcase__ground" aria-hidden="true" />
      {character === null ? <p className="role-showcase__empty">{t("loc.ui.role.no_role")}</p> : null}
      {character !== null && art !== null ? <ArtImage key={art.portrait} id={art.portrait} className="role-showcase__art" alt={character.name} /> : null}
    </section>
  );
}
