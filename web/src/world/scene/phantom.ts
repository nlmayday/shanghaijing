// 妖王幻影（P2-A11，ENTITY_KIND_PHANTOM）：外观、模板同所属妖王（按模板 ID 照常取图），不可选中、不出手、4 秒后离开。
// 画成半透明以示区别；点选跳过它（服务端也不接受以它为目标）。
import { EntityKind } from "../../gen/shj/v1/common_types_pb";

/** 幻影的不透明度（表现参数）：看得出是妖王的影子，又和本体分得开。 */
export const PHANTOM_ALPHA = 0.45;

export const isPickable = (kind: EntityKind): boolean => kind !== EntityKind.PHANTOM;

export const entityAlpha = (kind: EntityKind): number => (kind === EntityKind.PHANTOM ? PHANTOM_ALPHA : 1);
