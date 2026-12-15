// 世界侧给的拾取列表源（P2-C13）：附近掉落、在途与结果提示随走动与服务端结果变化，HUD 按轮询间隔读一次；
// 源在内容没变时返回同一个视图对象，这里据此不重渲染。
import { useEffect, useState, type ReactElement } from "react";
import hudConfig from "../hud/hud-config.json";
import type { GainToast } from "../hud/pickup-toasts";
import { LootList, type LootListProps, type LootListView } from "./LootList";

export interface LootSource {
  read(): LootListView;
  /** 成功拾取提示（技能栏上方）；模拟源没有拾取结果时不给。 */
  readonly gains?: () => readonly GainToast[];
  /** 服务端时钟（Unix 毫秒）：掉落的保护与到期是服务端时刻，倒计时要按它算；模拟源不给时用 HUD 的 now。 */
  readonly now?: () => number;
  readonly onPick: LootListProps["onPick"];
  readonly onPickAll: LootListProps["onPickAll"];
}

export interface ConnectedLootListProps {
  readonly source: LootSource;
  readonly now: () => number;
}

export function ConnectedLootList({ source, now }: ConnectedLootListProps): ReactElement | null {
  const [view, setView] = useState<LootListView>(() => source.read());
  useEffect(() => {
    const id = setInterval(() => setView(source.read()), hudConfig.pollMs);
    return () => clearInterval(id);
  }, [source]);
  return <LootList view={view} now={source.now ?? now} onPick={source.onPick} onPickAll={source.onPickAll} />;
}
