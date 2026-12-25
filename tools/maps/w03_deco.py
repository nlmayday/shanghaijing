"""W03 赤炎山野外装饰撒点（总指挥 2026-12-25 审过 W03 摆位 v1）。

由 w02_deco.py 复制，只换常量：读 data/maps/w03/map.yaml，用固定种子在营地外的灰烬土、熔壳、
玄武岩面上撒不挡路的装饰件，写回 map.yaml 末尾 props 里 BEGIN/END 两行注释之间（没有就追加），并打印密度统计。

    python3 tools/maps/w03_deco.py            # 生成并写回
    python3 tools/maps/w03_deco.py --dry-run  # 只打印统计，不写文件

白盒期间 W03 野外件（ENV_W03SET_*，E 线）还没画，只撒借用件：湿岩（W02SET_MUDROCK）、青丘岩 B（W01SET_ROCKB）、
青丘岩 A（W01SET_ROCKA；2026-12-25 起不再借绿色灌丛 W01SET_SCRUB，焦枯灌木等 E 线正式件），都不在 prop_footprints.yaml（不挡路）。赤渣路、关前石板、熔隙、活熔岩上不撒；
熔隙伤害区（地图里只有注释占位）圈边 2 米内不撒。正式件到了换 ART 表重跑。同一份 map.yaml 与同一个种子得到同一结果。
"""
import argparse
import math
import os
import random
import statistics
import sys

import yaml

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
MAP = os.path.join(REPO, "data", "maps", "w03", "map.yaml")
FOOTPRINTS = os.path.join(REPO, "data", "maps", "prop_footprints.yaml")

SEED = 20261225
BEGIN = "  # BEGIN tools/maps/w03_deco.py（脚本生成，勿手改；改了重跑脚本）\n"
END = "  # END tools/maps/w03_deco.py\n"
ID_PREFIX = "cy_deco_"

ART = {
    "rocka": "ENV_W02SET_MUDROCK_LANDMARK_V001",
    "rockb": "ENV_W01SET_ROCKB_LANDMARK_V001",
    "rockc": "ENV_W01SET_ROCKA_LANDMARK_V001",
}
# 地表材质 → 各件权重。灰烬土放三种岩（不再用绿色灌丛）；玄武岩面只放岩；熔壳稀疏放湿岩。
PICK = {
    "ash": [("rocka", 3), ("rockb", 3), ("rockc", 3)],
    "basalt": [("rocka", 2), ("rockb", 3), ("rockc", 1)],
    "crust": [("rocka", 1)],
}
COMPANION = {}
COMPANION_P = 0.0
COMPANION_DIST_M = (2.6, 3.4)

BASE_SPACING_M = 11.0          # 基点最小间距
MIN_GAP_M = {}                # 与其他件（含旧件）的最小间距，未列的取 DEFAULT_GAP_M
DEFAULT_GAP_M = 3.5
CLUSTER_GAP_M = 2.4           # 伴生件与其母件的最小间距

EDGE_M = 2.0                  # 离地图边
BLOCKER_GAP_M = 1.0           # 离阻挡多边形（外侧）
BAND_CENTRE_M = 6.0           # 半径 > 2 米的刷怪圆：离圆心
FIXED_SPAWN_M = 2.0           # 固定刷怪点（半径 ≤ 2）：离圆边
ROUTE_M = 2.0                 # 离 routes 中线
PATH_EDGE_M = 1.0             # 离地表路带边缘
POINT_GAP_M = 3.0             # 离出生、复活、落点圆边
NPC_M = 3.0                   # 离 NPC 站位圆边
GATE_M = 2.0                  # 离出口圈边
MARKER_M = 1.0                # 离其他标记圈边（地标、精英、撤离、洞口、事件……）
CAMP_CORE_M = 18.0            # 营地安全区：圈内不撒（营地件已摆满）
SKIP_MARKERS = {"VIEWPOINT"}  # 观景点只是看风景的位置，不占地
SKIP_MATERIALS = {"cinder", "slab", "rift", "magma"}
# 熔隙伤害区（白盒 HZ-CY-1/2，w03 map.yaml 注释占位，ISS-320）：圈边 FISSURE_M 内不撒。
FISSURES = [(124.0, 112.0, 10.0), (158.0, 96.0, 8.0)]
FISSURE_M = 2.0

WINDOW_M = 30.0
WINDOW_STRIDE_M = 5.0
MIN_PER_WINDOW = 3            # 补稀目标：保留圈外每个窗口至少这么多件
FILL_TRIES = 300


# ---------------- 几何 ----------------
def seg_dist(p, a, b):
    ax, ay = a
    bx, by = b
    dx, dy = bx - ax, by - ay
    l2 = dx * dx + dy * dy
    t = 0.0 if l2 == 0 else max(0.0, min(1.0, ((p[0] - ax) * dx + (p[1] - ay) * dy) / l2))
    return math.hypot(p[0] - ax - t * dx, p[1] - ay - t * dy)


def poly_dist(p, poly):
    return min(seg_dist(p, poly[i], poly[(i + 1) % len(poly)]) for i in range(len(poly)))


def line_dist(p, pts):
    return min(seg_dist(p, pts[i], pts[i + 1]) for i in range(len(pts) - 1))


def inside(p, poly):
    x, y = p
    res = False
    j = len(poly) - 1
    for i in range(len(poly)):
        xi, yi = poly[i]
        xj, yj = poly[j]
        if (yi > y) != (yj > y) and x < (xj - xi) * (y - yi) / (yj - yi) + xi:
            res = not res
        j = i
    return res


def expand_run(pts, spacing):
    """成排展开（data/maps/README.md §2.6 第 1 条）：第 k 件在弧长 (k+½)·spacing。"""
    segs = [(pts[i], pts[i + 1], math.dist(pts[i], pts[i + 1])) for i in range(len(pts) - 1)]
    total = sum(s[2] for s in segs)
    out = []
    for k in range(int(total // spacing)):
        d = (k + 0.5) * spacing
        for a, b, length in segs:
            if d <= length:
                t = d / length
                out.append((a[0] + t * (b[0] - a[0]), a[1] + t * (b[1] - a[1])))
                break
            d -= length
    return out


# ---------------- 地图 ----------------
class Marsh:
    def __init__(self, doc, solid_art):
        self.size = (doc["size_m"]["x_m"], doc["size_m"]["y_m"])
        g = doc["ground"]
        self.ground_default = g["default"]
        self.areas = [(a["material"], a["polygon"]) for a in g.get("areas", [])]
        self.paths = [(p["material"], p["width_m"], p["points"]) for p in g.get("paths", [])]
        self.blockers = [b["polygon"] for b in doc.get("blockers", [])]
        self.routes = [r["points"] for r in doc.get("routes", [])]
        self.circles = []  # (x, y, 不可撒半径)
        for c in doc.get("spawn_circles", []):
            r = c["radius_m"]
            keep = BAND_CENTRE_M if r > 2 else r + FIXED_SPAWN_M
            self.circles.append((c["x_m"], c["y_m"], keep))
        for s in doc.get("spawn_points", []) + doc.get("respawn_points", []):
            self.circles.append((s["x_m"], s["y_m"], s["radius_m"] + POINT_GAP_M))
        for m in doc.get("markers", []):
            t = m["marker_type"]
            if t in SKIP_MARKERS:
                continue
            gap = {"NPC": NPC_M, "GATE": GATE_M}.get(t, MARKER_M)
            self.circles.append((m["x_m"], m["y_m"], m["radius_m"] + gap))
        self.camp = [(z["circle"]["x_m"], z["circle"]["y_m"]) for z in doc.get("safe_zones", []) if "circle" in z]
        self.old_props = []
        self.solid_old = []
        for p in doc.get("props", []):
            if p["id"].startswith(ID_PREFIX):
                continue
            pts = expand_run(p["along"], p["spacing_m"]) if "along" in p else [(p["x_m"], p["y_m"])]
            self.old_props.extend(pts)
            if p["art_id"] in solid_art:
                self.solid_old.extend(pts)

    def material(self, p):
        mat = self.ground_default
        for m, poly in self.areas:
            if inside(p, poly):
                mat = m
        for m, w, pts in self.paths:
            if line_dist(p, pts) <= w / 2:
                mat = m
        return mat

    def reason_blocked(self, p):
        x, y = p
        if x < EDGE_M or y < EDGE_M or x > self.size[0] - EDGE_M or y > self.size[1] - EDGE_M:
            return "edge"
        for poly in self.blockers:
            if inside(p, poly) or poly_dist(p, poly) < BLOCKER_GAP_M:
                return "blocker"
        for cx, cy in self.camp:
            if math.hypot(x - cx, y - cy) < CAMP_CORE_M:
                return "camp"
        for cx, cy, r in self.circles:
            if math.hypot(x - cx, y - cy) < r:
                return "circle"
        for cx, cy, r in FISSURES:
            if math.hypot(x - cx, y - cy) < r + FISSURE_M:
                return "fissure"
        for pts in self.routes:
            if line_dist(p, pts) < ROUTE_M:
                return "route"
        for _, w, pts in self.paths:
            if line_dist(p, pts) < w / 2 + PATH_EDGE_M:
                return "path"
        if self.material(p) in SKIP_MATERIALS:
            return "material"
        return None

    def walkable(self, p):
        return not any(inside(p, poly) for poly in self.blockers)


# ---------------- 撒点 ----------------
def poisson(rng, w, h, r, ok, k=30):
    """Bridson 泊松圆盘；ok(p) 为假的点不收。种子点按固定顺序从格点里取，保证可复现。"""
    cell = r / math.sqrt(2)
    grid = {}
    pts = []
    active = []

    def fits(p):
        gx, gy = int(p[0] / cell), int(p[1] / cell)
        for ix in range(gx - 2, gx + 3):
            for iy in range(gy - 2, gy + 3):
                q = grid.get((ix, iy))
                if q is not None and math.dist(p, q) < r:
                    return False
        return True

    def add(p):
        grid[(int(p[0] / cell), int(p[1] / cell))] = p
        pts.append(p)
        active.append(p)

    seeds = [(x + 0.5 * r, y + 0.5 * r) for y in range(0, int(h), int(r * 3)) for x in range(0, int(w), int(r * 3))]
    for s in seeds:
        if 0 < s[0] < w and 0 < s[1] < h and ok(s) and fits(s):
            add(s)
            while active:
                i = rng.randrange(len(active))
                base = active[i]
                for _ in range(k):
                    a = rng.uniform(0, 2 * math.pi)
                    d = rng.uniform(r, 2 * r)
                    q = (base[0] + d * math.cos(a), base[1] + d * math.sin(a))
                    if 0 < q[0] < w and 0 < q[1] < h and fits(q) and ok(q):
                        add(q)
                        break
                else:
                    active.pop(i)
    return pts


def weighted(rng, choices):
    total = sum(wt for _, wt in choices)
    x = rng.uniform(0, total)
    for name, wt in choices:
        x -= wt
        if x <= 0:
            return name
    return choices[-1][0]


def gap_of(kind):
    return MIN_GAP_M.get(kind, DEFAULT_GAP_M)


def clear_of(p, kind, placed, old):
    g = gap_of(kind)
    for q in old:
        if math.dist(p, q) < g:
            return False
    for q, k2 in placed:
        if math.dist(p, q) < max(g, gap_of(k2)):
            return False
    return True


def windows(marsh):
    """30×30 米窗口、步长 5 米，只取中心可走的窗口；reserved 表示中心落在大玩法圈（半径 > 8 米的保留圈）里。"""
    w, h = marsh.size
    y = 0.0
    while y + WINDOW_M <= h:
        x = 0.0
        while x + WINDOW_M <= w:
            c = (x + WINDOW_M / 2, y + WINDOW_M / 2)
            if marsh.walkable(c):
                reserved = any(math.hypot(c[0] - cx, c[1] - cy) < r for cx, cy, r in marsh.circles if r > 8)
                yield x, y, reserved
            x += WINDOW_STRIDE_M
        y += WINDOW_STRIDE_M


def in_window(q, x, y):
    return x <= q[0] < x + WINDOW_M and y <= q[1] < y + WINDOW_M


def fill_sparse(rng, marsh, placed):
    """补稀：不在保留圈里的窗口不足 MIN_PER_WINDOW 件时，在窗口里随机补单件。"""
    for x, y, reserved in windows(marsh):
        if reserved:
            continue
        n = sum(1 for q in marsh.old_props if in_window(q, x, y)) + sum(1 for q, _ in placed if in_window(q, x, y))
        tries = 0
        while n < MIN_PER_WINDOW and tries < FILL_TRIES:
            tries += 1
            p = (round(rng.uniform(x, x + WINDOW_M), 1), round(rng.uniform(y, y + WINDOW_M), 1))
            if not in_window(p, x, y) or marsh.reason_blocked(p) is not None:
                continue
            kind = weighted(rng, PICK[marsh.material(p)])
            if clear_of(p, kind, placed, marsh.old_props):
                placed.append((p, kind))
                n += 1


def generate(marsh, seed):
    rng = random.Random(seed)
    w, h = marsh.size
    base = poisson(rng, w, h, BASE_SPACING_M, lambda p: marsh.reason_blocked(p) is None)
    placed = []  # [(pt, kind)]
    for raw in base:
        p = (round(raw[0], 1), round(raw[1], 1))
        if marsh.reason_blocked(p) is not None:
            continue
        kind = weighted(rng, PICK[marsh.material(p)])
        if not clear_of(p, kind, placed, marsh.old_props):
            continue
        placed.append((p, kind))
        if kind in COMPANION and rng.random() < COMPANION_P:
            mate = COMPANION[kind]
            for _ in range(8):
                a = rng.uniform(0, 2 * math.pi)
                d = rng.uniform(*COMPANION_DIST_M)
                q = (round(p[0] + d * math.cos(a), 1), round(p[1] + d * math.sin(a), 1))
                if marsh.reason_blocked(q) is not None or marsh.material(q) != marsh.material(p):
                    continue
                if any(math.dist(q, o) < DEFAULT_GAP_M for o in marsh.old_props):
                    continue
                if any(math.dist(q, o) < CLUSTER_GAP_M for o, _ in placed):
                    continue
                placed.append((q, mate))
                break
    fill_sparse(rng, marsh, placed)
    out = []
    for p, kind in placed:
        x, y = p
        out.append({"kind": kind, "x": x, "y": y, "mirror": rng.random() < 0.5})
    # 编号按 (y, x) 排，与撒点顺序无关
    out.sort(key=lambda d: (d["kind"], d["y"], d["x"]))
    counts = {}
    for d in out:
        counts[d["kind"]] = counts.get(d["kind"], 0) + 1
        d["id"] = f"{ID_PREFIX}{d['kind']}_{counts[d['kind']]:03d}"
    out.sort(key=lambda d: d["id"])
    return out


# ---------------- 校验与统计 ----------------
def verify(marsh, props, solid_art):
    errs = []
    for d in props:
        p = (d["x"], d["y"])
        why = marsh.reason_blocked(p)
        if why:
            errs.append(f"{d['id']} at {p}: {why}")
        if ART[d["kind"]] in solid_art:
            errs.append(f"{d['id']}: art {ART[d['kind']]} is solid")
    pts = [(d["x"], d["y"]) for d in props]
    for i in range(len(pts)):
        for o in marsh.old_props:
            if math.dist(pts[i], o) < DEFAULT_GAP_M - 0.1:
                errs.append(f"{props[i]['id']} within {DEFAULT_GAP_M} m of an old prop")
        for j in range(i + 1, len(pts)):
            if math.dist(pts[i], pts[j]) < CLUSTER_GAP_M - 0.1:
                errs.append(f"{props[i]['id']} and {props[j]['id']} closer than {CLUSTER_GAP_M} m")
    return errs


def density(marsh, props):
    """每个窗口里的件数（新旧件合计）：全部窗口，以及去掉保留圈窗口后的。"""
    allpts = marsh.old_props + [(d["x"], d["y"]) for d in props]
    counts, counts_open = [], []
    for x, y, reserved in windows(marsh):
        n = sum(1 for q in allpts if in_window(q, x, y))
        counts.append(n)
        if not reserved:
            counts_open.append(n)
    return counts, counts_open


def render_block(props):
    lines = [BEGIN,
             f"  # 种子 {SEED}，{len(props)} 件；白盒借用岩件，均不在 prop_footprints.yaml，不挡路。\n"]
    for d in props:
        mirror = ", mirror: true" if d["mirror"] else ""
        lines.append(f"  - {{id: {d['id']}, art_id: {ART[d['kind']]}, x_m: {d['x']:g}, y_m: {d['y']:g}{mirror}}}\n")
    lines.append(END)
    return "".join(lines)


def write_back(text, block):
    if BEGIN in text:
        head, rest = text.split(BEGIN, 1)
        _, tail = rest.split(END, 1)
        return head + block + tail
    if not text.endswith("\n"):
        text += "\n"
    return text + block


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--seed", type=int, default=SEED)
    args = ap.parse_args()
    with open(FOOTPRINTS, encoding="utf-8") as f:
        solid_art = {fp["art_id"] for fp in yaml.safe_load(f)["footprints"]}
    with open(MAP, encoding="utf-8") as f:
        text = f.read()
    marsh = Marsh(yaml.safe_load(text), solid_art)
    props = generate(marsh, args.seed)
    errs = verify(marsh, props, solid_art)
    if errs:
        print("\n".join(errs), file=sys.stderr)
        return 1
    kinds = {}
    for d in props:
        kinds[d["kind"]] = kinds.get(d["kind"], 0) + 1
    print(f"seed {args.seed}: {len(props)} new props " + ", ".join(f"{k} {v}" for k, v in sorted(kinds.items())))
    counts, counts_open = density(marsh, props)
    for name, cs in (("all walkable windows", counts), ("excluding reserved gameplay circles r>8", counts_open)):
        print(f"30x30 m windows ({name}): n={len(cs)} min={min(cs)} median={statistics.median(cs)} "
              f"<3: {sum(1 for c in cs if c < 3)}")
    if not args.dry_run:
        with open(MAP, "w", encoding="utf-8") as f:
            f.write(write_back(text, render_block(props)))
        print(f"wrote {os.path.relpath(MAP, REPO)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
