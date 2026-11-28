#!/usr/bin/env python3
"""Tests of crosscheck.py (P0-D13 测试先行): three fixtures with one cell
changed; the script reports the difference with all three values."""

from __future__ import annotations

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import crosscheck  # noqa: E402

FIXTURE = {
    "growth.node.1.attack": "60",
    "growth.node.20.attack": "1600",
    "enhance.node.20.materials": "1147",
    "cycle.share.G2": "22.9",
}


def config_report(values: dict[str, str]) -> dict:
    """The shj-sim crossvalues JSON report shape."""
    return {"command": "crossvalues", "sections": [{"title": "v", "columns": ["key", "value"],
                                                    "rows": [[k, v] for k, v in values.items()]}]}


class CrossCheckTest(unittest.TestCase):
    def test_all_equal(self) -> None:
        result = crosscheck.compare(FIXTURE, dict(FIXTURE), dict(FIXTURE))
        self.assertEqual(result.diffs, [])
        self.assertEqual(result.compared, len(FIXTURE))

    def test_one_cell_changed_reports_three_values(self) -> None:
        for side in range(3):
            sides = [dict(FIXTURE), dict(FIXTURE), dict(FIXTURE)]
            sides[side]["enhance.node.20.materials"] = "1148"
            result = crosscheck.compare(*sides)
            self.assertEqual(len(result.diffs), 1, side)
            d = result.diffs[0]
            self.assertEqual(d.key, "enhance.node.20.materials")
            want = ["1147", "1147", "1147"]
            want[side] = "1148"
            self.assertEqual([d.design, d.expect, d.config], want)

    def test_missing_side_is_not_a_difference_but_listed(self) -> None:
        expect = dict(FIXTURE)
        del expect["cycle.share.G2"]
        result = crosscheck.compare(FIXTURE, expect, dict(FIXTURE))
        self.assertEqual(result.diffs, [])
        self.assertIn("cycle.share.G2", [m.key for m in result.partial])

    def test_numbers_compare_by_value(self) -> None:
        a = {"x": "22.90"}
        result = crosscheck.compare(a, {"x": "22.9"}, {"x": "22.9"})
        self.assertEqual(result.diffs, [])

    def test_cli_exit_code_and_report(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            t = Path(tmp)
            (t / "design.json").write_text(json.dumps(FIXTURE))
            changed = dict(FIXTURE, **{"growth.node.1.attack": "61"})
            (t / "expect.json").write_text(json.dumps(changed))
            (t / "config.json").write_text(json.dumps(config_report(FIXTURE)))
            out = t / "report.md"
            proc = subprocess.run([sys.executable, "-I", str(HERE / "crosscheck.py"), str(t / "design.json"),
                                   str(t / "expect.json"), str(t / "config.json"), "--out", str(out)],
                                  capture_output=True, text=True)
            self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
            text = out.read_text()
            self.assertIn("| growth.node.1.attack | 60 | 61 | 60 |", text)
            again = t / "again.md"
            subprocess.run([sys.executable, "-I", str(HERE / "crosscheck.py"), str(t / "design.json"),
                            str(t / "expect.json"), str(t / "config.json"), "--out", str(again)], capture_output=True)
            self.assertEqual(text, again.read_text(), "report is not deterministic")


if __name__ == "__main__":
    unittest.main()
