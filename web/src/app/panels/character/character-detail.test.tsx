// @vitest-environment jsdom
// 角色窗口“装备详情”（用户试玩：只有名称、品阶、部位、绑定与卸下）：选中装备显示完整详情，卸下按钮保留；装备格悬停出同样的提示。
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Binding, ContainerKind, ItemLocation } from "../../../gen/shj/v1/asset_types_pb";
import { t } from "../../../i18n";
import { ti } from "../../../i18n/item-tip";
import { container, instance, sync } from "../../../state/asset/testing/fixtures";
import { applyAssetViewSync, EMPTY_ASSETS } from "../../../state/asset/view";
import { characterViewFromAssets } from "./character-assets";
import { CharacterWindow } from "./CharacterWindow";

afterEach(cleanup);

const IDENTITY = { name: "云游子", classId: "qmj", realmNode: 3, attrs: [] };

function character() {
  const assets = applyAssetViewSync(
    EMPTY_ASSETS,
    sync({
      full: true,
      containers: [container(ContainerKind.EQUIPPED, "equip", 8, ["eq-2"], 1n, ["weapon"])],
      items: [
        instance("eq-2", {
          nameKey: "loc.item.eq_lq_wpn_qm.name",
          slotId: "weapon",
          location: ItemLocation.EQUIPPED,
          qualityId: "ling",
          aptitudeBandId: "excellent",
          binding: Binding.CHARACTER,
          displayStats: [{ statId: "ATK_MIN", value: 24n }, { statId: "DEF", value: 8n }], baseStats: [{ statId: "ATK_MIN", value: 24n }, { statId: "DEF", value: 8n }],
          affixes: [{ affixId: "aff_atk", tier: 3, value: 120n }],
        }),
      ],
    }),
  );
  return characterViewFromAssets(assets, IDENTITY, { name: () => "月痕青锋" }, () => false);
}

const open = () =>
  render(<CharacterWindow phase="ready" character={character()} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} renderActions={() => <button type="button">{t("loc.ui.common.close")}</button>} />);

const weapon = (): HTMLElement => within(screen.getByTestId("char-slots")).getByRole("button", { name: /月痕青锋/u });

describe("角色窗口装备详情", () => {
  it("选中装备后右栏显示基础属性、词条与档位、资质，并保留操作按钮", () => {
    open();
    fireEvent.click(weapon());
    const detail = screen.getByTestId("char-detail");
    expect(detail.textContent).toContain(ti("loc.ui.item_tip.stat.atk_min"));
    expect(detail.textContent).toContain("24");
    expect(detail.textContent).toContain(ti("loc.ui.item_tip.stat.def"));
    expect(detail.textContent).toContain(ti("loc.ui.item_tip.affix.aff_atk"));
    expect(detail.textContent).toContain("三档");
    expect(detail.textContent).toContain(ti("loc.ui.item_tip.aptitude.excellent"));
    expect(within(detail).getByRole("button", { name: t("loc.ui.common.close") })).toBeTruthy();
  });

  it("悬停装备格出同一份提示", () => {
    open();
    fireEvent.pointerEnter(weapon(), { clientX: 5, clientY: 5 });
    expect(screen.getByRole("tooltip").textContent).toContain(ti("loc.ui.item_tip.stat.atk_min"));
  });
});
