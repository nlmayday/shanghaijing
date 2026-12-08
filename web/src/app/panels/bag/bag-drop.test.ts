import { describe, expect, it } from "vitest";
import { AssetOperation, ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { container, instance, stack, sync } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { dropSpec } from "./bag-drop";

const ctx = { requestId: "r-1", configHash: "cfg-1", clientBuild: "test" };
const assets = applyAssetViewSync(
  EMPTY_ASSETS,
  sync({
    full: true,
    containers: [container(ContainerKind.BAG, "bag", 30, ["st-1", "st-2", "st-3", "eq-1"])],
    items: [instance("eq-1")],
    stacks: [stack("st-1", 5n, { templateId: "mat_herb", version: 3n }), stack("st-2", 7n, { templateId: "mat_herb", version: 4n }), stack("st-3", 2n, { templateId: "pill_hp" })],
  }),
);

function body(spec: ReturnType<typeof dropSpec>): { operation: AssetOperation; case?: string; value?: Record<string, unknown> } {
  const p = spec?.build(ctx);
  if (p === undefined || p.case !== "assetCommand") throw new Error("no command");
  const v = p.value as { operation: AssetOperation; body: { case?: string; value?: Record<string, unknown> } };
  return { operation: v.operation, ...v.body };
}

describe("拖放落点 → 命令（P2-C03）", () => {
  it("同模板的两个堆叠：合并（来源并入目标）", () => {
    const b = body(dropSpec(assets, "st-1", { kind: "item", id: "st-2" }));
    expect(b.operation).toBe(AssetOperation.STACK_MERGE);
    expect(b.value).toMatchObject({ fromStackId: "st-1", intoStackId: "st-2" });
  });

  it("不同模板的堆叠、堆叠与装备：移动到目标所在格（服务端交换）", () => {
    const b = body(dropSpec(assets, "st-1", { kind: "item", id: "st-3" }));
    expect(b.operation).toBe(AssetOperation.ITEM_MOVE);
    expect(b.value).toMatchObject({ itemId: "st-1", toContainer: ContainerKind.BAG, toSlot: 2 });
    const c = body(dropSpec(assets, "eq-1", { kind: "item", id: "st-1" }));
    expect(c.value).toMatchObject({ itemId: "eq-1", toSlot: 0 });
  });

  it("落在空格：移动到该格位", () => {
    const b = body(dropSpec(assets, "st-3", { kind: "slot", slot: 9 }));
    expect(b.operation).toBe(AssetOperation.ITEM_MOVE);
    expect(b.value).toMatchObject({ itemId: "st-3", toSlot: 9 });
  });

  it("拖到自己身上、物品不存在：不发命令", () => {
    expect(dropSpec(assets, "st-1", { kind: "item", id: "st-1" })).toBeNull();
    expect(dropSpec(assets, "nope", { kind: "slot", slot: 1 })).toBeNull();
  });
});
