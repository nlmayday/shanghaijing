#!/usr/bin/env python3
"""核对 docs/tasks 与设计文档的编号对应关系，并生成 docs/tasks/COVERAGE.md。

检查四件事：
1. 任务文件引用的需求、验收、界面编号都在设计文档里真实存在；
2. 首发范围内的需求编号（FR/NFR）、界面编号（UI-*）和验收编号都至少落到一条任务上；
3. 任务编号唯一，依赖引用的任务编号存在；
4. 每条任务有“依据”和“完成标准”，服务端与内容任务（A、B、F 线）有“测试先行”。

只用 Python 标准库。设计文档只在开发机上；没有设计文档时只做第 3、4 项。
用法：python3 tools/task_coverage.py [--write]
"""

from __future__ import annotations

import argparse
import glob
import re
import sys
from collections import defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TASKS = ROOT / "docs" / "tasks"
DESIGN = ROOT / "design"

ID_RE = re.compile(
    r"(?<![A-Za-z0-9-])("
    r"(?:FR|NFR)-[A-Z]+-\d{3}"
    r"|TX-\d{3}|CFG-CHK-\d{3}|OPS-AT-\d{3}|CN-GATE-\d{3}|DISC-\d{3}"
    r"|TC-[A-Z]+-\d{3}|BG-\d{2}|NS-\d{2}"
    r"|(?:CORE|ITEM|VEIN|SEC|MERGE)-\d{3}"
    r"|(?:CBT|BASE|QUEST|PROG|ACHV|RISK|SOC|ECO|LIVE|PAY|GOV)-B\d{2}"
    r"|UI-[A-Z]+-\d{3}"
    r"|TR-\d{2}"
    r")(?![0-9])"
)
# 范围写法：TX-001～TX-043、TX-001～043、SOC-B01～B11
RANGE_RE = re.compile(
    r"((?:[A-Z]+-)+B?)(\d{2,3})\s*(?:[～~—–-]{1,2}|至)\s*(?:(?:[A-Z]+-)+B?|B)?(\d{2,3})(?![0-9])"
)
# 通配写法：SOC-B*、TX-*、UI-GUILD-*
WILD_RE = re.compile(r"(?<![A-Za-z0-9-])((?:[A-Z]+-)+B?)\*")
TASK_RE = re.compile(r"^- \[[ x]\] \*\*(P\d-[A-GS]\d{2})\s+(.+?)\*\*(.*)$")
TASK_REF_RE = re.compile(r"(?<![A-Za-z0-9-])(P\d-[A-GS]\d{2})(?![0-9])")

# 不进首发范围的编号（多服阶段，DEC-2026-017）
DEFERRED = (
    {"FR-XSRV-001", "FR-XSRV-002", "FR-XSRV-003"}
    | {f"MERGE-{i:03d}" for i in range(1, 9)}
    | {f"TX-{i:03d}" for i in range(35, 39)}
    | {"UI-CROSS-001", "UI-MIGRATE-001", "UI-SPECT-001", "ITEM-007", "OPS-AT-012"}
)
# 设计文档里用作编号格式示例的假编号
EXAMPLES = {"FR-MKT-014", "TC-ASSET-021", "FR-XXX-001", "FR-XXX-002"}
# 需要全部落到任务上的编号族
MUST_COVER = (
    "FR-", "NFR-", "UI-", "TR-", "TX-", "CFG-CHK-", "TC-", "BG-", "NS-", "DISC-", "OPS-AT-",
    "CORE-", "ITEM-", "VEIN-", "SEC-", "CBT-B", "BASE-B", "QUEST-B", "PROG-B",
    "ACHV-B", "RISK-B", "SOC-B", "ECO-B", "LIVE-B", "PAY-B", "GOV-B",
)


def family(ident: str) -> str:
    return re.sub(r"\d+$", "", ident)


def design_ids() -> set[str]:
    found: set[str] = set()
    files = [DESIGN / "README.md"] + [Path(p) for p in sorted(glob.glob(str(DESIGN / "0*" / "*.md")))]
    for path in files:
        if path.exists():
            found.update(ID_RE.findall(path.read_text(encoding="utf-8")))
    # 试验场功能编号定义在仓库内的架构文档里
    tr = ROOT / "docs" / "architecture" / "test-range.md"
    if tr.exists():
        found.update(i for i in ID_RE.findall(tr.read_text(encoding="utf-8")) if i.startswith("TR-"))
    return found - EXAMPLES


def expand(text: str, known: set[str]) -> set[str]:
    """把一段文字里的编号、范围和通配展开成编号集合。"""
    out = set(ID_RE.findall(text))
    for prefix, lo, hi in RANGE_RE.findall(text):
        width = len(lo)
        if int(lo) <= int(hi) <= int(lo) + 200:
            for n in range(int(lo), int(hi) + 1):
                ident = f"{prefix}{n:0{width}d}"
                if ID_RE.fullmatch(ident):
                    out.add(ident)
    for prefix in WILD_RE.findall(text):
        out.update(i for i in known if family(i) == prefix)
    return out


def parse_tasks() -> tuple[dict[str, dict], list[str]]:
    tasks: dict[str, dict] = {}
    problems: list[str] = []
    for path in sorted(TASKS.glob("P[0-9]/*.md")):
        rel = path.relative_to(ROOT)
        lane = path.stem
        current = None
        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            m = TASK_RE.match(line)
            if m:
                tid = m.group(1)
                if tid in tasks:
                    problems.append(f"任务编号重复：{tid}（{rel}:{lineno} 与 {tasks[tid]['file']}）")
                current = {"id": tid, "title": m.group(2), "head": m.group(3), "file": str(rel),
                           "lane": lane, "line": lineno, "body": []}
                tasks[tid] = current
            elif current is not None:
                if line.startswith("## ") or (line.startswith("- [") and not line.startswith("  ")):
                    current = None
                else:
                    current["body"].append(line)
    return tasks, problems


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="写出 docs/tasks/COVERAGE.md")
    args = parser.parse_args()

    known = design_ids()
    tasks, problems = parse_tasks()
    have_design = bool(known)

    refs: dict[str, set[str]] = defaultdict(set)
    for tid, task in tasks.items():
        body = "\n".join(task["body"])
        text = task["title"] + task["head"] + "\n" + body
        # 合同（S）与门禁（G）任务写法较自由，只要求有内容；E 线用“验收”
        if tid[3] in "ABCDF" and "依据：" not in body:
            problems.append(f"{tid} 缺“依据”（{task['file']}:{task['line']}）")
        if tid[3] in "ABCDF" and "完成标准" not in body:
            problems.append(f"{tid} 缺“完成标准”（{task['file']}:{task['line']}）")
        if tid[3] == "E" and "验收" not in body and "完成标准" not in body:
            problems.append(f"{tid} 缺“验收”（{task['file']}:{task['line']}）")
        if tid[3] in "SG" and not body.strip() and len(task["title"] + task["head"]) < 20:
            problems.append(f"{tid} 没有内容（{task['file']}:{task['line']}）")
        if tid[3] in "ABF" and "测试先行" not in body:
            problems.append(f"{tid} 是服务端任务但缺“测试先行”（{task['file']}:{task['line']}）")
        for dep in TASK_REF_RE.findall(task["head"]):
            if dep not in tasks:
                problems.append(f"{tid} 依赖的 {dep} 不存在（{task['file']}:{task['line']}）")
        for ident in expand(text, known):
            refs[ident].add(tid)

    # 阶段 README 的门禁和试玩清单里出现的编号也算已安排验收
    gate_refs: set[str] = set()
    for path in TASKS.glob("P[0-9]/README.md"):
        gate_refs |= expand(path.read_text(encoding="utf-8"), known)

    unknown: list[str] = []
    uncovered: list[str] = []
    if have_design:
        all_refs = set(refs) | gate_refs
        unknown = sorted(i for i in all_refs if i not in known)
        for ident in sorted(known - DEFERRED):
            if ident.startswith(MUST_COVER) and ident not in refs:
                uncovered.append(ident)

    print(f"任务数：{len(tasks)}；设计文档编号数：{len(known)}")
    by_phase: dict[str, dict[str, int]] = defaultdict(lambda: defaultdict(int))
    for tid in tasks:
        by_phase[tid[:2]][tid[3]] += 1
    for phase in sorted(by_phase):
        row = "  ".join(f"{k}:{v}" for k, v in sorted(by_phase[phase].items()))
        print(f"  {phase}  {row}  合计 {sum(by_phase[phase].values())}")
    for p in problems:
        print("问题：", p)
    if unknown:
        print(f"任务引用了设计文档里不存在的编号（{len(unknown)}）：", "、".join(unknown))
    if uncovered:
        print(f"首发范围内未落到任何任务的编号（{len(uncovered)}）：", "、".join(uncovered))
    if not have_design:
        print("未找到设计文档，只做了任务格式检查。")

    if args.write and have_design:
        write_coverage(refs, known, uncovered, by_phase)
    return 1 if (problems or unknown or uncovered) else 0


def write_coverage(
    refs: dict[str, set[str]],
    known: set[str],
    uncovered: list[str],
    by_phase: dict[str, dict[str, int]],
) -> None:
    lines = [
        "# 需求与验收编号覆盖表",
        "",
        "由 `tools/task_coverage.py --write` 生成，不要手改。改了任务文件后重新生成。",
        "",
        "## 1. 任务数",
        "",
        "| 阶段 | A | B | C | D | E | F | 合同 S | 门禁 G | 合计 |",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    total: dict[str, int] = defaultdict(int)
    for phase in sorted(by_phase):
        c = by_phase[phase]
        for k, v in c.items():
            total[k] += v
        lines.append(f"| {phase} | " + " | ".join(str(c.get(k, 0)) for k in "ABCDEFSG") + f" | {sum(c.values())} |")
    lines.append("| 合计 | " + " | ".join(str(total.get(k, 0)) for k in "ABCDEFSG") + f" | {sum(total.values())} |")

    def table(title: str, prefixes: tuple[str, ...]) -> None:
        lines.extend(["", f"## {title}", "", "| 编号 | 任务 |", "|---|---|"])
        for ident in sorted(i for i in known if i.startswith(prefixes)):
            if ident in DEFERRED:
                lines.append(f"| {ident} | 多服阶段，不排期 |")
            else:
                lines.append(f"| {ident} | {'、'.join(sorted(refs.get(ident, []))) or '**未覆盖**'} |")

    table("2. 功能需求（FR）", ("FR-",))
    table("3. 非功能需求（NFR）", ("NFR-",))
    table("4. 界面（Screen ID）", ("UI-",))
    table("4a. 试验场功能（TR）", ("TR-",))
    table("5. 事务与故障用例（TX）", ("TX-",))
    table("6. 配置校验（CFG-CHK）", ("CFG-CHK-",))
    table("7. 公式与构筑回归（TC、BG）", ("TC-", "BG-"))
    table("8. 验收目录用例", ("CORE-", "ITEM-", "CBT-B", "BASE-B", "QUEST-B", "PROG-B", "ACHV-B",
                          "RISK-B", "SOC-B", "VEIN-", "ECO-B", "LIVE-B", "PAY-B", "GOV-B", "SEC-",
                          "NS-", "DISC-", "OPS-AT-"))
    lines.extend(["", "## 9. 未覆盖", "", "、".join(uncovered) if uncovered else "无。", ""])
    (TASKS / "COVERAGE.md").write_text("\n".join(lines), encoding="utf-8")
    print("已写出 docs/tasks/COVERAGE.md")


if __name__ == "__main__":
    sys.exit(main())
