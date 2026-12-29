package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// coverProfile builds a coverprofile in which pkg has covered of total
// statements (one statement per block).
func coverProfile(pkg string, covered, total int) string {
	var b strings.Builder
	b.WriteString("mode: atomic\n")
	for i := 0; i < total; i++ {
		count := 0
		if i < covered {
			count = 1
		}
		fmt.Fprintf(&b, "%s/f.go:%d.1,%d.9 1 %d\n", pkg, i+1, i+1, count)
	}
	return b.String()
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := runMain(args, &out)
	return code, out.String()
}

const mod = "github.com/nlmayday/shanghaijing/server"

func TestCoverGate(t *testing.T) {
	cases := []struct {
		name     string
		covered  int
		wantCode int
	}{
		{"79 percent fails", 79, 1},
		{"80 percent passes", 80, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := writeFile(t, "c.out", coverProfile(mod+"/internal/rules/loot", c.covered, 100))
			code, out := run(t, "cover", "-profile", p, "-min", "80", "-dirs", "internal/rules,internal/asset,internal/domain")
			if code != c.wantCode {
				t.Fatalf("exit %d, want %d; output:\n%s", code, c.wantCode, out)
			}
			if c.wantCode != 0 && !strings.Contains(out, "internal/rules/loot") {
				t.Fatalf("failure does not name the package:\n%s", out)
			}
		})
	}
}

func TestCoverGateIgnoresOtherDirs(t *testing.T) {
	p := writeFile(t, "c.out", coverProfile(mod+"/internal/platform/log", 10, 100))
	if code, out := run(t, "cover", "-profile", p, "-min", "80", "-dirs", "internal/rules"); code != 0 {
		t.Fatalf("exit %d for a package outside the gated dirs:\n%s", code, out)
	}
}

func TestCoverGateMergesDuplicateBlocks(t *testing.T) {
	// The same block reported twice (once uncovered, once covered) counts once, as covered.
	prof := "mode: atomic\n" +
		mod + "/internal/rules/loot/f.go:1.1,1.9 1 0\n" +
		mod + "/internal/rules/loot/f.go:1.1,1.9 1 3\n"
	p := writeFile(t, "c.out", prof)
	if code, out := run(t, "cover", "-profile", p, "-min", "80", "-dirs", "internal/rules"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestCoverGateBadProfile(t *testing.T) {
	p := writeFile(t, "c.out", "mode: atomic\nnot a line\n")
	if code, _ := run(t, "cover", "-profile", p, "-min", "80", "-dirs", "internal/rules"); code == 0 {
		t.Fatal("a malformed profile passed")
	}
	if code, _ := run(t, "cover", "-profile", filepath.Join(t.TempDir(), "missing"), "-min", "80"); code == 0 {
		t.Fatal("a missing profile passed")
	}
}

func TestImportsCheck(t *testing.T) {
	code, out := run(t, "imports", "-root", "testdata/badimport")
	if code == 0 {
		t.Fatalf("rules importing gamedata passed:\n%s", out)
	}
	if !strings.Contains(out, filepath.Join("rules", "loot", "loot.go")) || !strings.Contains(out, "internal/gamedata") {
		t.Fatalf("report does not name the file and the import:\n%s", out)
	}
	if code, out := run(t, "imports", "-root", "testdata/clean"); code != 0 {
		t.Fatalf("clean tree failed:\n%s", out)
	}
}

func TestImportsCheckLayers(t *testing.T) {
	code, out := run(t, "imports", "-root", "testdata/badlayer")
	if code == 0 {
		t.Fatalf("domain importing gateway passed:\n%s", out)
	}
	if !strings.Contains(out, filepath.Join("domain", "bag", "bag.go")) {
		t.Fatalf("report does not name the file:\n%s", out)
	}
}

// P1-S06: content imports only combat/api, rules and platform, and only cmd
// imports content.
func TestImportsCheckContent(t *testing.T) {
	code, out := run(t, "imports", "-root", "testdata/badcontent")
	if code == 0 {
		t.Fatalf("content importing world internals passed:\n%s", out)
	}
	for _, want := range []string{
		filepath.Join("content", "skill", "skill.go") + ":3:8: content-import: example.com/fixture/internal/world/zone",
		filepath.Join("world", "world.go") + ":3:8: content-user: example.com/fixture/internal/content/skill",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestForbidCheck(t *testing.T) {
	for _, dir := range []string{"testdata/badforbid", "testdata/badrand"} {
		code, out := run(t, "forbid", "-root", dir)
		if code == 0 {
			t.Fatalf("%s passed:\n%s", dir, out)
		}
		if !strings.Contains(out, filepath.Join("rules", "loot", "loot.go")) {
			t.Fatalf("%s: report does not name the file:\n%s", dir, out)
		}
	}
	if code, out := run(t, "forbid", "-root", "testdata/clean"); code != 0 {
		t.Fatalf("clean tree failed:\n%s", out)
	}
}

const benchOld = `goos: darwin
goarch: arm64
pkg: example.com/x
BenchmarkSlow-8     	 1000000	      1000 ns/op	       0 B/op
BenchmarkSlow-8     	 1000000	      1000 ns/op	       0 B/op
BenchmarkFine-8     	 1000000	      2000 ns/op	       0 B/op
BenchmarkGone-8     	 1000000	      2000 ns/op	       0 B/op
PASS
`

const benchNew = `goos: darwin
goarch: arm64
pkg: example.com/x
BenchmarkSlow-8     	 1000000	      1250 ns/op	       0 B/op
BenchmarkSlow-8     	 1000000	      1260 ns/op	       0 B/op
BenchmarkFine-8     	 1000000	      2200 ns/op	       0 B/op
BenchmarkNew-8      	 1000000	      9999 ns/op	       0 B/op
PASS
`

func TestBenchRegression(t *testing.T) {
	old := writeFile(t, "old.txt", benchOld)
	cur := writeFile(t, "new.txt", benchNew)
	code, out := run(t, "bench", "-old", old, "-new", cur, "-max-slowdown", "20")
	if code == 0 {
		t.Fatalf("25%% slowdown passed:\n%s", out)
	}
	if !strings.Contains(out, "BenchmarkSlow") {
		t.Fatalf("slow benchmark not reported:\n%s", out)
	}
	if strings.Contains(out, "REGRESSION BenchmarkFine") {
		t.Fatalf("10%% slowdown reported:\n%s", out)
	}
}

// bench5 renders runs of one benchmark.
func bench5(name string, ns ...string) string {
	out := "pkg: example.com/x\n"
	for _, v := range ns {
		out += name + "-8   \t 1000\t " + v + " ns/op\t 0 B/op\n"
	}
	return out + "PASS\n"
}

// ISS-170 / DEC-2026-142: best of five, threshold 30%.
func TestBenchThirtyPercent(t *testing.T) {
	old := writeFile(t, "old.txt", bench5("BenchmarkA", "1000", "1000", "1000", "1000", "1000"))
	for _, c := range []struct {
		ns   string
		fail bool
	}{{"1290", false}, {"1310", true}} {
		cur := writeFile(t, "new"+c.ns+".txt", bench5("BenchmarkA", c.ns, c.ns, c.ns, c.ns, c.ns))
		code, out := run(t, "bench", "-old", old, "-new", cur)
		if (code != 0) != c.fail {
			t.Fatalf("%s ns vs 1000: exit %d, fail want %v:\n%s", c.ns, code, c.fail, out)
		}
	}
}

func TestBenchBestOfFive(t *testing.T) {
	// The noisy runs are ignored; the minimum decides.
	old := writeFile(t, "old.txt", bench5("BenchmarkA", "1000", "3000", "1100", "5000", "1200"))
	cur := writeFile(t, "new.txt", bench5("BenchmarkA", "9000", "1250", "4000", "1300", "8000"))
	code, out := run(t, "bench", "-old", old, "-new", cur)
	if code != 0 || !strings.Contains(out, "1000.0 -> 1250.0") {
		t.Fatalf("minimum not used: exit %d\n%s", code, out)
	}
}

func TestBenchMissingBaselineSkipped(t *testing.T) {
	cur := writeFile(t, "new.txt", bench5("BenchmarkA", "1000"))
	code, out := run(t, "bench", "-old", filepath.Join(t.TempDir(), "baseline.txt"), "-new", cur)
	if code != 0 || !strings.Contains(out, "no baseline, skipped") {
		t.Fatalf("missing baseline: exit %d\n%s", code, out)
	}
}

func TestBenchMalformedLine(t *testing.T) {
	old := writeFile(t, "old.txt", bench5("BenchmarkA", "1000"))
	cur := writeFile(t, "new.txt", "pkg: example.com/x\nBenchmarkA-8 \t 1000\t fast ns/op\n")
	code, out := run(t, "bench", "-old", old, "-new", cur)
	if code == 0 || !strings.Contains(out, "new.txt:2") || !strings.Contains(out, "malformed") {
		t.Fatalf("malformed line: exit %d\n%s", code, out)
	}
}

func TestBenchNoRegression(t *testing.T) {
	old := writeFile(t, "old.txt", benchOld)
	if code, out := run(t, "bench", "-old", old, "-new", old, "-max-slowdown", "20"); code != 0 {
		t.Fatalf("identical results failed:\n%s", out)
	}
}

func TestUsage(t *testing.T) {
	if code, _ := run(t); code != 2 {
		t.Fatalf("no subcommand: exit %d, want 2", code)
	}
	if code, _ := run(t, "nope"); code != 2 {
		t.Fatalf("unknown subcommand: exit %d, want 2", code)
	}
}

func TestVersion(t *testing.T) {
	code, out := run(t, "version")
	if code != 0 || !strings.Contains(out, "commit=") {
		t.Fatalf("version: exit %d, output %q", code, out)
	}
}

// P2-S04: no domain package imports world (a domain package defines the
// interface it needs itself).
func TestImportsCheckDomainNoWorld(t *testing.T) {
	code, out := run(t, "imports", "-root", "testdata/baddomainworld")
	if code == 0 {
		t.Fatalf("domain importing world passed:\n%s", out)
	}
	want := filepath.Join("domain", "reward", "reward.go") + ":3:8: domain-import: example.com/fixture/internal/world/port"
	if !strings.Contains(out, want) {
		t.Fatalf("report lacks %q:\n%s", want, out)
	}
}

// The real tree obeys the same rule.
func TestImportsRepoDomainNoWorld(t *testing.T) {
	code, out := run(t, "imports", "-root", "../..")
	if code != 0 {
		t.Fatalf("repo import check failed:\n%s", out)
	}
}

// P2-S04: no asset package imports world either.
func TestImportsCheckAssetNoWorld(t *testing.T) {
	code, out := run(t, "imports", "-root", "testdata/badassetworld")
	if code == 0 {
		t.Fatalf("asset importing world passed:\n%s", out)
	}
	want := filepath.Join("asset", "loot", "loot.go") + ":3:8: asset-import: example.com/fixture/internal/world/port"
	if !strings.Contains(out, want) {
		t.Fatalf("report lacks %q:\n%s", want, out)
	}
}
