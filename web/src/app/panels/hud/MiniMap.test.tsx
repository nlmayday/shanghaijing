// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { MiniMap } from "./MiniMap";
import type { HudMapShape } from "./hud-types";

afterEach(cleanup);

// 小地图（P2 待办，总指挥 2026-12-02）：地形底图取烘焙产物的地表材质与阻挡；营地、刷怪带与标记共用一套图例；自己是带朝向的箭头。
const SHAPE: HudMapShape = {
  widthM: 100,
  heightM: 80,
  safeZones: [{ kind: "circle", x: 28, y: 28, r: 18 }],
  spawnAreas: [{ x: 78, y: 60, r: 16 }],
  ground: {
    defaultMaterial: "grass",
    areas: [{ material: "stone", points: [[20, 20], [36, 20], [36, 36], [20, 36]] }],
    paths: [{ material: "dirt", points: [[28, 28], [78, 60]], width: 3 }],
  },
  blockers: [[[10, 60], [20, 60], [20, 80], [10, 80]]],
};

const map = (): HTMLElement => screen.getByTestId("hud-minimap");

describe("小地图（地形底图、图例、朝向箭头）", () => {
  it("地形底图：默认材质铺满，区域与路线按材质画（路线宽度按米）", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    expect(map().querySelector("[data-ground='default'][data-material='grass']")).not.toBeNull();
    expect(map().querySelector("polygon[data-ground='area'][data-material='stone']")).not.toBeNull();
    const path = map().querySelector("polyline[data-ground='path'][data-material='dirt']");
    expect(path?.getAttribute("stroke-width")).toBe("3");
  });

  it("阻挡轮廓画成实心多边形（y 轴翻转：北在上）", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    const block = map().querySelector("polygon[data-zone='blocker']");
    expect(block?.getAttribute("points")).toBe("10,20 20,20 20,0 10,0");
  });

  it("自己是带朝向的箭头：朝东不转，朝北转 -90 度（屏幕 y 向下）", () => {
    const { rerender } = render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    const self = (): Element | null => map().querySelector("[data-mark='self']");
    expect(self()?.querySelector("[data-mark='arrow']")).not.toBeNull();
    expect(self()?.getAttribute("transform")).toBe("translate(30 50) rotate(0)");
    rerender(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={90000} dots={[]} />);
    expect(self()?.getAttribute("transform")).toBe("translate(30 50) rotate(-90)");
  });

  it("怪物与其他玩家颜色、形状都不同", () => {
    render(
      <MiniMap
        shape={SHAPE}
        self={{ x: 30, y: 30 }}
        facingMdeg={0}
        dots={[
          { x: 70, y: 60, kind: "monster" },
          { x: 40, y: 40, kind: "player" },
        ]}
      />,
    );
    const monster = map().querySelector("[data-mark='monster']");
    const player = map().querySelector("[data-mark='player']");
    expect(monster?.tagName).not.toBe(player?.tagName);
    expect(monster?.getAttribute("class")).not.toBe(player?.getAttribute("class"));
  });

  it("图例：营地、刷怪带、怪物、其他玩家、自己，与地图上的标记同一套样式", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    const legend = screen.getByTestId("hud-minimap-legend");
    for (const key of ["camp", "spawn", "monster", "player", "self"] as const) {
      const item = legend.querySelector(`[data-legend='${key}']`);
      expect(item, key).not.toBeNull();
      expect(item?.textContent).toBe(th(`loc.ui.hud.minimap.legend.${key}`));
    }
  });
});
