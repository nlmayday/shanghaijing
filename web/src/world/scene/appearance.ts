// 实体 → 资源 ID（资源只通过清单按 ID 加载）。怪物按模板 ID 取精灵，玩家叠 Flare 男性分层占位。
import { rid, type ResourceId } from "../../assets/manifest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";

/** 角色分层（Flare 男性占位），从下往上画。 */
export const PLAYER_LAYERS: readonly ResourceId[] = [
  "CHR_FLAREMALE_DEFAULTFEET_SPRITE_V001",
  "CHR_FLAREMALE_DEFAULTLEGS_SPRITE_V001",
  "CHR_FLAREMALE_CLOTHPANTS_SPRITE_V001",
  "CHR_FLAREMALE_DEFAULTCHEST_SPRITE_V001",
  "CHR_FLAREMALE_CLOTHSHIRT_SPRITE_V001",
  "CHR_FLAREMALE_DEFAULTHANDS_SPRITE_V001",
  "CHR_FLAREMALE_HEADSHORT_SPRITE_V001",
  "CHR_FLAREMALE_LONGSWORD_SPRITE_V001",
].map(rid);

const DUMMY_SPRITE = rid("MON_TESTDUMMY_DEFAULT_SPRITE_V001");

export interface AppearanceSource {
  readonly kind: EntityKind;
  readonly templateId: string;
}

/** `MON_<模板 ID 去下划线并大写>_DEFAULT_SPRITE_V001`；模板 ID 写法不合规时退回木桩占位。 */
export function monsterSpriteId(templateId: string): ResourceId {
  const body = templateId.replace(/_/gu, "").toUpperCase();
  const id = `MON_${body}_DEFAULT_SPRITE_V001`;
  try {
    return rid(id);
  } catch {
    return DUMMY_SPRITE;
  }
}

export function layersFor(entity: AppearanceSource): readonly ResourceId[] {
  // NPC 先用角色分层占位（P2-C14）：形象资源（art_id）由美术线按资源 ID 交付后再换。
  if (entity.kind === EntityKind.PLAYER || entity.kind === EntityKind.NPC) return PLAYER_LAYERS;
  if (entity.kind === EntityKind.DUMMY || entity.templateId === "") return [DUMMY_SPRITE];
  return [monsterSpriteId(entity.templateId)];
}
