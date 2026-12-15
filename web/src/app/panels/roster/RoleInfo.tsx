import type { ReactElement } from "react";
import type { CharacterSummary } from "../../../gen/shj/v1/account_pb";
import { t } from "../../../i18n";
import { ArtImage, Frame } from "../../../ui";
import { classView, mapName, realmNodeName } from "./roster-data";
import { formatLogin } from "./roster-format";
import { sectArt } from "./sect-art";
import "./roster-info.css";

// 角色列表下方的信息卡：所选角色的门派徽记、名字、门派、境界、所在地图与最近登录。
export function RoleInfo({ character }: { readonly character: CharacterSummary | null }): ReactElement | null {
  if (character === null) return null;
  const art = sectArt(character.classId);
  const map = mapName(character.lastMapId);
  return (
    <Frame variant="glass" className="role-info" data-testid="role-info" data-sect={art?.tone} aria-label={t("loc.ui.role.info_title")}>
      <span className="role-info__emblem" aria-hidden="true">
        {art !== null ? <ArtImage id={art.emblem} className="role-info__emblem-img" /> : null}
      </span>
      <h2 className="role-info__name">{character.name}</h2>
      <dl className="role-info__facts">
        <dt>{t("loc.ui.role.field.class")}</dt>
        <dd>{classView(character.classId).name}</dd>
        <dt>{t("loc.ui.role.field.realm")}</dt>
        <dd>{realmNodeName(character.realmNode)}</dd>
        {map === null ? null : (
          <>
            <dt>{t("loc.ui.role.last_map")}</dt>
            <dd>{map}</dd>
          </>
        )}
        <dt>{t("loc.ui.role.last_login")}</dt>
        <dd>{formatLogin(Number(character.lastLoginUnixMs))}</dd>
      </dl>
    </Frame>
  );
}
