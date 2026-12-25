// 命令表 → 通用控件外观（P2-C01）：ui/Button 的五态与 ui/ConfirmDialog 的 idle/pending/querying/error（04_ux/01 §5）。
// 文案走文案表：错误按错误码名得出键（i18n/errors.ts），查询中与对象被占用用已有键。
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { hasCopy, lookupCopy, t } from "../../i18n";
import { errorCopyKey } from "../../i18n/errors";
import type { AssetCommandSpec } from "./command";
import { operationQuerying, targetBusy, type AssetSnapshot } from "./table";

/** offline：断线或重连中（DEC-2026-162）；querying：同类命令在查结果；target-pending：对象被别的命令占用。 */
export type DisabledReason = "offline" | "querying" | "target-pending";

export type CommandControl =
  | { readonly kind: "idle" | "pending" | "querying" | "success" }
  | { readonly kind: "error"; readonly code: ErrorCode; readonly retrySameId: boolean; readonly slotFull?: { readonly kind: number; readonly cap: number } }
  | { readonly kind: "disabled"; readonly reason: DisabledReason };

export type ButtonStateProps =
  | { readonly state: "idle" | "pending" | "success" }
  | { readonly state: "error"; readonly errorText: string }
  | { readonly state: "disabled"; readonly disabledReason: string };

export type DialogStateProps = ButtonStateProps | { readonly state: "querying" };

type Spec = Pick<AssetCommandSpec, "key" | "operation" | "targetIds">;

/** 这个按钮现在的状态：自己的命令优先；没有进行中的命令时，同类在查询或对象被占用则禁用。 */
export function commandControl(snapshot: AssetSnapshot, spec: Spec, isBusy: (id: string) => boolean = (id) => targetBusy(snapshot, id)): CommandControl {
  const entry = snapshot.commands.get(spec.key);
  if (entry?.phase === "pending" || entry?.phase === "querying") return { kind: entry.phase };
  if (snapshot.link !== "online") return { kind: "disabled", reason: "offline" };
  if (operationQuerying(snapshot, spec.operation)) return { kind: "disabled", reason: "querying" };
  if (spec.targetIds.some(isBusy)) return { kind: "disabled", reason: "target-pending" };
  if (entry === undefined) return { kind: "idle" };
  if (entry.phase === "success") return { kind: "success" };
  const slotFull = entry.slotFull === undefined ? {} : { slotFull: entry.slotFull };
  return { kind: "error", code: entry.errorCode, retrySameId: entry.phase === "retryable", ...slotFull };
}

const disabledText = (reason: DisabledReason): string => {
  if (reason === "offline") return t("loc.ui.asset.offline");
  return reason === "querying" ? t("loc.ui.confirm.querying") : lookupCopy(errorCopyKey(ErrorCode.ASSET_PENDING));
};

// QuestKind 数值（MAIN 1、SIDE 2、TUTORIAL 3）→ 类别名键；这个文件在首屏包里，不引入生成的任务枚举模块。
const KIND_KEY: ReadonlyMap<number, string> = new Map([
  [1, "loc.ui.quest.kind.main"],
  [2, "loc.ui.quest.kind.side"],
  [3, "loc.ui.quest.kind.tutorial"],
]);

/** 错误原因：任务栏已满且类别已知时写类别名与上限（ISS-325②），其余按错误码。 */
function errorTextOf(control: Extract<CommandControl, { kind: "error" }>): string {
  const kindKey = control.slotFull === undefined ? undefined : KIND_KEY.get(control.slotFull.kind);
  if (control.code === ErrorCode.QUEST_SLOT_FULL && control.slotFull !== undefined && kindKey !== undefined && hasCopy(kindKey)) {
    return lookupCopy("loc.err.quest_slot_full.kind", { kind: lookupCopy(kindKey), cap: control.slotFull.cap });
  }
  return lookupCopy(errorCopyKey(control.code));
}

export function buttonStateOf(control: CommandControl): ButtonStateProps {
  switch (control.kind) {
    case "querying":
      return { state: "disabled", disabledReason: disabledText("querying") };
    case "disabled":
      return { state: "disabled", disabledReason: disabledText(control.reason) };
    case "error":
      return { state: "error", errorText: errorTextOf(control) };
    default:
      return { state: control.kind };
  }
}

export function dialogStateOf(control: CommandControl): DialogStateProps {
  return control.kind === "querying" ? { state: "querying" } : buttonStateOf(control);
}
