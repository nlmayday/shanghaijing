// 不按普通单位处理的实体种类。
// 妖王幻影（P2-A11，ENTITY_KIND_PHANTOM）：外观、模板同所属妖王（按模板 ID 照常取图），不可选中、不出手、4 秒后离开。
// 画成半透明以示区别；点选跳过它（服务端也不接受以它为目标）。
// 界碑（P2-C10 接 S07h，ENTITY_KIND_WAYSTONE）：不可攻击、不能当目标；界碑的样子由地图烘焙的地标美术画，实体不再画成单位。
import { EntityKind } from "../../gen/shj/v1/common_types_pb";

/** 幻影的不透明度（表现参数）：看得出是妖王的影子，又和本体分得开。 */
export const PHANTOM_ALPHA = 0.45;

export const isPickable = (kind: EntityKind): boolean => kind !== EntityKind.PHANTOM && kind !== EntityKind.WAYSTONE;

export const entityAlpha = (kind: EntityKind): number => (kind === EntityKind.PHANTOM ? PHANTOM_ALPHA : 1);

let lastIn: ReadonlyMap<bigint, { readonly kind: EntityKind }> | null = null;
let lastOut: ReadonlyMap<bigint, { readonly kind: EntityKind }> | null = null;

/** 要画成单位的实体：去掉界碑。没有界碑原表照用；同一张表（状态不可变，引用相同即内容相同）只算一次。 */
export function unitEntities<E extends { readonly kind: EntityKind }>(entities: ReadonlyMap<bigint, E>): ReadonlyMap<bigint, E> {
  if (entities === lastIn) return lastOut as ReadonlyMap<bigint, E>;
  let out: ReadonlyMap<bigint, E> = entities;
  for (const e of entities.values()) {
    if (e.kind !== EntityKind.WAYSTONE) continue;
    out = new Map([...entities].filter(([, v]) => v.kind !== EntityKind.WAYSTONE));
    break;
  }
  lastIn = entities;
  lastOut = out;
  return out;
}
