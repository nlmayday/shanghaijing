// 文案表与代码对照：文案表里有但代码没用到的键、代码里用了但文案表没有的键，都报出。
// 用法：node scripts/check-i18n.ts
// 代码里拼出来的键（模板串 `loc.ui.quality.${id}`）按前缀计：前缀下的键都算用到，前缀下一个键都没有算缺失。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

export const KEY_PATTERN = /^loc\.[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$/u;

const LITERAL_KEY = /["'`](loc\.[a-z][a-z0-9_]*(?:\.[a-z0-9_]+)+)["'`]/gu;
const TEMPLATE_PREFIX = /`(loc\.[a-z][a-z0-9_.]*\.)\$\{/gu;

// 配置内容文案（门派、技能、状态、功法）由 data/config 里的 name_key、desc_key 引用，代码里不出现字面键，不按“没用到”报。
// 它们是否被配置引用由服务端的配置测试检查（P1-F01）。
const CONFIG_DOMAINS = ["loc.class.", "loc.skill.", "loc.status.", "loc.manual.", "loc.effect.", "loc.realm.", "loc.world.", "loc.npc.", "loc.tutorial.", "loc.quest.", "loc.dialogue.", "loc.loot.profile.", "loc.eco.currency."];
// loc.loot.profile.*：掉落方案名（loot 配置的 display_name_key）。
// loc.quest.*、loc.dialogue.*：任务名、目标、奖励包与对白（data/config/quest 的键），覆盖由 src/i18n/quest-copy.test.ts 检查。
// loc.tutorial.*：教学名、标题与提示（tutorial_*.yaml 的键，经 TutorialStep 下发），覆盖由 src/i18n/tutorial-copy.test.ts 检查。
// loc.npc.*：NPC 名、服务名与服务拒绝原因（npcs.yaml、shops.yaml 的键，经外观与菜单下发），按配置内容算，覆盖由 src/i18n/npc-names.test.ts 检查。
// 物品模板名（data/config/item/item_templates.yaml 的 display_name_key，经 StackView.name_key 下发）：同上按配置内容算；
// 配置里每个键都有文案由 src/i18n/item-names.test.ts 检查。界面键 loc.item.slot.* 等不是这个形状，照常检查。
const CONFIG_KEY = /^loc\.item\.[a-z0-9_]+\.name$/u;

export interface SourceFile {
  readonly file: string;
  readonly text: string;
}

export interface CopyUsageReport {
  readonly unused: readonly string[];
  readonly missing: readonly { readonly key: string; readonly file: string }[];
}

export function checkCopyUsage(table: Readonly<Record<string, string>>, sources: readonly SourceFile[]): CopyUsageReport {
  const keys = Object.keys(table);
  const used = new Set<string>();
  const missing: { key: string; file: string }[] = [];
  for (const { file, text } of sources) {
    for (const m of text.matchAll(LITERAL_KEY)) {
      const key = m[1] ?? "";
      if (key in table) used.add(key);
      else missing.push({ key, file });
    }
    for (const m of text.matchAll(TEMPLATE_PREFIX)) {
      const prefix = m[1] ?? "";
      const hits = keys.filter((k) => k.startsWith(prefix));
      if (hits.length === 0) missing.push({ key: `${prefix}*`, file });
      hits.forEach((k) => used.add(k));
    }
  }
  return { unused: keys.filter((k) => !used.has(k) && !CONFIG_DOMAINS.some((d) => k.startsWith(d)) && !CONFIG_KEY.test(k)).sort(), missing };
}

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return name === "gen" || name === "locales" ? [] : walk(full);
    return /\.(ts|tsx)$/u.test(name) && !/\.test\.tsx?$/u.test(name) ? [full] : [];
  });
}

async function main(): Promise<void> {
  const root = fileURLToPath(new URL("..", import.meta.url));
  const { zhCN: main } = (await import("../src/i18n/locales/zh-CN.ts")) as { zhCN: Record<string, string> };
  // 随分包懒加载的单独文案表（HUD、背包、角色、仓库、境界与功法、商店、任务、新手引导、地图、设置、删除角色、拾取、物品提示、世界通用、世界后加载、样张）与主表合并检查：键不能重名，用没用到一起算。
  const { zhCNHud } = (await import("../src/i18n/locales/zh-CN-hud.ts")) as { zhCNHud: Record<string, string> };
  const { zhCNBag } = (await import("../src/i18n/locales/zh-CN-bag.ts")) as { zhCNBag: Record<string, string> };
  const { zhCNCharacter } = (await import("../src/i18n/locales/zh-CN-character.ts")) as { zhCNCharacter: Record<string, string> };
  const { zhCNWarehouse } = (await import("../src/i18n/locales/zh-CN-warehouse.ts")) as { zhCNWarehouse: Record<string, string> };
  const { zhCNRealm } = (await import("../src/i18n/locales/zh-CN-realm.ts")) as { zhCNRealm: Record<string, string> };
  const { zhCNShop } = (await import("../src/i18n/locales/zh-CN-shop.ts")) as { zhCNShop: Record<string, string> };
  const { zhCNQuest } = (await import("../src/i18n/locales/zh-CN-quest.ts")) as { zhCNQuest: Record<string, string> };
  const { zhCNTutorial } = (await import("../src/i18n/locales/zh-CN-tutorial.ts")) as { zhCNTutorial: Record<string, string> };
  const { zhCNMap } = (await import("../src/i18n/locales/zh-CN-map.ts")) as { zhCNMap: Record<string, string> };
  const { zhCNSettings } = (await import("../src/i18n/locales/zh-CN-settings.ts")) as { zhCNSettings: Record<string, string> };
  const { zhCNRoleDelete } = (await import("../src/i18n/locales/zh-CN-role-delete.ts")) as { zhCNRoleDelete: Record<string, string> };
  const { zhCNLoot } = (await import("../src/i18n/locales/zh-CN-loot.ts")) as { zhCNLoot: Record<string, string> };
  const { zhCNAccount } = (await import("../src/i18n/locales/zh-CN-account.ts")) as { zhCNAccount: Record<string, string> };
  const { zhCNItems } = (await import("../src/i18n/locales/zh-CN-items.ts")) as { zhCNItems: Record<string, string> };
  const { zhCNNpc } = (await import("../src/i18n/locales/zh-CN-npc.ts")) as { zhCNNpc: Record<string, string> };
  const { zhCNNpcMenu } = (await import("../src/i18n/locales/zh-CN-npc-menu.ts")) as { zhCNNpcMenu: Record<string, string> };
  const { zhCNItemTip } = (await import("../src/i18n/locales/zh-CN-item-tip.ts")) as { zhCNItemTip: Record<string, string> };
  const { zhCNWorld } = (await import("../src/i18n/locales/zh-CN-world.ts")) as { zhCNWorld: Record<string, string> };
  const { zhCNWorldLate } = (await import("../src/i18n/locales/zh-CN-world-late.ts")) as { zhCNWorldLate: Record<string, string> };
  const { zhCNGallery } = (await import("../src/i18n/locales/zh-CN-gallery.ts")) as { zhCNGallery: Record<string, string> };
  let zhCN: Record<string, string> = main;
  for (const table of [zhCNHud, zhCNBag, zhCNCharacter, zhCNWarehouse, zhCNRealm, zhCNShop, zhCNQuest, zhCNTutorial, zhCNMap, zhCNSettings, zhCNRoleDelete, zhCNLoot, zhCNAccount, zhCNItems, zhCNNpc, zhCNNpcMenu, zhCNItemTip, zhCNWorld, zhCNWorldLate, zhCNGallery]) {
    const dup = Object.keys(table).filter((k) => k in zhCN);
    for (const k of dup) console.error(`文案键在两张表里重名：${k}`);
    if (dup.length > 0) process.exit(1);
    zhCN = { ...zhCN, ...table };
  }
  const badNames = Object.keys(zhCN).filter((k) => !KEY_PATTERN.test(k));
  const sources = walk(join(root, "src")).map((f) => ({ file: relative(root, f), text: readFileSync(f, "utf8") }));
  const report = checkCopyUsage(zhCN, sources);
  for (const k of badNames) console.error(`文案键格式不对（应为 loc.<域>.<对象>[.<字段>]）：${k}`);
  for (const k of report.unused) console.error(`文案表里有、代码没用到：${k}`);
  for (const m of report.missing) console.error(`代码用了、文案表没有：${m.key}（${m.file}）`);
  if (badNames.length + report.unused.length + report.missing.length > 0) process.exit(1);
  console.log(`文案检查通过（${Object.keys(zhCN).length} 个键）`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) await main();
