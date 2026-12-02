// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PendingClaimEntrySchema, PendingClaimViewSchema } from "../../../gen/shj/v1/asset_pb";
import { AssetOperation, ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { RewardGrantSchema } from "../../../gen/shj/v1/common_types_pb";
import { sequentialRequestIds } from "../../../net/request-id";
import { createFakeClock } from "../../../net/testing/fake-clock";
import { tb } from "../../../i18n/bag";
import { createAssetSession } from "../../../state/asset";
import { createFakeAssetNet } from "../../../state/asset/testing/fake-net";
import { container, sync, syncPayload } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import type { BagCatalog } from "./bag-assets";
import { stagingViewFromAssets } from "./bag-staging";
import { ConnectedBagWindow } from "./ConnectedBagWindow";

afterEach(cleanup);

const CATALOG: BagCatalog = { name: (k) => `名:${k}`, stackCategory: () => "material", stackQuality: () => "fan" };

const claims = () =>
  create(PendingClaimViewSchema, {
    capacity: 20,
    entries: [
      create(PendingClaimEntrySchema, {
        pendingClaimId: "pc-1",
        sourceNameKey: "cfg.quest.q1",
        itemIds: ["eq-7", "st-8"],
        grants: [create(RewardGrantSchema, { nameKey: "cfg.item.eq_sword", amount: 1n, bound: true }), create(RewardGrantSchema, { nameKey: "cfg.cur.lingshi", amount: 500n })],
      }),
    ],
  });

const snapshotWith = (bagSlots: number, withClaims = true) =>
  applyAssetViewSync(
    EMPTY_ASSETS,
    sync({
      full: true,
      containers: [container(ContainerKind.BAG, "bag", 2, Array.from({ length: bagSlots }, (_, i) => `x-${i}`))],
      ...(withClaims ? { pendingClaims: claims() } : {}),
    }),
  );

describe("奖励暂存视图", () => {
  it("没有暂存视图或没有条目时为空", () => {
    expect(stagingViewFromAssets(snapshotWith(0, false), CATALOG)).toBeNull();
    const empty = applyAssetViewSync(EMPTY_ASSETS, sync({ full: true, pendingClaims: create(PendingClaimViewSchema, { entries: [] }) }));
    expect(stagingViewFromAssets(empty, CATALOG)).toBeNull();
  });

  it("列出来源与内容（名称、数量、绑定）", () => {
    const v = stagingViewFromAssets(snapshotWith(0), CATALOG);
    expect(v?.entries).toEqual([
      { id: "pc-1", source: "名:cfg.quest.q1", grants: [{ name: "名:cfg.item.eq_sword", amount: "1", bound: true }, { name: "名:cfg.cur.lingshi", amount: "500", bound: false }] },
    ]);
  });
});

function setup(bagSlots: number) {
  const net = createFakeAssetNet();
  const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("s"), clientBuild: "test" });
  session.start();
  const v = sync({ full: true, containers: [container(ContainerKind.BAG, "bag", 2, Array.from({ length: bagSlots }, (_, i) => `x-${i}`))], pendingClaims: claims() });
  act(() => net.deliver(syncPayload(v), net.sentOf("assetViewRequest")[0]?.requestId));
  render(<ConnectedBagWindow session={session} catalog={CATALOG} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onGoWarehouse={vi.fn()} onGoSell={vi.fn()} />);
  return net;
}

const expand = (): void => {
  fireEvent.click(screen.getByRole("button", { name: tb("loc.ui.bag.staging.expand") }));
};

describe("背包窗口里的奖励暂存", () => {
  it("默认收起成一行：标题、条数、全部领取与展开，不挤占背包格子区；展开后列出条目，可再收起", () => {
    setup(0);
    const box = screen.getByTestId("bag-staging");
    expect(box.textContent).toContain(tb("loc.ui.bag.staging.count", { count: 1 }));
    expect(box.querySelector(".bag__claims")).toBeNull();
    expect(screen.getByRole("button", { name: "全部领取" })).toBeTruthy();
    const toggle = screen.getByRole("button", { name: tb("loc.ui.bag.staging.expand") });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(box.querySelector(".bag__claims")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: tb("loc.ui.bag.staging.collapse") }));
    expect(box.querySelector(".bag__claims")).toBeNull();
  });

  it("显示来源与内容；领取发 pending_claim_take 带条目 ID，连点一条", () => {
    const net = setup(0);
    expand();
    expect(screen.getByTestId("bag-staging").textContent).toContain("名:cfg.quest.q1");
    const btn = screen.getByRole("button", { name: "领取" });
    fireEvent.click(btn);
    fireEvent.click(btn);
    const sent = net.sentOf("assetCommand");
    expect(sent).toHaveLength(1);
    const cmd = sent[0]?.payload.case === "assetCommand" ? sent[0].payload.value : null;
    expect(cmd?.operation).toBe(AssetOperation.PENDING_CLAIM_TAKE);
    expect(cmd?.body).toMatchObject({ case: "pendingClaimTake", value: { pendingClaimIds: ["pc-1"] } });
  });

  it("全部领取：条目 ID 为空", () => {
    const net = setup(0);
    fireEvent.click(screen.getByRole("button", { name: "全部领取" }));
    const p = net.sentOf("assetCommand")[0]?.payload;
    expect(p?.case === "assetCommand" && p.value.body).toMatchObject({ case: "pendingClaimTake", value: { pendingClaimIds: [] } });
  });

  it("背包已满：收起时仍是一行，原因放进悬停提示；展开后写明，领取禁用不发命令", () => {
    const net = setup(2);
    const box = screen.getByTestId("bag-staging");
    expect(box.textContent).not.toContain("背包已满");
    expect(box.querySelector(".bag__staging-head")?.getAttribute("title")).toContain("背包已满");
    expand();
    fireEvent.click(screen.getByRole("button", { name: "领取" }));
    expect(net.sentOf("assetCommand")).toHaveLength(0);
    expect(screen.getByTestId("bag-staging").textContent).toContain("背包已满");
  });
});
