// 接到资产会话的境界窗口（P2-C06，B09）：境界页取世界状态的节点与修为（调用方给 live）、背包与仓库的下一次扩容；
// 突破走资产命令（目标为下一节点），等服务端结果，被拒显示错误码文案。
// 功法页（P2-A09、P2-A09b）：视图取世界状态的功法与技能栏（live.arts）；切换走 MANUAL_SWITCH，保存装配走 SKILL_LOADOUT_SET，
// 装配违规被拒时按服务端给的违规种类写明是哪条规则，改草稿后说明收起。
import { useEffect, useMemo, useRef, useState, type ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { realmNodeLabel } from "../../../i18n/realm";
import { tr } from "../../../i18n/realm-panel";
import { useAssetCommand, useAssetSnapshot, type AssetSession } from "../../../state/asset";
import type { AssetCommandSpec } from "../../../state/asset/command";
import { buttonStateOf, commandControl } from "../../../state/asset/control";
import { breakthroughSpec, manualSwitchSpec, skillLoadoutSpec } from "../../../state/asset/realm-commands";
import type { AssetSnapshot } from "../../../state/asset/table";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import type { NodeUp } from "../../../state/world/types";
import type { AttrRow } from "../character/character-model";
import { artsViewOf, type ArtsSource } from "./arts-assets";
import { loadoutViolationText } from "./arts-violation";
import { nodeUpOf, realmViewOf, type RealmCultivation } from "./realm-assets";
import { REALM_SCREEN, type ArtsView, type NodeUpView } from "./realm-model";
import { RealmWindow, type BreakthroughState, type RealmWindowProps } from "./RealmWindow";

/** 境界窗口要的自己状态（世界状态层的子集）。 */
export interface RealmLive {
  readonly realmNode: number;
  readonly cultivation: RealmCultivation | null;
  readonly inCombat: boolean;
  readonly inSafeZone: boolean;
  readonly lastNodeUp: NodeUp | null;
  /** 功法页要的自身状态；快照未到时为 null（功法页显示即将开放）。 */
  readonly arts: ArtsSource | null;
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
  /** 切换确认框的决定发 ui.confirm.decided（06_data/03 §9）。 */
  readonly telemetry?: UiTelemetry | undefined;
}

const SWITCH_CONFIRM_TYPE = "manual_switch";

/** 切换确认框的决定；费用取服务端下发的下一次费用，免费或未下发记 0。 */
function emitSwitchDecision(telemetry: UiTelemetry | undefined, arts: ArtsView | null, decision: "confirm" | "cancel"): void {
  if (telemetry === undefined || arts === null) return;
  telemetry.emit({
    name: "ui.confirm.decided",
    screen_id: REALM_SCREEN.arts,
    confirm_type: SWITCH_CONFIRM_TYPE,
    risk_items: "",
    cost: arts.switchCost.free ? 0 : (arts.switchCost.amount ?? 0),
    accepted: decision === "confirm",
    ...(decision === "cancel" ? { cancel_reason: "cancel" } : {}),
  });
}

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

const IDLE: BreakthroughState = { pending: false, error: null };

/** 按命令键取进行状态与拒绝原因（切换与装配的键随功法、槽位变，不能用固定 spec 的 hook）。 */
function commandStateOf(snapshot: AssetSnapshot, spec: AssetCommandSpec | null): BreakthroughState {
  return spec === null ? IDLE : breakthroughOf(buttonStateOf(commandControl(snapshot, spec)));
}

// 效果名键照配置 display_name_key 的写法（effects.yaml）；被动效果名覆盖由 i18n/passive-names.test.ts 检查，
// 文案表里没有时略去，由节点通用说明兜底。
const effectName = (id: string): string => {
  const key = `loc.effect.${id}.name`;
  return hasCopy(key) ? lookupCopy(key) : "";
};
const passiveFallback = (node: number): string => tr("loc.ui.art.node_passive", { node: realmNodeLabel(node) });

/** 装配被拒说明：带违规原因的写明规则，其余写错误码文案；没有被拒为 null。 */
function loadoutRuleOf(snapshot: AssetSnapshot, spec: AssetCommandSpec | null, skillName: (id: string) => string): string | null {
  if (spec === null) return null;
  const state = commandStateOf(snapshot, spec);
  if (state.error === null) return null;
  const rejected = snapshot.commands.get(spec.key)?.loadoutRejected;
  return (rejected === undefined ? null : loadoutViolationText(rejected, skillName)) ?? state.error;
}

interface ArtsWiring {
  readonly arts: ArtsView | null;
  readonly switchState: BreakthroughState;
  readonly onConfirmSwitch: (manualId: string) => void;
  readonly onDraftLoadout: () => void;
  readonly onSubmitLoadout: (ids: readonly (string | null)[]) => void;
}

function useArts(session: AssetSession, snapshot: AssetSnapshot, source: ArtsSource | null, skillName: (id: string) => string): ArtsWiring {
  const [switchSpec, setSwitchSpec] = useState<AssetCommandSpec | null>(null);
  const [loadoutSpec, setLoadoutSpec] = useState<AssetCommandSpec | null>(null);
  const base = useMemo(() => (source === null ? null : artsViewOf(source, effectName, passiveFallback)), [source]);
  const rule = loadoutRuleOf(snapshot, loadoutSpec, skillName);
  const submit = (spec: AssetCommandSpec, keep: (s: AssetCommandSpec) => void): void => {
    keep(spec);
    session.submit(spec);
  };
  return {
    arts: base === null ? null : { ...base, ruleViolation: rule },
    switchState: commandStateOf(snapshot, switchSpec),
    onConfirmSwitch: (manualId) => submit(manualSwitchSpec(manualId), setSwitchSpec),
    onDraftLoadout: () => setLoadoutSpec(null),
    onSubmitLoadout: (ids) => submit(skillLoadoutSpec(ids), setLoadoutSpec),
  };
}

export function ConnectedRealmWindow({ session, live, attrs, skillName, attrLabel, initial, inline, onClose, telemetry }: ConnectedRealmWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const realm = realmViewOf(live, snapshot.assets, skillName);
  const spec = useMemo(() => breakthroughSpec(live.realmNode + 1), [live.realmNode]);
  const cmd = useAssetCommand(session, spec);
  const [nodeUp, dismissNodeUp] = useNodeUp(live.lastNodeUp, attrs, skillName, attrLabel);
  const arts = useArts(session, snapshot, live.arts, skillName);
  return (
    <RealmWindow
      phase={realm === null ? "loading" : "ready"}
      // K 打开默认在功法页，境界是同一窗口的页签（巡检 2026-12-29，总指挥裁定 10）。
      initialTab="arts"
      realm={realm}
      arts={arts.arts}
      switchState={arts.switchState}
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
      onConfirmSwitch={arts.onConfirmSwitch}
      onDecision={(d) => emitSwitchDecision(telemetry, arts.arts, d)}
      onDraftLoadout={arts.onDraftLoadout}
      onSubmitLoadout={arts.onSubmitLoadout}
    />
  );
}
