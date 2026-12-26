// 实体表 → 显示对象的同步骨架：进入时从对象池取（没有才新建），离开时归还。
// 显示对象的数量只由实体表决定（可见实体只来自服务端的进入与离开消息），没有任何按画面或画质增减的逻辑。
export interface EntitySyncDeps<V, E> {
  create(): V;
  /** 实体进入：把静态数据（资源、名字）绑到显示对象并显示。 */
  enter(view: V, entity: E): void;
  /** 实体离开：隐藏并复位，之后进池。 */
  leave(view: V): void;
  /** 离开时是否先暂留（死亡移除的怪物播倒下淡出，手感裁定③）；暂留的由调用方播完后 release。 */
  keep?(id: bigint, entity: E): boolean;
}

export interface EntitySync<V, E> {
  sync(entities: ReadonlyMap<bigint, E>): void;
  get(id: bigint): V | undefined;
  forEach(fn: (id: bigint, view: V, entity: E) => void): void;
  size(): number;
  /** 累计新建的显示对象个数（对象池之外的增长）。 */
  created(): number;
  pooled(): number;
  /** 离开后暂留中的显示对象（带离开前最后一份实体）。 */
  forEachLingering(fn: (id: bigint, view: V, entity: E) => void): void;
  /** 归还一个暂留中的显示对象。 */
  release(id: bigint): void;
  /** 全部归还（含暂留中的）。 */
  clear(): void;
}

interface Live<V, E> {
  readonly view: V;
  entity: E;
}

export function createEntitySync<V, E>(deps: EntitySyncDeps<V, E>): EntitySync<V, E> {
  const live = new Map<bigint, Live<V, E>>();
  const lingering = new Map<bigint, Live<V, E>>();
  const idle: V[] = [];
  let created = 0;

  const release = (id: bigint, item: Live<V, E>): void => {
    deps.leave(item.view);
    idle.push(item.view);
    live.delete(id);
  };
  const releaseLingering = (id: bigint): void => {
    const item = lingering.get(id);
    if (!item) return;
    lingering.delete(id);
    deps.leave(item.view);
    idle.push(item.view);
  };

  return {
    sync(entities) {
      for (const [id, item] of live) {
        if (entities.has(id)) continue;
        if (deps.keep?.(id, item.entity) === true) {
          live.delete(id);
          lingering.set(id, item);
        } else release(id, item);
      }
      for (const [id, entity] of entities) {
        if (lingering.has(id)) releaseLingering(id);
        const have = live.get(id);
        if (have) {
          have.entity = entity;
          continue;
        }
        const view = idle.pop() ?? (created += 1, deps.create());
        deps.enter(view, entity);
        live.set(id, { view, entity });
      }
    },
    get: (id) => live.get(id)?.view,
    forEach(fn) {
      for (const [id, item] of live) fn(id, item.view, item.entity);
    },
    size: () => live.size,
    created: () => created,
    pooled: () => idle.length,
    forEachLingering(fn) {
      for (const [id, item] of lingering) fn(id, item.view, item.entity);
    },
    release: releaseLingering,
    clear() {
      for (const [id, item] of live) release(id, item);
      for (const id of [...lingering.keys()]) releaseLingering(id);
    },
  };
}
