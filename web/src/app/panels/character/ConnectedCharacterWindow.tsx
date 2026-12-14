// 接到资产会话的角色窗口（P2-C04）：装备栏由资产状态层填充，快照前加载中；卸下走资产命令。
// 穿戴从背包发起（EquipButton），不在本窗口里。属性行与身份由调用方给（服务端属性面板）。
import type { ReactElement } from "react";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { targetBusy } from "../../../state/asset/table";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import { characterViewFromAssets, type CharacterIdentity, type EquipCatalog } from "./character-assets";
import { CharacterWindow, type CharacterWindowProps } from "./CharacterWindow";
import { UnequipButton } from "./EquipButtons";

export type ConnectedCharacterWindowProps = Omit<CharacterWindowProps, "phase" | "character" | "renderActions" | "onInspect"> & {
  /** 打开装备详情发 asset.instance.inspected（06_data/03）。 */
  readonly telemetry?: UiTelemetry | undefined;
  readonly session: AssetSession;
  readonly identity: CharacterIdentity;
  readonly catalog: EquipCatalog;
};

export function ConnectedCharacterWindow({ session, identity, catalog, telemetry, ...rest }: ConnectedCharacterWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const character = characterViewFromAssets(snapshot.assets, identity, catalog, (id) => targetBusy(snapshot, id));
  return (
    <CharacterWindow
      {...rest}
      phase={character === null ? "loading" : "ready"}
      character={character}
      renderActions={(slot, item) => <UnequipButton session={session} instanceId={item.instanceId} equipSlot={slot} />}
      onInspect={telemetry === undefined ? undefined : (instanceId) => telemetry.emit({ name: "asset.instance.inspected", instance_id: instanceId, entry_screen: "UI-CHAR-001" })}
    />
  );
}
