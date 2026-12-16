package main

import (
	"strings"
	"testing"
)

// 生成的图片一律不进 git（用户 2026-12-16）：png、jpg、jpeg、webp、gif、psd 不在白名单就失败，扩展名不分大小写。
func TestImagesRejectsUnlistedImages(t *testing.T) {
	files := writeFile(t, "files.txt", strings.Join([]string{
		"docs/a.md",
		"web/shot.PNG",
		"tools/x/photo.jpeg",
		"e2e/out/frame.webp",
		"web/src/ui/fixture.png",
		"reports/anim.gif",
		"art/src.psd",
		"web/pic.jpg",
	}, "\n"))
	allow := writeFile(t, "allow.txt", "# 注释与空行忽略\n\nweb/src/ui/fixture.png\n")
	code, out := run(t, "images", "-files", files, "-allow", allow)
	if code != exitFail {
		t.Fatalf("exit %d, want fail\n%s", code, out)
	}
	for _, p := range []string{"web/shot.PNG", "tools/x/photo.jpeg", "e2e/out/frame.webp", "reports/anim.gif", "art/src.psd", "web/pic.jpg"} {
		if !strings.Contains(out, p) {
			t.Errorf("%s not reported\n%s", p, out)
		}
	}
	for _, p := range []string{"docs/a.md", "web/src/ui/fixture.png"} {
		if strings.Contains(out, p) {
			t.Errorf("%s reported\n%s", p, out)
		}
	}
}

func TestImagesCleanListPasses(t *testing.T) {
	files := writeFile(t, "files.txt", "docs/a.md\nweb/src/ui/fixture.png\nweb/src/logo.svg\n")
	allow := writeFile(t, "allow.txt", "web/src/ui/fixture.png\n")
	if code, out := run(t, "images", "-files", files, "-allow", allow); code != exitOK {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

// 白名单文件必须给，缺了是用法错误，不是放行。
func TestImagesNeedsAllowList(t *testing.T) {
	files := writeFile(t, "files.txt", "docs/a.md\n")
	if code, _ := run(t, "images", "-files", files, "-allow", files+".missing"); code != exitUsage {
		t.Fatalf("missing allow list: exit %d, want usage", code)
	}
}
