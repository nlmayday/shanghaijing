#!/usr/bin/env python3
"""美术资源的客观项自检：尺寸、安全边、不透明度、命名、许可登记、批次记录。

E 线每做完一批图运行一次。全部通过才可以勾任务、登记并提交；
风格、题材是否贴合设计这类主观项不在本脚本范围内。

规则出处：art/STYLE.md、docs/tasks/README.md 第 8 节、设计文档 03_content/13。
用法：python3 tools/art_check.py [art 下的子目录...]   （不带参数检查整个 art/）
需要 Pillow：python3 -m pip install pillow
"""

from __future__ import annotations

import csv
import re
import sys
from pathlib import Path

try:
    from PIL import Image
except ImportError:  # pragma: no cover
    sys.exit("需要 Pillow：python3 -m pip install pillow")

ROOT = Path(__file__).resolve().parents[1]
ART = ROOT / "art"
LICENSES = ROOT / "ASSET_LICENSES.csv"

NAME_RE = re.compile(
    r"^(?P<id>[A-Z]{2,4}_[A-Z0-9]+_[A-Z0-9]+_"
    r"(?P<type>ICON|ART|PORTRAIT|BUST|ILLUST|CONCEPT|ATLAS|EMBLEM|DECOR|GROUND|LANDMARK)_V(?P<ver>\d{3}))\.png$"
)
ICON_SIZE = 512
SAFE_MARGIN_RATIO = 0.12  # 03_content/13：12% 安全边
PORTRAIT_LONG_EDGE = 1536  # art/STYLE.md
ART_MIN_LONG_EDGE = 1536
SKIP_DIRS = {"_style_candidates"}


def licensed_ids() -> set[str]:
    if not LICENSES.exists():
        return set()
    with LICENSES.open(encoding="utf-8", newline="") as fh:
        return {row[0].strip() for row in csv.reader(fh) if row}


def check_alpha(img: Image.Image, need_margin: bool) -> list[str]:
    """透明底图片的安全边与不透明度。"""
    problems: list[str] = []
    alpha = img.getchannel("A")
    hist = alpha.histogram()
    residue = sum(hist[250:255])
    if residue:
        problems.append(f"有 {residue} 个像素的不透明度在 250–254，应设为 255")
    if need_margin:
        box = alpha.point(lambda v: 255 if v >= 128 else 0).getbbox()
        if box is None:
            problems.append("图片是空的")
        else:
            width, height = img.size
            margin = min(box[0], box[1], width - box[2], height - box[3])
            need = int(min(width, height) * SAFE_MARGIN_RATIO)
            if margin < need:
                problems.append(f"安全边只有 {margin} 像素，要求不少于 {need}")
    return problems


def check_file(path: Path, licensed: set[str]) -> list[str]:
    match = NAME_RE.match(path.name)
    if not match:
        return ["文件名不符合 {域}_{对象}_{变体}_{资产类型}_V{三位版本}.png"]
    problems: list[str] = []
    if match["id"] not in licensed:
        problems.append("ASSET_LICENSES.csv 里没有这一行")
    img = Image.open(path)
    rgba = img.convert("RGBA")
    transparent = rgba.getchannel("A").getextrema()[0] == 0
    kind = match["type"]
    long_edge = max(img.size)

    if kind == "ICON":
        if img.size != (ICON_SIZE, ICON_SIZE):
            problems.append(f"图标应为 {ICON_SIZE}×{ICON_SIZE}，实际 {img.size[0]}×{img.size[1]}")
        if transparent:
            problems += check_alpha(rgba, need_margin=True)
    elif kind == "PORTRAIT":
        # 两种规格：全身或半身立绘长边 1536；头像 512×512 并留 12% 安全边（如怪物头像）
        headshot = img.size == (ICON_SIZE, ICON_SIZE)
        if not transparent:
            problems.append("立绘与头像必须是透明底")
        else:
            problems += check_alpha(rgba, need_margin=headshot)
        if not headshot and long_edge != PORTRAIT_LONG_EDGE:
            problems.append(f"立绘长边应为 {PORTRAIT_LONG_EDGE}（头像则为 {ICON_SIZE}×{ICON_SIZE}），实际 {img.size[0]}×{img.size[1]}")
    elif kind == "BUST":
        # NPC 半身立绘（docs/tasks/P2/E.md P2-E06）：透明底，长边 1536
        if not transparent:
            problems.append("半身立绘必须是透明底")
        else:
            problems += check_alpha(rgba, need_margin=False)
        if long_edge != PORTRAIT_LONG_EDGE:
            problems.append(f"半身立绘长边应为 {PORTRAIT_LONG_EDGE}，实际 {img.size[0]}×{img.size[1]}")
    elif kind == "ILLUST":
        # 界面宽幅背景插画（docs/tasks/P6/E.md P6-E04）：可不透明，长边不少于 1600，宽高比约 16:9（1.6–1.95），
        # 以便 844×390 与 1280×720 两种裁切都保住焦点
        ratio = img.size[0] / img.size[1]
        if long_edge < 1600:
            problems.append(f"界面插画长边不少于 1600，实际 {long_edge}")
        if not 1.6 <= ratio <= 1.95:
            problems.append(f"界面插画宽高比应在 1.6–1.95，实际 {ratio:.2f}")
    elif kind == "CONCEPT":
        # 场景与玩法概念图（docs/tasks/P6/E.md P6-E05）：可不透明，长边不少于 1536
        if long_edge < ART_MIN_LONG_EDGE:
            problems.append(f"概念图长边不少于 {ART_MIN_LONG_EDGE}，实际 {long_edge}")
    elif kind == "ATLAS":
        # 地表平铺图集（docs/tasks/P1/E.md P1-E06）：可不透明，宽高都是 512 的整数倍（每格 512×512）
        if img.size[0] % ICON_SIZE or img.size[1] % ICON_SIZE:
            problems.append(f"图集宽高应为 {ICON_SIZE} 的整数倍，实际 {img.size[0]}×{img.size[1]}")
    elif kind == "ART":
        if long_edge < ART_MIN_LONG_EDGE:
            problems.append(f"原画长边不少于 {ART_MIN_LONG_EDGE}，实际 {long_edge}")
    elif kind in {"EMBLEM", "LANDMARK"}:
        if not transparent:
            problems.append("徽记与地标必须是透明底")
        else:
            problems += check_alpha(rgba, need_margin=False)
    return problems


def main() -> int:
    targets = [ART / a for a in sys.argv[1:]] or [ART]
    if not ART.exists():
        print("没有 art/ 目录（它只在开发机上，不进仓库）。")
        return 0
    licensed = licensed_ids()
    failed = checked = 0
    for target in targets:
        for path in sorted(target.rglob("*.png")):
            rel = path.relative_to(ART)
            if rel.parts[0] in SKIP_DIRS or rel.parts[0].startswith("_") or not NAME_RE.match(path.name) and re.match(r"^P\dE\d\d_", path.name):
                continue  # 候选图与验收拼图不检查
            checked += 1
            problems = check_file(path, licensed)
            if not (path.parent / "BATCH.md").exists():
                problems.append("所在目录没有 BATCH.md")
            if problems:
                failed += 1
                print(f"不通过  {rel}")
                for item in problems:
                    print(f"        - {item}")
    print(f"检查 {checked} 张，{failed} 张不通过。")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
