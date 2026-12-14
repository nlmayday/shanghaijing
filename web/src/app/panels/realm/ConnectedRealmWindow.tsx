// 接到资产会话的境界窗口（P2-C06，B09）：境界页取世界状态的节点与修为（调用方给 live）、背包与仓库的下一次扩容；
// 突破走资产命令（目标为下一节点），等服务端结果，被拒显示错误码文案。功法与装配协议未上线，功法页显示即将开放。
import { useEffect, useMemo, useRef, useState, type ReactElement } from "react";
import { useAssetCommand, useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { breakthroughSpec } from "../../../state/asset/realm-commands";
import type { NodeUp } from "../../../state/world/types";
import type { AttrRow } from "../character/character-model";
import { nodeUpOf, realmViewOf, type RealmCultivation } from "./realm-assets";
import type { NodeUpView } from "./realm-model";
import { RealmWindow, type BreakthroughState, type RealmWindowProps } from "./RealmWindow";

/** 境界窗口要的自己状态（世界状态层的子集）。 */
export interface RealmLive {
  readonly realmNode: number;
  readonly cultivation: RealmCultivation | null;
  readonly inCombat: boolean;
  readonly inSafeZone: boolean;
  readonly lastNodeUp: NodeUp | null;
}

export interface ConnectedRealmWindowProps {
  readonly session: AssetSession;
  readonly live: RealmLive;
  /** 服务端属性面板（AttributesSync），节点提升提示按前后两次比较。 */
  readonly attrs: readonly AttrRow[];
  readonly skillName: (skillId: string) => string;
  readonly attrLabel: (attrId: string) => string;
  readonly initial: RealmWindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
}

const noop = (): void => undefined;

/** 节点提升提示：lastNodeUp 换了（按 tick）就用提升前记下的属性与现在比；关掉后同一次不再出。 */
function useNodeUp(up: NodeUp | null, attrs: readonly AttrRow[], skillName: (id: string) => string, attrLabel: (id: string) => string): readonly [NodeUpView | null, () => void] {
  const before = useRef<{ readonly tick: number; readonly attrs: readonly AttrRow[] }>({ tick: up?.tick ?? -1, attrs });
  const [dismissed, setDismissed] = useState<number | null>(null);
  const [notice, setNotice] = useState<NodeUpView | null>(() => (up === null ? null : nodeUpOf(up, attrs, attrs, skillName, attrLabel)));
  useEffect(() => {
    if (up === null || up.tick === before.current.tick) {
      before.current = { tick: before.current.tick, attrs };
      return;
    }
    setNotice(nodeUpOf(up, before.current.attrs, attrs, skillName, attrLabel));
    before.current = { tick: up.tick, attrs };
  }, [up, attrs, skillName, attrLabel]);
  const shown = up !== null && dismissed !== up.tick ? notice : null;
  return [shown, () => setDismissed(up?.tick ?? null)];
}

function breakthroughOf(button: { readonly state: string; readonly errorText?: string }): BreakthroughState {
  return { pending: button.state === "pending", error: button.state === "error" ? (button.errorText ?? "") : null };
}

export function ConnectedRealmWindow({ session, live, attrs, skillName, attrLabel, initial, inline, onClose }: ConnectedRealmWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const realm = realmViewOf(live, snapshot.assets, skillName);
  const spec = useMemo(() => breakthroughSpec(live.realmNode + 1), [live.realmNode]);
  const cmd = useAssetCommand(session, spec);
  const [nodeUp, dismissNodeUp] = useNodeUp(live.lastNodeUp, attrs, skillName, attrLabel);
  return (
    <RealmWindow
      phase={realm === null ? "loading" : "ready"}
      initialTab="realm"
      realm={realm}
      arts={null}
      nodeUp={nodeUp}
      nowMs={Date.now()}
      inCombat={live.inCombat}
      outsideSafeZone={!live.inSafeZone}
      breakthrough={breakthroughOf(cmd.button)}
      initial={initial}
      inline={inline ?? false}
      onClose={onClose}
      onBreakthrough={cmd.submit}
      onDismissNodeUp={dismissNodeUp}
      onConfirmSwitch={noop}
      onDecision={noop}
      onDraftLoadout={noop}
      onSubmitLoadout={noop}
    />
  );
}
