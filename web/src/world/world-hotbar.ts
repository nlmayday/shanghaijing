// 快捷栏布局接服务端（P2-C17，P2-B16）：本角色的 HotbarView 与 HotbarWrite，一次只在途一条（serial-writer），
// 在途时的新布局只留最后一份（整份替换）。进世界时建、离开时 dispose。
import type { HotbarView } from "../gen/shj/v1/asset_pb";
import { browserHotbarStorage, createLocalHotbarStore, type HotbarStore } from "../app/panels/hud/hotbar-layout";
import { createServerHotbarStore } from "../app/panels/hud/server-hotbar";
import type { AssetSession } from "../state/asset";
import { hotbarWriteSpec, type HotbarSlotInput } from "../state/asset/settings-commands";
import { createSerialWriter, writerSessionOf } from "./serial-writer";

const KEY = hotbarWriteSpec([], 0n).key;

export interface WorldHotbar {
  readonly store: HotbarStore;
  readonly dispose: () => void;
}

export function createWorldHotbar(session: Pick<AssetSession, "get" | "subscribe" | "submit" | "dismiss">, roleId: string): WorldHotbar {
  const writer = createSerialWriter<HotbarView, readonly HotbarSlotInput[]>({
    key: KEY,
    merge: (_pending, next) => next,
    spec: (slots, version) => hotbarWriteSpec(slots, version),
    keysOf: () => ["hotbar"],
  });
  writer.attach(writerSessionOf(session, (snap) => snap.assets.hotbar));
  const storage = browserHotbarStorage();
  const store = createServerHotbarStore({
    view: writer.view,
    subscribe: writer.subscribe,
    send: writer.send,
    busy: () => writer.pendingKeys().length > 0,
    local: createLocalHotbarStore(storage, roleId),
    storage,
    roleId,
  });
  return {
    store,
    dispose: () => {
      store.dispose();
      writer.detach();
    },
  };
}
