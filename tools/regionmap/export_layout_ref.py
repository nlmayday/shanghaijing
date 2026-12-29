"""区域地图手绘底图的俯视布局参考图（总指挥 2026-12-29）。

美术给每张野外与主城画一张手绘区域底图（ENV_<MAP>_REGIONMAP_ART_V001），画前要一张按真实比例的俯视布局：
阻挡、道路、水域与其他地表、营地（安全区）、出口、复活点、刷怪带的位置。本脚本读 data/maps/<map>/map.yaml，
每张图导出一张 PNG 到 art/_src/ENV_<MAP>_REGIONMAP_ART_V001/ref/。只是美术参考，不进 web 包、不进 git（art/ 不进 git）。

    python3 tools/regionmap/export_layout_ref.py                # 四张图都导出
    python3 tools/regionmap/export_layout_ref.py w02 town01     # 只导出指定地图
    python3 tools/regionmap/export_layout_ref.py --out /tmp/x   # 换输出根目录（测试用）

画法：x 向东、y 向北，原点西南角，与 data/maps/README.md §2.1 一致（图上北在上）。
比例 PX_PER_M 像素每米，地图区域严格按 size_m 等比例；每 GRID_M 米一条网格线并标米数，图下方另起一条图例，不占地图区域。
"""
import argparse
import os
import sys

import yaml
from PIL import Image, ImageDraw, ImageFont

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
MAPS = ("w01", "w02", "town01", "w03")
PX_PER_M = 8
GRID_M = 20
MARGIN_PX = 48
LEGEND_PX = 120

# 地表材质的参考色（只为区分，不是成品配色）。水域一类用蓝，岩浆用红，其余按明暗区分。
MATERIAL_RGB = {
    "grass": (150, 170, 110), "dirt": (165, 130, 90), "stone": (150, 150, 140),
    "mud": (120, 100, 75), "bank": (150, 135, 100), "dry": (185, 165, 120),
    "shallow_water": (110, 160, 200), "deep": (40, 80, 140), "bog": (70, 110, 100),
    "verge": (160, 165, 120), "courtyard": (190, 180, 160), "plaza": (205, 195, 170), "street": (175, 160, 135),
    "ash": (110, 100, 95), "crust": (90, 75, 70), "cinder": (130, 95, 80), "basalt": (60, 60, 65),
    "magma": (210, 80, 40), "slab": (160, 150, 140),
}
UNKNOWN_RGB = (200, 200, 200)
WATER = {"shallow_water", "deep", "bog", "magma"}

BLOCKER_RGB = (45, 45, 50)
SAFE_RGB = (40, 170, 90)
SPAWN_RGB = (230, 150, 40)
SLOW_RGB = (20, 120, 120)
GATE_RGB = (255, 255, 255)
RESPAWN_RGB = (80, 220, 120)
LANDMARK_RGB = (120, 40, 140)
GRID_RGB = (0, 0, 0, 40)
INK = (20, 20, 20)

FONT_PATHS = ("/System/Library/Fonts/Hiragino Sans GB.ttc", "/System/Library/Fonts/STHeiti Medium.ttc")


def font(size: int) -> ImageFont.ImageFont:
    for path in FONT_PATHS:
        if os.path.exists(path):
            return ImageFont.truetype(path, size)
    return ImageFont.load_default()


class Canvas:
    """地图坐标（米，y 向北）到图片像素（y 向下）的换算。"""

    def __init__(self, w_m: float, h_m: float) -> None:
        self.w_m, self.h_m = w_m, h_m
        self.size = (int(w_m * PX_PER_M) + 2 * MARGIN_PX, int(h_m * PX_PER_M) + 2 * MARGIN_PX + LEGEND_PX)

    def px(self, x: float, y: float) -> tuple[float, float]:
        return (MARGIN_PX + x * PX_PER_M, MARGIN_PX + (self.h_m - y) * PX_PER_M)

    def poly(self, pts: list) -> list[tuple[float, float]]:
        return [self.px(p[0], p[1]) for p in pts]

    def circle_box(self, x: float, y: float, r: float) -> tuple[float, float, float, float]:
        cx, cy = self.px(x, y)
        return (cx - r * PX_PER_M, cy - r * PX_PER_M, cx + r * PX_PER_M, cy + r * PX_PER_M)


def draw_ground(d: ImageDraw.ImageDraw, c: Canvas, ground: dict) -> set[str]:
    used = {ground.get("default", "")}
    d.rectangle([c.px(0, c.h_m), c.px(c.w_m, 0)], fill=MATERIAL_RGB.get(ground.get("default", ""), UNKNOWN_RGB))
    for area in ground.get("areas", []):
        used.add(area["material"])
        d.polygon(c.poly(area["polygon"]), fill=MATERIAL_RGB.get(area["material"], UNKNOWN_RGB))
    for path in ground.get("paths", []):
        used.add(path["material"])
        width = max(2, int(path.get("width_m", 2) * PX_PER_M))
        d.line(c.poly(path["points"]), fill=MATERIAL_RGB.get(path["material"], UNKNOWN_RGB), width=width, joint="curve")
    return used


def draw_grid(d: ImageDraw.ImageDraw, c: Canvas) -> None:
    f = font(14)
    for x in range(0, int(c.w_m) + 1, GRID_M):
        d.line([c.px(x, 0), c.px(x, c.h_m)], fill=GRID_RGB, width=1)
        d.text((c.px(x, 0)[0], c.px(x, 0)[1] + 6), str(x), fill=INK, font=f, anchor="mt")
    for y in range(0, int(c.h_m) + 1, GRID_M):
        d.line([c.px(0, y), c.px(c.w_m, y)], fill=GRID_RGB, width=1)
        d.text((c.px(0, y)[0] - 6, c.px(0, y)[1]), str(y), fill=INK, font=f, anchor="rm")
    d.rectangle([c.px(0, c.h_m), c.px(c.w_m, 0)], outline=INK, width=2)


def draw_zones(d: ImageDraw.ImageDraw, c: Canvas, m: dict) -> None:
    for z in m.get("slow_zones", []):
        d.polygon(c.poly(z["polygon"]), outline=SLOW_RGB, width=3)
    for s in m.get("spawn_circles", []):
        if s.get("dev_only") or s.get("enabled", True) is False:
            continue
        d.ellipse(c.circle_box(s["x_m"], s["y_m"], s["radius_m"]), outline=SPAWN_RGB, width=2)
    for b in m.get("blockers", []):
        d.polygon(c.poly(b["polygon"]), fill=BLOCKER_RGB, outline=INK)
    for z in m.get("safe_zones", []):
        if "circle" in z:
            k = z["circle"]
            d.ellipse(c.circle_box(k["x_m"], k["y_m"], k["radius_m"]), outline=SAFE_RGB, width=4)
        else:
            d.polygon(c.poly(z["polygon"]), outline=SAFE_RGB, width=4)


def triangle(cx: float, cy: float, r: float) -> list[tuple[float, float]]:
    return [(cx, cy - r), (cx + r, cy + r * 0.8), (cx - r, cy + r * 0.8)]


def draw_points(d: ImageDraw.ImageDraw, c: Canvas, m: dict) -> None:
    f = font(16)
    for mk in m.get("markers", []):
        if mk.get("enabled", True) is False:
            continue
        cx, cy = c.px(mk["x_m"], mk["y_m"])
        if mk["marker_type"] == "GATE":
            d.polygon(triangle(cx, cy, 14), fill=GATE_RGB, outline=INK, width=2)
            d.text((cx, cy + 18), mk["id"], fill=INK, font=f, anchor="mt", stroke_width=2, stroke_fill=(255, 255, 255))
        elif mk["marker_type"] == "LANDMARK":
            d.rectangle([cx - 5, cy - 5, cx + 5, cy + 5], fill=LANDMARK_RGB)
            d.text((cx + 8, cy), mk["id"], fill=LANDMARK_RGB, font=font(12), anchor="lm")
    for r in m.get("respawn_points", []):
        cx, cy = c.px(r["x_m"], r["y_m"])
        d.ellipse([cx - 9, cy - 9, cx + 9, cy + 9], fill=RESPAWN_RGB, outline=INK, width=2)


def draw_legend(d: ImageDraw.ImageDraw, c: Canvas, map_id: str, materials: set[str]) -> None:
    top = c.size[1] - LEGEND_PX + 8
    f = font(16)
    d.text((MARGIN_PX, top), f"{map_id}  {c.w_m:g}×{c.h_m:g} 米  {PX_PER_M} 像素/米  网格 {GRID_M} 米  北在上", fill=INK, font=f)
    items = [("阻挡", BLOCKER_RGB, "fill"), ("营地安全区", SAFE_RGB, "line"), ("刷怪带", SPAWN_RGB, "line"),
             ("减速区", SLOW_RGB, "line"), ("出口", GATE_RGB, "tri"), ("复活点", RESPAWN_RGB, "dot"), ("地标", LANDMARK_RGB, "fill")]
    x, y = MARGIN_PX, top + 30
    for label, rgb, kind in items:
        if kind == "tri":
            d.polygon(triangle(x + 9, y + 9, 9), fill=rgb, outline=INK)
        elif kind == "dot":
            d.ellipse([x, y, x + 18, y + 18], fill=rgb, outline=INK)
        elif kind == "line":
            d.rectangle([x, y, x + 18, y + 18], outline=rgb, width=3)
        else:
            d.rectangle([x, y, x + 18, y + 18], fill=rgb)
        d.text((x + 24, y + 9), label, fill=INK, font=f, anchor="lm")
        x += 40 + int(d.textlength(label, font=f))
    x, y = MARGIN_PX, top + 62
    for mat in sorted(materials):
        tag = f"{mat}{'（水域）' if mat in WATER else ''}"
        d.rectangle([x, y, x + 18, y + 18], fill=MATERIAL_RGB.get(mat, UNKNOWN_RGB), outline=INK)
        d.text((x + 24, y + 9), tag, fill=INK, font=f, anchor="lm")
        x += 40 + int(d.textlength(tag, font=f))


def render(map_id: str) -> Image.Image:
    with open(os.path.join(REPO, "data", "maps", map_id, "map.yaml"), encoding="utf-8") as fh:
        m = yaml.safe_load(fh)
    c = Canvas(float(m["size_m"]["x_m"]), float(m["size_m"]["y_m"]))
    img = Image.new("RGBA", c.size, (245, 242, 235, 255))
    d = ImageDraw.Draw(img, "RGBA")
    materials = draw_ground(d, c, m.get("ground") or {})
    draw_zones(d, c, m)
    draw_grid(d, c)
    draw_points(d, c, m)
    draw_legend(d, c, map_id, materials)
    return img.convert("RGB")


def asset_id(map_id: str) -> str:
    return f"ENV_{map_id.upper()}_REGIONMAP_ART_V001"


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("maps", nargs="*", default=list(MAPS))
    ap.add_argument("--out", default=os.path.join(REPO, "art", "_src"))
    args = ap.parse_args(argv)
    for map_id in args.maps:
        out_dir = os.path.join(args.out, asset_id(map_id), "ref")
        os.makedirs(out_dir, exist_ok=True)
        path = os.path.join(out_dir, f"{map_id}_layout_ref.png")
        render(map_id).save(path, optimize=True)
        print(path)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
