// 跨图加载失败的恢复记录（P2-C14）：世界页换图时新图加载失败，记下角色与目标地图、回到角色选择；
// 选角页取到这条记录就选中该角色、显示失败原因与“重试进入”（取一次就清掉，刷新不再出现）。记在本标签页的 sessionStorage。
export type WorldRecoverStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

export interface WorldRecover {
  readonly characterId: string;
  readonly mapId: string;
}

const KEY = "shj.world.recover";

export function browserWorldRecoverStorage(): WorldRecoverStorage | null {
  try {
    return window.sessionStorage;
  } catch {
    return null;
  }
}

export function writeWorldRecover(storage: WorldRecoverStorage | null, recover: WorldRecover): void {
  try {
    storage?.setItem(KEY, JSON.stringify(recover));
  } catch {
    // 存储不可用：回到选角后照常显示，只是没有失败说明。
  }
}

export function takeWorldRecover(storage: WorldRecoverStorage | null): WorldRecover | null {
  try {
    const raw = storage?.getItem(KEY) ?? null;
    if (raw === null) return null;
    storage?.removeItem(KEY);
    const v = JSON.parse(raw) as Partial<WorldRecover> | null;
    return typeof v?.characterId === "string" && v.characterId !== "" && typeof v.mapId === "string" ? { characterId: v.characterId, mapId: v.mapId } : null;
  } catch {
    return null;
  }
}
