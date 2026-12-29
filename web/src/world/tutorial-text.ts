// 世界里的教学文案查找：服务端下发的键可能是物品名（一键跳过的发放物，物品文案表随世界分包加载），先查物品表，再走教学的查找。
import { hasItemCopy, itemCopy } from "../i18n/items";
import { tutorialText } from "../i18n/tutorial";

export function worldTutorialText(key: string): string {
  return hasItemCopy(key) ? itemCopy(key) : tutorialText(key);
}
