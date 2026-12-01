// 穿戴、卸下按钮（P2-C04）：走资产命令（request_id、等待、五种结果），提交后等服务端结果才更新装备栏，不做本地成功。
// 不能穿的原因（门派不符、境界不足、战斗中）来自服务端的物品对比回复（block_error_code），这里只显示。
import { useMemo, type ReactElement } from "react";
import type { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { tc } from "../../../i18n/character";
import { errorCopyKey } from "../../../i18n/errors";
import { useAssetCommand, useAssetSnapshot, type AssetSession } from "../../../state/asset";
import type { AssetCommandSpec, ButtonStateProps } from "../../../state/asset";
import { equipSpec, unequipSpec } from "../../../state/asset/inventory-commands";
import { Button } from "../../../ui";

export interface EquipButtonProps {
  readonly session: AssetSession;
  readonly instanceId: string;
  readonly equipSlot: string;
  /** 服务端说现在不能穿的原因；给了就禁用并说明。 */
  readonly blockedBy?: ErrorCode;
}

type Mode = "equip" | "unequip";

function CommandButton({ session, spec, mode, blockedBy }: { readonly session: AssetSession; readonly spec: AssetCommandSpec; readonly mode: Mode; readonly blockedBy?: ErrorCode | undefined }): ReactElement {
  const cmd = useAssetCommand(session, spec);
  const label = tc(mode === "equip" ? "loc.ui.char.equip" : "loc.ui.char.unequip");
  const state: ButtonStateProps = blockedBy === undefined ? cmd.button : { state: "disabled", disabledReason: lookupCopy(errorCopyKey(blockedBy)) };
  return <Button {...state} label={label} variant="secondary" onPress={cmd.submit} />;
}

export function EquipButton({ session, instanceId, equipSlot, blockedBy }: EquipButtonProps): ReactElement {
  const version = useAssetSnapshot(session).assets.items.get(instanceId)?.version ?? 0n;
  const spec = useMemo(() => equipSpec(instanceId, equipSlot, version), [instanceId, equipSlot, version]);
  return <CommandButton session={session} spec={spec} mode="equip" blockedBy={blockedBy} />;
}

export function UnequipButton({ session, instanceId, equipSlot }: Omit<EquipButtonProps, "blockedBy">): ReactElement {
  const version = useAssetSnapshot(session).assets.items.get(instanceId)?.version ?? 0n;
  const spec = useMemo(() => unequipSpec(equipSlot, instanceId, version), [instanceId, equipSlot, version]);
  return <CommandButton session={session} spec={spec} mode="unequip" />;
}
