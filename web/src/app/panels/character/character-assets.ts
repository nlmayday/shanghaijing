// 角色窗口的装备栏由资产状态层填充（P2-C04）：只搬运服务端视图里的字段，不计算任何属性或资产数值。
// 属性行（有效值、上限、溢出）由调用方的服务端属性面板给出（AttributesSync 不带上限与溢出，缺口已记）。
import { instanceNameKey } from "../bag/bag-assets";
import type { ResourceId } from "../../../assets/manifest";
import { Binding, ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { containerEntries, containerOf, type AssetState } from "../../../state/asset/view";
import type { QualityId } from "../../../ui";
import { EQUIP_SLOTS, type AttrRow, type CharacterView, type EquipSlot, type EquippedItem } from "./character-model";

export interface EquipCatalog {
  readonly name: (nameKey: string) => string;
  /** 装备模板 → 图标资源 ID；不给或返回 undefined 时只显示品阶框。 */
  readonly iconId?: (templateId: string) => ResourceId | undefined;
}

export interface CharacterIdentity {
  readonly name: string;
  readonly classId: string;
  readonly realmNode: number;
  readonly attrs: readonly AttrRow[];
}

const QUALITY_IDS: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];
const isQuality = (id: string): id is QualityId => (QUALITY_IDS as readonly string[]).includes(id);
const isSlot = (id: string): id is EquipSlot => (EQUIP_SLOTS as readonly string[]).includes(id);

/** 角色总览视图；还没有穿戴容器快照时为 null（窗口显示加载中）。 */
export function characterViewFromAssets(assets: AssetState, identity: CharacterIdentity, catalog: EquipCatalog, isBusy: (id: string) => boolean): CharacterView | null {
  if (containerOf(assets, ContainerKind.EQUIPPED) === null) return null;
  const equipped: Partial<Record<EquipSlot, EquippedItem>> = {};
  for (const e of containerEntries(assets, ContainerKind.EQUIPPED)) {
    if (e.instance === null || !isSlot(e.equipSlot)) continue;
    const i = e.instance;
    const iconId = catalog.iconId?.(i.templateId);
    equipped[e.equipSlot] = {
      instanceId: i.instanceId,
      name: catalog.name(instanceNameKey(i)),
      quality: isQuality(i.qualityId) ? i.qualityId : "fan",
      bound: i.binding === Binding.CHARACTER || i.binding === Binding.ACCOUNT,
      locked: i.locked,
      pending: isBusy(i.instanceId),
      ...(iconId === undefined ? {} : { iconId }),
    };
  }
  return { name: identity.name, classId: identity.classId, realmNode: identity.realmNode, equipped, attrs: identity.attrs };
}
