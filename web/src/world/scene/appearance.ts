// 实体 → 资源 ID（资源只通过清单按 ID 加载）。怪物按模板 ID 取精灵；玩家按门派取正式序列帧，门派还没有时叠 Flare 男性分层占位。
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
  /** 玩家门派（class_id）；按它取门派精灵。 */
  readonly classId?: string;
}

/** 资源此刻的加载状态（加载器 peek 的 status）。 */
export type SpriteStatus = "loading" | "ready" | "missing" | "failed";

/** 门派精灵 `CHR_<门派大写>_DEFAULT_SPRITE_V001`（主角正式序列帧）；门派为空或写法不合规时 null。 */
export function classSpriteId(classId: string): ResourceId | null {
  if (!/^[a-z0-9]+$/u.test(classId)) return null;
  try {
    return rid(`CHR_${classId.toUpperCase()}_DEFAULT_SPRITE_V001`);
  } catch {
    return null;
  }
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

/** statusOf 给出资源加载状态；门派精灵缺失或失败时玩家退回 Flare 分层。不给 statusOf 时玩家用 Flare 分层。 */
export function layersFor(entity: AppearanceSource, statusOf?: (id: ResourceId) => SpriteStatus): readonly ResourceId[] {
  if (entity.kind === EntityKind.PLAYER) {
    const id = classSpriteId(entity.classId ?? "");
    if (id === null || statusOf === undefined) return PLAYER_LAYERS;
    const status = statusOf(id);
    return status === "missing" || status === "failed" ? PLAYER_LAYERS : [id];
  }
  // NPC 先用角色分层占位（P2-C14）：形象资源（art_id）由美术线按资源 ID 交付后再换。
  if (entity.kind === EntityKind.NPC) return PLAYER_LAYERS;
  if (entity.kind === EntityKind.DUMMY || entity.templateId === "") return [DUMMY_SPRITE];
  return [monsterSpriteId(entity.templateId)];
}
