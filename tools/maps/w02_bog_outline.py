"""W02 黑水泽深泽 bog 岛不规则轮廓（总指挥 2026-12-18）。

把三块深泽 DZ-BS-1/2/3 从直边多边形改成自然轮廓，同一个多边形写进 data/maps/w02/map.yaml 的
地表 ground.areas（material: bog）与 slow_zones（dz_bs_1/2/3），两处在 BEGIN/END 注释之间。

    python3 tools/maps/w02_bog_outline.py            # 生成并写回
    python3 tools/maps/w02_bog_outline.py --dry-run  # 只打印面积与净空，不写文件

做法：底形是本脚本里的常量 BASE（抄自改动前的 slow_zones，不读 map.yaml 里的旧形，所以重跑逐字节相同）。
1. 细分：保留底形顶点，长于 MAX_EDGE_M 的边等分，使顶点间距不超过 MAX_EDGE_M。
2. 加噪：沿周长每 KNOT_SPACING_M 一个结点，结点取 ±[NOISE_MIN_M, NOISE_MAX_M] 的随机位移，
   周期 Catmull-Rom 插值成平滑噪声（相邻顶点相关），每个顶点沿外法线移这么多。
   外移受限：顶点不出白盒框（03_content/10§3.2 的 DZ-BS 四边形）外 FRAME_MARGIN_M。
3. 平滑：Chaikin 切角 CHAIKIN_PASSES 次，取整到 0.1 米。白盒框外扩 2 米是凸区域，切角不会把点推出去。
4. 检查（不过就报错退出）：简单多边形、绕向不变、在地图内、面积相对底形 ±AREA_TOL；
   对阻挡、路线中线、刷怪圆与点、出生复活点、安全区、全部标记圈：不重叠；新净空不足 FAR_M 的，
   不比底形少 ENCROACH_M 以上（新净空 ≥ min(底形 − ENCROACH_M, FAR_M)）。
种子 SEED + 岛序号；某岛不过检查时依次试偏移 1..MAX_RETRY（用了几就打印、写进注释）。
"""
import argparse
import math
import os
import random
import sys

import yaml

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
MAP = os.path.join(REPO, "data", "maps", "w02", "map.yaml")

SEED = 20261218
MAX_EDGE_M = 10.0
KNOT_SPACING_M = 6.0
NOISE_MIN_M = 1.0
NOISE_MAX_M = 3.0
FRAME_MARGIN_M = 1.9          # 白盒框外 2 米，留 0.1 米给取整
CHAIKIN_PASSES = 2
AREA_TOL = 0.15
ENCROACH_M = 0.5
FAR_M = 8.0                   # 新净空不小于这个就算够远，不再和底形比
MAX_RETRY = 20
SIZE_M = 220.0

# 底形：改动前（3e06fb32）的 slow_zones 多边形。
BASE = {
    "dz_bs_1": [[103.2, 142.2], [98.5, 142.7], [84.4, 146.3], [88.3, 163.6], [93.5, 163.3], [107.6, 159.7], [104.2, 142.9]],
    "dz_bs_2": [[128.1, 135.9], [126.6, 133.1], [123.2, 131.5], [121.1, 131.7], [118.9, 133], [112.5, 134.1], [111.9, 138.3],
                [113, 141.7], [111.8, 145.1], [113, 148.5], [115.2, 150.1], [117.3, 150.6], [119.4, 150.1], [121.1, 149],
                [127.5, 147.9], [128.1, 143.7], [127, 140.3], [128.1, 138]],
    "dz_bs_3": [[71.2, 38.1], [66.5, 38], [52.4, 40.3], [54.3, 57.6], [59.5, 58], [73.6, 55.7], [72.1, 39]],
}
# 白盒框（03_content/10§3.2 深泽区 DZ-BS-1/2/3）。
FRAME = {
    "dz_bs_1": [[84, 146], [104, 142], [108, 160], [88, 164]],
    "dz_bs_2": [[112, 134], [126, 132], [128, 148], [114, 150]],
    "dz_bs_3": [[52, 40], [72, 38], [74, 56], [54, 58]],
}
# 测试里取的减速区内样点（server/internal/world/w02_marsh_test.go）。
PROBES = {"dz_bs_1": [[95, 152]]}

TAG = "tools/maps/w02_bog_outline.py"


def begin(indent, part):
    return f"{indent}# BEGIN {TAG} {part}（脚本生成，勿手改；改了重跑脚本）\n"


def end(indent, part):
    return f"{indent}# END {TAG} {part}\n"


# ---------------- 几何 ----------------
def signed_area(poly):
    return sum(poly[i][0] * poly[(i + 1) % len(poly)][1] - poly[(i + 1) % len(poly)][0] * poly[i][1]
               for i in range(len(poly))) / 2


def seg_dist(p, a, b):
    dx, dy = b[0] - a[0], b[1] - a[1]
    l2 = dx * dx + dy * dy
    t = 0.0 if l2 == 0 else max(0.0, min(1.0, ((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / l2))
    return math.hypot(p[0] - a[0] - t * dx, p[1] - a[1] - t * dy)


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


def edges(poly):
    return [(poly[i], poly[(i + 1) % len(poly)]) for i in range(len(poly))]


def cross(o, a, b):
    return (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0])


def segs_cross(a, b, c, d):
    d1, d2, d3, d4 = cross(c, d, a), cross(c, d, b), cross(a, b, c), cross(a, b, d)
    if ((d1 > 0) != (d2 > 0)) and ((d3 > 0) != (d4 > 0)) and 0 not in (d1, d2, d3, d4):
        return True
    return any(v == 0 and seg_dist(p, s, e) < 1e-9 for v, p, s, e in
               ((d1, a, c, d), (d2, b, c, d), (d3, c, a, b), (d4, d, a, b)))


def seg_seg_dist(a, b, c, d):
    if segs_cross(a, b, c, d):
        return 0.0
    return min(seg_dist(a, c, d), seg_dist(b, c, d), seg_dist(c, a, b), seg_dist(d, a, b))


def is_simple(poly):
    es = edges(poly)
    n = len(es)
    for i in range(n):
        for j in range(i + 1, n):
            if j == i + 1 or (i == 0 and j == n - 1):
                continue
            if segs_cross(*es[i], *es[j]):
                return False
    return all(math.dist(a, b) > 0.05 for a, b in es)


def dist_outside(p, poly):
    return 0.0 if inside(p, poly) else min(seg_dist(p, a, b) for a, b in edges(poly))


# ---------------- 轮廓 ----------------
def subdivide(poly):
    out = []
    for a, b in edges(poly):
        n = max(1, math.ceil(math.dist(a, b) / MAX_EDGE_M))
        out.extend([a[0] + (b[0] - a[0]) * k / n, a[1] + (b[1] - a[1]) * k / n] for k in range(n))
    return out


def arc_params(poly):
    s, out = 0.0, []
    for a, b in edges(poly):
        out.append(s)
        s += math.dist(a, b)
    return out, s


def catmull(p0, p1, p2, p3, t):
    return 0.5 * (2 * p1 + (-p0 + p2) * t + (2 * p0 - 5 * p1 + 4 * p2 - p3) * t * t
                  + (-p0 + 3 * p1 - 3 * p2 + p3) * t ** 3)


def smooth_noise(rng, perimeter):
    n = max(4, round(perimeter / KNOT_SPACING_M))
    knots = [rng.choice((-1, 1)) * rng.uniform(NOISE_MIN_M, NOISE_MAX_M) for _ in range(n)]

    def at(s):
        u = (s / perimeter) * n
        i = int(math.floor(u)) % n
        t = u - math.floor(u)
        v = catmull(knots[(i - 1) % n], knots[i], knots[(i + 1) % n], knots[(i + 2) % n], t)
        return max(-NOISE_MAX_M, min(NOISE_MAX_M, v))
    return at


def outward_normals(poly):
    sign = 1 if signed_area(poly) > 0 else -1   # 逆时针时外法线是边方向右转
    out = []
    for i in range(len(poly)):
        a, b, c = poly[i - 1], poly[i], poly[(i + 1) % len(poly)]
        nx = (b[1] - a[1]) / math.dist(a, b) + (c[1] - b[1]) / math.dist(b, c)
        ny = -(b[0] - a[0]) / math.dist(a, b) - (c[0] - b[0]) / math.dist(b, c)
        length = math.hypot(nx, ny) or 1.0
        out.append((sign * nx / length, sign * ny / length))
    return out


def clamp_to_frame(p, d, n, frame):
    q = [p[0] + n[0] * d, p[1] + n[1] * d]
    if d <= 0 or dist_outside(q, frame) <= FRAME_MARGIN_M:
        return q
    lo, hi = 0.0, d
    for _ in range(30):
        mid = (lo + hi) / 2
        if dist_outside([p[0] + n[0] * mid, p[1] + n[1] * mid], frame) <= FRAME_MARGIN_M:
            lo = mid
        else:
            hi = mid
    return [p[0] + n[0] * lo, p[1] + n[1] * lo]


def chaikin(poly):
    out = []
    for a, b in edges(poly):
        out.append([0.75 * a[0] + 0.25 * b[0], 0.75 * a[1] + 0.25 * b[1]])
        out.append([0.25 * a[0] + 0.75 * b[0], 0.25 * a[1] + 0.75 * b[1]])
    return out


def r1(v):
    v = round(v, 1) + 0.0
    return int(v) if v == int(v) else v


def outline(zone_id, seed):
    base = BASE[zone_id]
    pts = subdivide(base)
    params, perimeter = arc_params(pts)
    noise = smooth_noise(random.Random(seed), perimeter)
    normals = outward_normals(pts)
    moved = [clamp_to_frame(p, noise(s), n, FRAME[zone_id]) for p, s, n in zip(pts, params, normals)]
    for _ in range(CHAIKIN_PASSES):
        moved = chaikin(moved)
    out = []
    for x, y in moved:
        q = [r1(x), r1(y)]
        if not out or q != out[-1]:
            out.append(q)
    if out[0] == out[-1]:
        out.pop()
    return out


# ---------------- 净空 ----------------
def obstacles(doc):
    """(名称, 种类, 几何)：poly 阻挡、line 路线中线、circle (x, y, r)。"""
    out = [(b["id"], "poly", b["polygon"]) for b in doc.get("blockers", [])]
    out += [(r["id"], "line", r["points"]) for r in doc.get("routes", [])]
    for key in ("spawn_circles", "spawn_points", "respawn_points", "markers"):
        out += [(o["id"], "circle", (o["x_m"], o["y_m"], o.get("radius_m", 0))) for o in doc.get(key, [])]
    for z in doc.get("safe_zones", []):
        if "circle" in z:
            c = z["circle"]
            out.append((z["id"], "circle", (c["x_m"], c["y_m"], c["radius_m"])))
    return out


def clearance(poly, kind, geom):
    """多边形与对象的间距；重叠为负或 0。"""
    if kind == "circle":
        x, y, r = geom
        d = min(seg_dist((x, y), a, b) for a, b in edges(poly))
        return (-d if inside((x, y), poly) else d) - r
    if kind == "line":
        if any(inside(p, poly) for p in geom):
            return 0.0
        return min(seg_seg_dist(a, b, geom[i], geom[i + 1]) for a, b in edges(poly) for i in range(len(geom) - 1))
    if any(inside(p, geom) for p in poly) or any(inside(p, poly) for p in geom):
        return 0.0
    return min(seg_seg_dist(a, b, c, d) for a, b in edges(poly) for c, d in edges(geom))


def check(zone_id, poly, obs):
    base = BASE[zone_id]
    errs, rows = [], []
    a0, a1 = abs(signed_area(base)), abs(signed_area(poly))
    if abs(a1 / a0 - 1) > AREA_TOL:
        errs.append(f"{zone_id}: area {a0:.1f} → {a1:.1f} m² ({a1 / a0 - 1:+.1%}) beyond ±{AREA_TOL:.0%}")
    if not is_simple(poly):
        errs.append(f"{zone_id}: not a simple polygon")
    if (signed_area(poly) > 0) != (signed_area(base) > 0):
        errs.append(f"{zone_id}: winding flipped")
    if any(not (0 <= x <= SIZE_M and 0 <= y <= SIZE_M) for x, y in poly):
        errs.append(f"{zone_id}: vertex outside map bounds")
    out_frame = max(dist_outside(p, FRAME[zone_id]) for p in poly)
    if out_frame > FRAME_MARGIN_M + 0.1:
        errs.append(f"{zone_id}: {out_frame:.2f} m outside whitebox frame")
    for p in PROBES.get(zone_id, []):
        if not inside(p, poly):
            errs.append(f"{zone_id}: test probe {p} no longer inside")
    for name, kind, geom in obs:
        b, n = clearance(base, kind, geom), clearance(poly, kind, geom)
        rows.append((name, b, n))
        if n <= 0 or n < min(b - ENCROACH_M, FAR_M):
            errs.append(f"{zone_id}: {name} clearance {b:.2f} → {n:.2f} m")
    return errs, {"area": (a0, a1), "rows": rows, "out_frame": out_frame}


def build(doc):
    obs = obstacles(doc)
    result = {}
    for idx, zone_id in enumerate(BASE):
        for offset in range(MAX_RETRY + 1):
            poly = outline(zone_id, SEED + idx + 100 * offset)
            others = [result[z]["poly"] for z in result]
            errs, info = check(zone_id, poly, obs)
            errs += [f"{zone_id}: overlaps another bog" for o in others if clearance(poly, "poly", o) <= 0]
            if not errs:
                result[zone_id] = {"poly": poly, "offset": offset, **info}
                break
            print(f"{zone_id} seed offset {offset} rejected: " + "; ".join(errs[:3]), file=sys.stderr)
        else:
            raise SystemExit(f"{zone_id}: no seed offset in 0..{MAX_RETRY} passes the checks")
    return result


# ---------------- 写回 ----------------
def fmt_poly(head, poly):
    pts = [f"[{x}, {y}]" for x, y in poly]
    rows = [", ".join(pts[i:i + 8]) for i in range(0, len(pts), 8)]
    return head + "[" + (",\n" + " " * 8).join(rows) + "]}\n"


def seed_note(result):
    return ", ".join(f"{z} {SEED + i + 100 * r['offset']}" for i, (z, r) in enumerate(result.items()))


def ground_block(result):
    ind = "    "
    lines = [begin(ind, "ground"),
             f"{ind}# 深泽 bog：DZ-BS-1/2/3（03_content/10§3.2），自然轮廓（细分加平滑噪声，种子 {seed_note(result)}），\n",
             f"{ind}# 不出白盒框外 2 米；与下面 slow_zones 同一多边形。\n"]
    lines += [fmt_poly(f"{ind}- {{material: bog, polygon: ", r["poly"]) for r in result.values()]
    return "".join(lines) + end(ind, "ground")


def slow_block(result):
    ind = "  "
    lines = [begin(ind, "slow_zones"),
             f"{ind}# 与地表 bog 同一多边形（种子 {seed_note(result)}）。\n"]
    lines += [fmt_poly(f"{ind}- {{id: {z}, hazard_id: hz_bs_deep_marsh, polygon: ", r["poly"])
              for z, r in result.items()]
    return "".join(lines) + end(ind, "slow_zones")


def replace_between(text, b, e, block, legacy_start, legacy_stop):
    """有 BEGIN/END 就换中间；没有就把 legacy_start 行起到 legacy_stop 行之前（不含）换掉。"""
    if b in text:
        head, rest = text.split(b, 1)
        _, tail = rest.split(e, 1)
        return head + block + tail
    lines = text.splitlines(keepends=True)
    i = next(k for k, ln in enumerate(lines) if ln.startswith(legacy_start))
    j = next(k for k in range(i + 1, len(lines)) if lines[k].startswith(legacy_stop))
    return "".join(lines[:i]) + block + "".join(lines[j:])


def write_back(text, result):
    text = replace_between(text, begin("    ", "ground"), end("    ", "ground"), ground_block(result),
                           "    # 深泽 bog：", "    # 刷怪带岛")
    return replace_between(text, begin("  ", "slow_zones"), end("  ", "slow_zones"), slow_block(result),
                           "  - {id: dz_bs_1,", "safe_zones:")


def report(result):
    for z, r in result.items():
        a0, a1 = r["area"]
        print(f"{z}: seed offset {r['offset']}, {len(BASE[z])} → {len(r['poly'])} vertices, "
              f"area {a0:.1f} → {a1:.1f} m² ({a1 / a0 - 1:+.1%}), max {r['out_frame']:.2f} m outside whitebox frame")
        for name, b, n in sorted(r["rows"], key=lambda t: t[1])[:5]:
            print(f"    clearance {name:<16} base {b:7.2f}  new {n:7.2f}")


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()
    with open(MAP, encoding="utf-8") as f:
        text = f.read()
    result = build(yaml.safe_load(text))
    report(result)
    if not args.dry_run:
        new = write_back(text, result)
        if new != text:
            with open(MAP, "w", encoding="utf-8") as f:
                f.write(new)
        print(f"{'wrote' if new != text else 'unchanged'} {os.path.relpath(MAP, REPO)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
