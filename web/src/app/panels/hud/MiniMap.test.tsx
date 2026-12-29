// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import hudConfig from "./hud-config.json";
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

  it("地点标记：营地、界碑、区域出口、任务目标形状各不相同（P2-C10）", () => {
    render(
      <MiniMap
        shape={SHAPE}
        self={{ x: 30, y: 30 }}
        facingMdeg={0}
        dots={[]}
        marks={[
          { x: 28, y: 28, kind: "camp" },
          { x: 32, y: 24, kind: "waystone" },
          { x: 98, y: 40, kind: "exit" },
          { x: 78, y: 60, kind: "quest" },
        ]}
      />,
    );
    const kinds = ["camp", "waystone", "exit", "quest"] as const;
    const els = kinds.map((k) => map().querySelector(`[data-mark='${k}']`));
    els.forEach((el, i) => expect(el, kinds[i]).not.toBeNull());
    expect(new Set(els.map((el) => el?.getAttribute("class"))).size).toBe(kinds.length);
    // y 轴翻转：任务目标 (78,60) 画在 (78,20)。
    expect(map().querySelector("[data-mark='quest']")?.getAttribute("transform")).toBe("translate(78 20)");
  });

  it("图例同步：地图上有界碑、出口、任务目标时，图例多一行列出它们", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} marks={[{ x: 32, y: 24, kind: "waystone" }, { x: 98, y: 40, kind: "exit" }, { x: 78, y: 60, kind: "quest" }]} />);
    const legend = screen.getByTestId("hud-minimap-legend");
    for (const key of ["waystone", "exit", "quest"] as const) {
      expect(legend.querySelector(`[data-legend='${key}']`)?.textContent, key).toBe(th(`loc.ui.hud.minimap.legend.${key}`));
    }
  });

  it("HUD 小地图：图例不常显，悬停小地图时浮出（不占小地图的高度）", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    expect(screen.getByTestId("hud-minimap-legend").dataset["mode"]).toBe("hover");
  });

  it("区域地图：图例常显，且没有“怪物、玩家”两项（区域地图不画实时实体点）", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} variant="region" />);
    const legend = screen.getByTestId("hud-minimap-legend");
    expect(legend.dataset["mode"]).toBe("always");
    expect(legend.querySelector("[data-legend='monster']")).toBeNull();
    expect(legend.querySelector("[data-legend='player']")).toBeNull();
    expect(legend.querySelector("[data-legend='self']")).not.toBeNull();
  });

  it("没有地点标记时图例不多出空行", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    expect(screen.getByTestId("hud-minimap-legend").querySelector("[data-legend='waystone']")).toBeNull();
    expect(screen.getByTestId("hud-minimap-legend").querySelectorAll(".hud-map__legend-row").length).toBe(2);
  });
});

describe("取景：HUD 小地图始终以自己为中心（站在地图角上也看得见自己和脚下的营地）", () => {
  const corner = { x: 5, y: 5 };
  it("HUD 小地图在地图角上也不贴边，自己在取景框正中（整图档同样居中）", () => {
    render(<MiniMap shape={SHAPE} self={corner} facingMdeg={0} dots={[]} zoom={2} />);
    expect(map().getAttribute("viewBox")).toBe("-20 55 50 40");
    cleanup();
    render(<MiniMap shape={SHAPE} self={corner} facingMdeg={0} dots={[]} zoom={1} />);
    expect(map().getAttribute("viewBox")).toBe("-45 35 100 80");
  });

  // P2-C10（总指挥 2026-12-02 待办）：区域边长超过 minimapLocalFromM 时 HUD 小地图改为以自己为中心的局部视图，
  // 底档取景是边长 2 × minimapLocalRadiusM 的正方形（再按档位缩放）；整张图只在区域地图里看。
  it("大区域：HUD 小地图只取自己周围的局部，区域地图仍看整张", () => {
    const big: HudMapShape = { ...SHAPE, widthM: 600, heightM: 400 };
    const me = { x: 300, y: 200 };
    const r = hudConfig.minimapLocalRadiusM;
    expect(big.widthM).toBeGreaterThan(hudConfig.minimapLocalFromM);
    render(<MiniMap shape={big} self={me} facingMdeg={0} dots={[]} zoom={1} />);
    expect(map().getAttribute("viewBox")).toBe(`${300 - r} ${200 - r} ${2 * r} ${2 * r}`);
    cleanup();
    render(<MiniMap shape={big} self={me} facingMdeg={0} dots={[]} zoom={2} />);
    expect(map().getAttribute("viewBox")).toBe(`${300 - r / 2} ${200 - r / 2} ${r} ${r}`);
    cleanup();
    render(<MiniMap shape={big} self={me} facingMdeg={0} dots={[]} zoom={1} variant="region" />);
    expect(map().getAttribute("viewBox")).toBe("0 0 600 400");
  });

  it("区域地图仍不出地图边界", () => {
    render(<MiniMap shape={SHAPE} self={corner} facingMdeg={0} dots={[]} zoom={2} variant="region" />);
    expect(map().getAttribute("viewBox")).toBe("0 40 50 40");
  });
});

describe("区域地图上的地点名（界面改造第五步）", () => {
  const marks = [
    { x: 2, y: 30, kind: "exit" as const, label: "通往 山海城" },
    { x: 58, y: 30, kind: "exit" as const, label: "通往 青丘外围" },
  ];
  it("区域地图在标记旁写名字；靠左的向右写、靠右的向左写，不出图边", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} marks={marks} variant="region" />);
    const labels = [...document.querySelectorAll(".hud-map__label")];
    expect(labels.map((l) => [l.textContent, l.getAttribute("text-anchor")])).toEqual([
      ["通往 山海城", "start"],
      ["通往 青丘外围", "end"],
    ]);
  });
  it("HUD 小地图不写名字", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} marks={marks} />);
    expect(document.querySelectorAll(".hud-map__label")).toHaveLength(0);
  });
});

describe("小地图任务点（总指挥 2026-12-26）", () => {
  it("每个交互点画一个任务点；没有时不画", () => {
    const { container, rerender } = render(<MiniMap shape={SHAPE} self={{ x: 10, y: 10 }} facingMdeg={0} dots={[]} questPoints={[{ x: 20, y: 30 }, { x: 40, y: 5 }]} />);
    expect(container.querySelectorAll('[data-mark="quest-point"]')).toHaveLength(2);
    rerender(<MiniMap shape={SHAPE} self={{ x: 10, y: 10 }} facingMdeg={0} dots={[]} />);
    expect(container.querySelectorAll('[data-mark="quest-point"]')).toHaveLength(0);
  });
});

// 巡检 2026-12-29（总指挥裁定 4）：区域地图上自己的标记、营地、出口挤在一处时分层：营地在最下，传送石、任务、出口、复活点依次往上，自己的箭头最上并垫一圈深色光晕。
describe("区域地图标记分层", () => {
  it("标记按种类分层画（营地最下），与传入顺序无关；自己的箭头画在所有标记之后", () => {
    render(
      <MiniMap
        shape={SHAPE}
        self={{ x: 30, y: 30 }}
        facingMdeg={0}
        dots={[]}
        variant="region"
        marks={[
          { x: 31, y: 30, kind: "respawn" },
          { x: 30, y: 31, kind: "exit" },
          { x: 30, y: 30, kind: "camp" },
        ]}
      />,
    );
    const svg = screen.getByTestId("hud-minimap");
    const order = [...svg.querySelectorAll("[data-mark]")].map((e) => e.getAttribute("data-mark"));
    expect(order.filter((k) => k === "camp" || k === "exit" || k === "respawn")).toEqual(["camp", "exit", "respawn"]);
    expect(order.indexOf("self")).toBeGreaterThan(order.lastIndexOf("respawn"));
  });

  it("区域地图给自己的箭头垫一圈光晕；HUD 小地图不垫", () => {
    const { unmount } = render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} variant="region" />);
    expect(screen.getByTestId("hud-minimap").querySelector("[data-mark='self'] .hud-map__self-halo")).not.toBeNull();
    unmount();
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} />);
    expect(screen.getByTestId("hud-minimap").querySelector(".hud-map__self-halo")).toBeNull();
  });

  // 手绘区域底图（总指挥 2026-12-29）：垫在标记下面，裁在地图范围里；有底图时不画地表色块，阻挡、营地、刷怪带退成淡描边。
  it("给了底图：画在最底下并裁到地图范围，地表色块不画，svg 标 data-art=ready", () => {
    const art = { id: "ENV_TEST_REGIONMAP_ART_V001", src: "blob:art", rect: { x: -6, y: -6, width: 112, height: 92 } };
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} variant="region" art={art} />);
    expect(map().getAttribute("data-art")).toBe("ready");
    const img = map().querySelector("image[data-asset-id='ENV_TEST_REGIONMAP_ART_V001']");
    expect(img?.getAttribute("href")).toBe("blob:art");
    expect([img?.getAttribute("x"), img?.getAttribute("y"), img?.getAttribute("width"), img?.getAttribute("height")]).toEqual(["-6", "-6", "112", "92"]);
    expect(img?.getAttribute("clip-path")).toMatch(/^url\(#/);
    expect(map().firstElementChild?.tagName.toLowerCase()).toBe("defs");
    expect(map().querySelector("[data-ground]")).toBeNull();
    expect(map().querySelector("polygon[data-zone='blocker']")).not.toBeNull();
  });

  it("没有底图：照旧画地表色块，data-art=none", () => {
    render(<MiniMap shape={SHAPE} self={{ x: 30, y: 30 }} facingMdeg={0} dots={[]} variant="region" />);
    expect(map().getAttribute("data-art")).toBe("none");
    expect(map().querySelector("image")).toBeNull();
    expect(map().querySelector("[data-ground='default']")).not.toBeNull();
  });
});
