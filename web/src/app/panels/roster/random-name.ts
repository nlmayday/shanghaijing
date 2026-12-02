// 建角页“随机名”：从文案表里的姓氏与名字用字池各取一个字。只是输入辅助，名字是否可用仍以服务端为准。
// 随机源可注入（默认 Math.random）：这是界面输入辅助，不属于玩法随机。
import { ta } from "../../../i18n/account";

const pool = (raw: string): readonly string[] => raw.split(",").filter((c) => c.length > 0);

function pick(chars: readonly string[], rng: () => number): string {
  const i = Math.min(chars.length - 1, Math.floor(rng() * chars.length));
  return chars[i] ?? "";
}

export function randomRoleName(rng: () => number = Math.random): string {
  const surname = pick(pool(ta("loc.ui.role.name_pool.surname")), rng);
  const given = pick(pool(ta("loc.ui.role.name_pool.given")), rng);
  return `${surname}${given}`;
}
