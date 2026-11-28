package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuardRejectsDesignPaths(t *testing.T) {
	bad := []string{
		"design/02_requirements/05_combat.md",
		"00_governance/03_decisions.md",
		"08_operations/x.md",
		"archive/old.md",
		"reviews/2026-11-27_round4_fix_log.md",
		"DESIGN_INDEX.md",
		"art/icons/skill_a.png",
	}
	for _, p := range bad {
		if !isProtectedPath(p) {
			t.Errorf("%s is not protected", p)
		}
	}
	good := []string{"docs/tasks/README.md", "data/config/realm/realm_nodes.yaml", "server/internal/rules/attr/attr.go", "designer.md", "tools/art_check.py", "ASSET_LICENSES.csv"}
	for _, p := range good {
		if isProtectedPath(p) {
			t.Errorf("%s is protected", p)
		}
	}
}

func TestGuardCommand(t *testing.T) {
	list := writeFile(t, "paths.txt", "docs/a.md\ndesign/06_data/04_config.md\n")
	code, out := run(t, "guard", "-paths", list)
	if code != exitFail || !strings.Contains(out, "design/06_data/04_config.md") {
		t.Fatalf("exit %d, output:\n%s", code, out)
	}
	clean := writeFile(t, "paths.txt", "docs/a.md\n")
	if code, out := run(t, "guard", "-paths", clean); code != exitOK {
		t.Fatalf("clean list: exit %d\n%s", code, out)
	}
}

// joined builds strings that look like secrets at run time, so this file
// itself does not trip the scanner.
func joined(parts ...string) string { return strings.Join(parts, "") }

func TestSecretPatterns(t *testing.T) {
	bad := map[string]string{
		"private ip 192":   "SHJ_DEV_HOST=" + joined("192.", "168.2.11"),
		"private ip 10":    "host: " + joined("10.", "0.3.4"),
		"private ip 172":   "url = http://" + joined("172.", "20.1.1") + ":5432",
		"password literal": joined("DB_PASS", "WORD=") + "c0rrecthorsebattery",
		"token yaml":       joined("admin_to", "ken: ") + "abcdef0123456789",
		"pem key":          joined("-----BEGIN ", "RSA PRIVATE KEY-----"),
		"github token":     joined("gh", "p_") + strings.Repeat("a", 36),
		"aws key":          joined("AK", "IA") + "ABCDEFGHIJKLMNOP",
	}
	for name, line := range bad {
		if len(scanLine(line)) == 0 {
			t.Errorf("%s: %q not flagged", name, line)
		}
	}
	good := []string{
		"SHJ_DEV_HOST=",
		joined("SHJ_DB_PASS", "WORD="),
		"POSTGRES_PASSWORD: ${SHJ_DB_PASSWORD:?set it}",
		`password := os.Getenv("SHJ_DB_PASSWORD")`,
		"listen 127.0.0.1:18000 and 0.0.0.0",
		"version 1.10.0.4 of something", // not a private range
		"docs mention 10.5 percent",
		"token budget is described in 02_requirements/05",
		`		"secrets": runSecrets,`,
		`	tokenizer = newTokenizerForTest`,
		"    token_id: token_jindan",
		"  secret_key: loc.ui.secret_hint",
	}
	for _, line := range good {
		if fs := scanLine(line); len(fs) != 0 {
			t.Errorf("%q flagged: %v", line, fs)
		}
	}
}

func TestSecretsCommand(t *testing.T) {
	dir := t.TempDir()
	envExample := filepath.Join(dir, ".env.example")
	if err := os.WriteFile(envExample, []byte("# 注释\nSHJ_DEV_HOST=\n"+joined("SHJ_TEST_DATABASE", "_URL=")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	leaky := filepath.Join(dir, "deploy.sh")
	if err := os.WriteFile(leaky, []byte("#!/bin/sh\nHOST="+joined("192.", "168.1.5")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "img.png")
	if err := os.WriteFile(binary, []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 192, 168}, 0o600); err != nil {
		t.Fatal(err)
	}

	list := writeFile(t, "files.txt", envExample+"\n"+binary+"\n")
	if code, out := run(t, "secrets", "-files", list); code != exitOK {
		t.Fatalf(".env.example with empty values flagged: exit %d\n%s", code, out)
	}
	list = writeFile(t, "files.txt", envExample+"\n"+leaky+"\n")
	code, out := run(t, "secrets", "-files", list)
	if code != exitFail || !strings.Contains(out, "deploy.sh:2") {
		t.Fatalf("leaky file: exit %d\n%s", code, out)
	}
	if strings.Contains(out, "168.1.5") {
		t.Fatalf("report repeats the secret value:\n%s", out)
	}
}
