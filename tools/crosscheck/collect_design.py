#!/usr/bin/env python3
"""Design side of the P0-D13 cross-check: the values that
tools/equipment_growth_validator.py parses and derives from the design
document tables, as a flat key→value JSON object on stdout.

The validator is imported, not modified: its table parsers and its own
run() metrics provide every value. Keys:

- growth.node.<n>.{attack,hp,defense,k}         02_requirements/06 §3
- enhance.node.<n>.{materials,stone_base}       02_requirements/22 (whole set +0→+12)
- craft.node.<n>.{materials,stone_base}         02_requirements/22 (eight slots, one craft each)
- reforge.node.<n>.{materials,stone_base}       02_requirements/22 (eight slots, one reforge each)
- quality.<id>.q_fp                             02_requirements/07 quality table (Q × 10000)
- cycle.share.<band>.node<n>                    22 §2.1.1 enhancement share of the P50 cycle, % to one decimal

Usage: collect_design.py --validator path/to/equipment_growth_validator.py
"""

from __future__ import annotations

import argparse
import importlib.util
import json
import sys
from decimal import ROUND_HALF_UP, Decimal
from pathlib import Path
from types import ModuleType

# Grade names of the design tables → quality IDs (06_data/04 §6.2).
QUALITY_IDS = {"凡品": "fan", "灵品": "ling", "宝品": "bao", "仙品": "xian", "神品": "shen"}
# Cycle-share metric names of the validator → cross-check keys.
SHARE_KEYS = {"G1-node1": "G1.node1", "G1-node8": "G1.node8", "G1-node20": "G1.node20", "G2": "G2.node12", "G3": "G3.node20"}

ENHANCE_HEADER = "| 节点 | 强化倍率 | 材料总数 | 灵石基数（r=1） |"
CRAFT_HEADER = "| 节点 | 材料曲线q | 整套8个部位打造材料 |"
REFORGE_HEADER = "| 节点 | 材料曲线q | 八部位各重铸1次材料 |"
QUALITY_HEADER = "| 品阶 | 系数Q | 词条数 | 允许词条档位 | 定位 |"
STONE_COL = "灵石基数（实际再×r_item）"


def load_validator(path: Path) -> ModuleType:
    spec = importlib.util.spec_from_file_location("equipment_growth_validator", path)
    if spec is None or spec.loader is None:
        raise ImportError(f"cannot load {path}")
    mod = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = mod
    spec.loader.exec_module(mod)
    return mod


def one_decimal(v: Decimal) -> str:
    return str(v.quantize(Decimal("0.1"), rounding=ROUND_HALF_UP))


def collect(v: ModuleType) -> dict[str, str]:
    docs = v.load_docs()
    out: dict[str, str] = {}
    for row in v.parse_growth(docs["progression"]):
        for k in ("attack", "hp", "defense", "k"):
            out[f"growth.node.{row['node']}.{k}"] = str(row[k])
    for row in v.parse_cost_table(docs["costs"], ENHANCE_HEADER):
        n = int(row["节点"])
        out[f"enhance.node.{n}.materials"] = str(int(v.number(row["材料总数"])))
        out[f"enhance.node.{n}.stone_base"] = str(int(v.number(row["灵石基数（r=1）"])))
    for name, header, col in (("craft", CRAFT_HEADER, "整套8个部位打造材料"), ("reforge", REFORGE_HEADER, "八部位各重铸1次材料")):
        for row in v.parse_cost_table(docs["costs"], header):
            n = int(row["节点"])
            out[f"{name}.node.{n}.materials"] = str(int(v.number(row[col])))
            out[f"{name}.node.{n}.stone_base"] = str(int(v.number(row[STONE_COL])))
    header, rows = v.table_after(docs["equipment"], QUALITY_HEADER)
    for r in rows:
        values = dict(zip(header, r))
        qid = QUALITY_IDS.get(values["品阶"])
        if qid:
            out[f"quality.{qid}.q_fp"] = str(int(v.number(values["系数Q"]) * 10000))
    for name, share in v.run().metrics.get("enhancement_cycle_shares", {}).items():
        key = SHARE_KEYS.get(name)
        if key:
            out[f"cycle.share.{key}"] = one_decimal(Decimal(share.rstrip("%")))
    return out


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--validator", required=True)
    args = parser.parse_args()
    json.dump(collect(load_validator(Path(args.validator))), sys.stdout, ensure_ascii=False, indent=1, sort_keys=True)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
