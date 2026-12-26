// 换图重建（town01 2026-12-17）：过城门、传送后服务端发新图的初始快照，状态层的 mapId 变了，
// 世界画面（地面、阻挡、地标、寻路与预测）要按新图的烘焙重建。这里只管什么时候重建，重建本身由调用方做。

export interface MapIdSource {
  get(): { readonly mapId: string };
  subscribe(listener: () => void): () => void;
}

/**
 * shown 是当前画着的地图。状态层换成另一张非空地图时调用 rebuild 一次；rebuild 进行中又换了图，
 * 等它结束（成功或失败）后按那时的最新地图再判断一次，中间经过的地图跳过。返回退订函数。
 * leave 在开始重建之前、同一次状态通知里同步调用：调用方在这里停掉旧会话的一切移动输出（town01 2026-12-17
 * 过门坐标 bug：新图加载期间旧会话还在按旧图坐标重发点地路径，服务端在新图上照着走）。
 */
/** onFailed：新图加载失败（烘焙取不到、会话建不起来）时调用，调用方回到角色选择并给恢复入口（P2-C14）。 */
export function watchMapSwitch(
  store: MapIdSource,
  shown: string,
  rebuild: (mapId: string) => Promise<void>,
  leave: () => void = () => undefined,
  onFailed: (mapId: string, err: unknown) => void = () => undefined,
): () => void {
  let current = shown;
  let busy = false;
  let live = true;
  const check = (): void => {
    const next = store.get().mapId;
    if (!live || busy || next === "" || next === current) return;
    current = next;
    leave();
    busy = true;
    rebuild(next)
      .catch((err: unknown) => {
        console.error("[world] map switch failed", next, err);
        if (live) onFailed(next, err);
      })
      .finally(() => {
        busy = false;
        check();
      });
  };
  const off = store.subscribe(check);
  return () => {
    live = false;
    off();
  };
}
