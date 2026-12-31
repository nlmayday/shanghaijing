package main

import (
	"strings"
	"testing"
)

// Contention refusals (目标刚被别人打死、射程边缘移动) get their own table and
// stay out of the error-code table (总指挥 2026-12-31).
func TestRenderContentionRefusalsSeparately(t *testing.T) {
	r := buildP2Report(p2Run())
	r.ErrorCodes = map[string]int64{"SKILL_INVALID_TARGET": 401, "SKILL_OUT_OF_RANGE": 116, "ASSET_PENDING": 3}
	md := renderP2Report(r)
	i, j := strings.Index(md, "## 错误码分布"), strings.Index(md, "## 竞争性拒绝")
	if i < 0 || j < 0 || j < i {
		t.Fatalf("sections missing or out of order:\n%s", md)
	}
	errs, cont := md[i:j], md[j:]
	if !strings.Contains(errs, "| ASSET_PENDING | 3 |") || strings.Contains(errs, "SKILL_INVALID_TARGET") || strings.Contains(errs, "SKILL_OUT_OF_RANGE") {
		t.Errorf("error table:\n%s", errs)
	}
	if !strings.Contains(cont, "| SKILL_INVALID_TARGET | 401 |") || !strings.Contains(cont, "| SKILL_OUT_OF_RANGE | 116 |") {
		t.Errorf("contention table:\n%s", cont)
	}
}
