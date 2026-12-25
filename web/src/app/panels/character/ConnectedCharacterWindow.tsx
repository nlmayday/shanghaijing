// 接到资产会话的角色窗口（P2-C04）：装备栏由资产状态层填充，快照前加载中；卸下走资产命令。
// 穿戴从背包发起（EquipButton），不在本窗口里。属性行与身份由调用方给（服务端属性面板）。
import type { ReactElement } from "react";
import { lookupCopy } from "../../../i18n";
import { assetErrorCopyKey } from "../../../i18n/errors";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { unequipSpec } from "../../../state/asset/inventory-commands";
import { targetBusy, type AssetSnapshot, type CommandEntry } from "../../../state/asset/table";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import type { AttributeDetailView } from "../../../gen/shj/v1/world_combat_pb";
import { instanceNameKey } from "../bag/bag-assets";
import { withAttrDetail } from "./attr-detail-model";
import { characterViewFromAssets, type CharacterIdentity, type EquipCatalog } from "./character-assets";
import { CharacterWindow, type CharacterWindowProps } from "./CharacterWindow";

export type ConnectedCharacterWindowProps = Omit<CharacterWindowProps, "phase" | "character" | "onUnequip" | "notice" | "onDismissNotice" | "onInspect"> & {
  /** 打开装备详情发 asset.instance.inspected（06_data/03）。 */
  readonly telemetry?: UiTelemetry | undefined;
  readonly session: AssetSession;
  readonly identity: CharacterIdentity;
  readonly catalog: EquipCatalog;
  /** 属性明细（UI-CHAR-002，服务端订阅推送）；没有时属性行不带来源。 */
  readonly detail?: AttributeDetailView | null;
};

/** 卸下命令里最近一条已有结果且没成功的（被拒、最终失败、可重试失败）。 */
function unequipFailure(snapshot: AssetSnapshot): CommandEntry | undefined {
  return [...snapshot.commands.values()].find((e) => e.key.startsWith("unequip:") && (e.phase === "rejected" || e.phase === "failed" || e.phase === "retryable"));
}

export function ConnectedCharacterWindow({ session, identity, catalog, detail = null, telemetry, ...rest }: ConnectedCharacterWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const failure = unequipFailure(snapshot);
  const nameOf = (instanceId: string): string | null => {
    const item = snapshot.assets.items.get(instanceId);
    return item === undefined ? null : catalog.name(instanceNameKey(item));
  };
  const attrs = withAttrDetail(identity.attrs, detail, nameOf);
  const character = characterViewFromAssets(snapshot.assets, attrs === identity.attrs ? identity : { ...identity, attrs }, catalog, (id) => targetBusy(snapshot, id));
  return (
    <CharacterWindow
      {...rest}
      phase={character === null ? "loading" : "ready"}
      character={character}
      onUnequip={(slot, item) => {
        const version = snapshot.assets.items.get(item.instanceId)?.version ?? 0n;
        if (failure !== undefined) session.dismiss(failure.key);
        session.submit(unequipSpec(slot, item.instanceId, version));
      }}
      notice={failure === undefined ? undefined : lookupCopy(assetErrorCopyKey(failure.errorCode, failure.operation))}
      onDismissNotice={() => {
        if (failure !== undefined) session.dismiss(failure.key);
      }}
      onInspect={telemetry === undefined ? undefined : (instanceId) => telemetry.emit({ name: "asset.instance.inspected", instance_id: instanceId, entry_screen: "UI-CHAR-001" })}
    />
  );
}
