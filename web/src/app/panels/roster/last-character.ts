// 刚才进入世界的角色 ID，记在本标签页的 sessionStorage：世界页整页刷新后回到选角，默认选中它，按回车就能进（2026-12-15）。
export type LastCharacterStorage = Pick<Storage, "getItem" | "setItem">;

const KEY = "shj.world.last_character";

export function browserLastCharacterStorage(): LastCharacterStorage | null {
  try {
    return window.sessionStorage;
  } catch {
    return null;
  }
}

export function readLastCharacter(storage: LastCharacterStorage | null): string | null {
  try {
    return storage?.getItem(KEY) ?? null;
  } catch {
    return null;
  }
}

export function writeLastCharacter(storage: LastCharacterStorage | null, characterId: string): void {
  try {
    storage?.setItem(KEY, characterId);
  } catch {
    // 存储不可用（隐私模式、配额满）：刷新后照旧选最近登录的角色。
  }
}
