#!/usr/bin/env python3
"""Expectation side of the P0-D13 cross-check: the same keys as
collect_design.py, read from the A and B lines' expectation files under
server/internal/rules/*/testdata, as a flat key→value JSON object on stdout.

Usage: collect_expect.py --rules server/internal/rules
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

# Cycle-share rows of econ/testdata/cycle_expect.txt: share band node ... p50%.
SHARE_BANDS = {("G1", "1"), ("G1", "8"), ("G1", "20"), ("G2", "12"), ("G3", "20")}


def rows(path: Path) -> list[list[str]]:
    out = []
    for line in path.read_text(encoding="utf-8").splitlines():
        f = line.split()
        if f and not f[0].startswith("#"):
            out.append(f)
    return out


def collect(rules: Path) -> dict[str, str]:
    out: dict[str, str] = {}
    for f in rows(rules / "realm" / "testdata" / "realm_nodes.txt"):
        node = f[0]
        for i, k in enumerate(("attack", "hp", "defense", "k")):
            out[f"growth.node.{node}.{k}"] = f[4 + i]
    for f in rows(rules / "forge" / "testdata" / "enhance_expect.txt"):
        if len(f) == 3 and f[0].isdigit():
            out[f"enhance.node.{f[0]}.materials"] = f[1]
            out[f"enhance.node.{f[0]}.stone_base"] = f[2]
    for f in rows(rules / "forge" / "testdata" / "craft_expect.txt"):
        if f[0] in ("craft", "reforge") and len(f) >= 4:
            out[f"{f[0]}.node.{f[1]}.materials"] = f[2]
            out[f"{f[0]}.node.{f[1]}.stone_base"] = f[3]
    for f in rows(rules / "item" / "testdata" / "item.txt"):
        if f[0] == "quality" and len(f) == 4:
            out[f"quality.{f[1]}.q_fp"] = f[3]
    for f in rows(rules / "econ" / "testdata" / "cycle_expect.txt"):
        if f[0] == "share" and (f[1], f[2]) in SHARE_BANDS:
            out[f"cycle.share.{f[1]}.node{f[2]}"] = f[4]
    return out


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--rules", required=True)
    args = parser.parse_args()
    json.dump(collect(Path(args.rules)), sys.stdout, ensure_ascii=False, indent=1, sort_keys=True)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
