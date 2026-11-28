#!/usr/bin/env python3
"""Three-way cross-check of P0-D13 (P0-G09).

Compares three flat key→value maps: the values the design validator derives
from the design document tables, the A and B lines' expectation files
(server/internal/rules/*/testdata) and the values computed from the formal
data/config (shj-sim crossvalues). A key whose present values disagree is a
difference and is listed with all three values; a key missing on a side is
listed separately as partial coverage. The Markdown report is
deterministic. Exit code 1 when there is a difference.

Usage: crosscheck.py design.json expect.json config.json [--out report.md]
Each file is either a JSON object of key→value or a shj-sim JSON report
whose first section has key and value columns.
"""

from __future__ import annotations

import argparse
import json
import sys
from dataclasses import dataclass, field
from decimal import Decimal, InvalidOperation
from pathlib import Path

MISSING = "—"


@dataclass(frozen=True)
class Row:
    key: str
    design: str
    expect: str
    config: str


@dataclass
class Result:
    compared: int = 0
    diffs: list[Row] = field(default_factory=list)
    partial: list[Row] = field(default_factory=list)


def _same(a: str, b: str) -> bool:
    try:
        return Decimal(a) == Decimal(b)
    except (InvalidOperation, ValueError):
        return a == b


def compare(design: dict[str, str], expect: dict[str, str], config: dict[str, str]) -> Result:
    result = Result()
    for key in sorted(set(design) | set(expect) | set(config)):
        vals = [str(m[key]) if key in m else MISSING for m in (design, expect, config)]
        row = Row(key, *vals)
        present = [v for v in vals if v != MISSING]
        if any(not _same(present[0], v) for v in present[1:]):
            result.diffs.append(row)
        if len(present) < 3:
            result.partial.append(row)
        else:
            result.compared += 1
    return result


def load(path: Path) -> dict[str, str]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if isinstance(data, dict) and "sections" in data:
        rows = data["sections"][0]["rows"] if data["sections"] else []
        return {str(r[0]): str(r[1]) for r in rows}
    if not isinstance(data, dict):
        raise ValueError(f"{path}: expected a JSON object")
    return {str(k): str(v) for k, v in data.items()}


def render(result: Result) -> str:
    lines = ["# 设计文档、期望文件、配置三方交叉核对", "",
             f"- 三方都有的键：{result.compared}",
             f"- 差异：{len(result.diffs)}",
             f"- 只有一两方的键：{len(result.partial)}", "",
             "## 差异清单", ""]
    if not result.diffs:
        lines.append("无。")
    else:
        lines += ["| 键 | 设计文档 | 期望文件 | 配置 |", "| --- | --- | --- | --- |"]
        lines += [f"| {r.key} | {r.design} | {r.expect} | {r.config} |" for r in result.diffs]
    lines += ["", "## 只有一两方的键", ""]
    if not result.partial:
        lines.append("无。")
    else:
        lines += ["| 键 | 设计文档 | 期望文件 | 配置 |", "| --- | --- | --- | --- |"]
        lines += [f"| {r.key} | {r.design} | {r.expect} | {r.config} |" for r in result.partial]
    return "\n".join(lines) + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("design")
    parser.add_argument("expect")
    parser.add_argument("config")
    parser.add_argument("--out")
    args = parser.parse_args()
    result = compare(load(Path(args.design)), load(Path(args.expect)), load(Path(args.config)))
    text = render(result)
    if args.out:
        Path(args.out).write_text(text, encoding="utf-8")
    sys.stdout.write(text)
    return 1 if result.diffs else 0


if __name__ == "__main__":
    raise SystemExit(main())
