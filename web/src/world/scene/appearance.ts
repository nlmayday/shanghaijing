// 实体 → 资源 ID（资源只通过清单按 ID 加载）。怪物按模板 ID 取精灵，NPC 按 npc_id 取精灵（没有图的用分层占位）；玩家按门派取正式序列帧，门派还没有时叠 Flare 男性分层占位。
import { rid, type ResourceId } from "../../assets/manifest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import looks from "../npc-looks.json";
import { PALETTE_KEYS, type PaletteKey } from "./palette";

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
  /** NPC 的 npc_id；按它查临时外观表。 */
  readonly npcId?: string;
}

/** NPC 的分层外观：资源 ID 从下往上，染色为 world palette 的键（null 不染）。 */
export interface NpcLook {
  readonly layers: readonly ResourceId[];
  readonly tints: readonly (PaletteKey | null)[];
}

const isPaletteKey = (k: string): k is PaletteKey => (PALETTE_KEYS as readonly string[]).includes(k);

/** 外观表（npc-looks.json）读成 NpcLook；写错的资源 ID 或染色键在加载时就抛错。 */
const NPC_LOOKS: ReadonlyMap<string, NpcLook> = new Map(
  Object.entries(looks.looks as Record<string, readonly (readonly string[])[]>).map(([npcId, rows]) => {
    const tints = rows.map(([, tint]) => {
      if (tint === undefined) return null;
      if (!isPaletteKey(tint)) throw new Error(`npc-looks ${npcId}: unknown tint ${tint}`);
      return tint;
    });
    return [npcId, { layers: rows.map(([id]) => rid(id ?? "")), tints }];
  }),
);

/** NPC 的临时外观；表里没有为 null（用默认分层）。 */
export function npcLookOf(npcId: string): NpcLook | null {
  return NPC_LOOKS.get(npcId) ?? null;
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

/** NPC 正式精灵 `CHR_NPC<npc_id 去掉 npc_ 前缀与下划线并大写>_DEFAULT_SPRITE_V001`（后端 94546701，npcs.yaml asset_bundle_id 同一规则）；写法不合规时 null。 */
export function npcSpriteId(npcId: string): ResourceId | null {
  const m = /^npc_([a-z0-9_]+)$/u.exec(npcId);
  if (m === null) return null;
  try {
    return rid(`CHR_NPC${(m[1] ?? "").replace(/_/gu, "").toUpperCase()}_DEFAULT_SPRITE_V001`);
  } catch {
    return null;
  }
}

/** `MON_<模板 ID 去下划线并大写>_DEFAULT_SPRITE_V001`；模板 ID 写法不合规时退回木桩占位。 */
/** 与别的模板共用外观的怪物模板（ISS-330：教学狐灵与普通狐灵同一套图）。 */
const SPRITE_TEMPLATE_ALIAS: Readonly<Record<string, string>> = { m101_tut: "m101" };

export function monsterSpriteId(templateId: string): ResourceId {
  const body = (SPRITE_TEMPLATE_ALIAS[templateId] ?? templateId).replace(/_/gu, "").toUpperCase();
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
  // NPC 有正式精灵（清单里有）就用它单层；没有图的保持临时外观表或 Flare 分层占位（P2-C14）。
  if (entity.kind === EntityKind.NPC) {
    const id = npcSpriteId(entity.npcId ?? "");
    const status = id === null || statusOf === undefined ? "missing" : statusOf(id);
    if (id !== null && status !== "missing" && status !== "failed") return [id];
    return npcLookOf(entity.npcId ?? "")?.layers ?? PLAYER_LAYERS;
  }
  if (entity.kind === EntityKind.DUMMY || entity.templateId === "") return [DUMMY_SPRITE];
  return [monsterSpriteId(entity.templateId)];
}
