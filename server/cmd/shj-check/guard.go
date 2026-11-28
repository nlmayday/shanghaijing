package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// protectedPrefixes are the design and art paths that never enter the public
// repository (AGENTS.md §9; .gitignore). A path is protected when it equals
// one of these or lies below it.
var protectedPrefixes = []string{
	"design", "art", "archive", "reviews", "DESIGN_INDEX.md",
	"00_governance", "01_product", "02_requirements", "03_content", "04_ux",
	"05_technology", "06_data", "07_qa", "08_operations",
}

func isProtectedPath(p string) bool {
	p = strings.TrimPrefix(strings.TrimSpace(p), "./")
	for _, pre := range protectedPrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}

// runGuard reads repository-relative paths (one per line, from -paths or
// stdin) and fails if any is a design or art path.
func runGuard(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("guard", flag.ContinueOnError)
	fs.SetOutput(out)
	pathsFile := fs.String("paths", "-", "file with one path per line; - for stdin")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	paths, err := readLines(*pathsFile)
	if err != nil {
		fmt.Fprintf(out, "guard: %v\n", err)
		return exitUsage
	}
	var bad []string
	for _, p := range paths {
		if isProtectedPath(p) {
			bad = append(bad, "design-or-art path must not be committed: "+p)
		}
	}
	return report(out, "guard", bad)
}

const (
	credentialKey   = `(?P<key>[a-z0-9_.-]*(password|passwd|secret|token|api_?key)[a-z0-9_.-]*)`
	credentialValue = `[A-Za-z0-9_+/=.\-]{8,}`
)

var (
	privateIPv4 = regexp.MustCompile(`\b(10\.\d{1,3}\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3}|172\.(1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3})\b`)
	// A credential-like key assigned a literal. Quoted values in any syntax
	// ("key": "value", key = 'value'); unquoted values only in env style
	// (KEY=value, no spaces) or YAML style (key: value), so code such as
	// `tokenizer = newTokenizer` or `"secrets": runSecrets,` is not flagged.
	credentialQuoted  = regexp.MustCompile(`(?i)` + credentialKey + `"?\s*[:=]\s*["']` + credentialValue + `["']\s*,?\s*$`)
	credentialEnvYAML = regexp.MustCompile(`(?i)^\s*(export\s+)?` + credentialKey + `(=|:\s+)` + credentialValue + `\s*$`)
	knownTokens       = regexp.MustCompile(`-----BEGIN ([A-Z]+ )?PRIVATE KEY-----|\bgh[pousr]_[A-Za-z0-9]{36}\b|\bAKIA[0-9A-Z]{16}\b|\bsk-[A-Za-z0-9]{32,}\b`)
)

// scanLine returns the kinds of secret the line seems to contain. Values are
// never echoed back, so a report cannot leak what it found.
func scanLine(line string) []string {
	var kinds []string
	if privateIPv4.MatchString(line) {
		kinds = append(kinds, "private network address")
	}
	if credentialLiteral(line) {
		kinds = append(kinds, "credential assigned a literal value")
	}
	if knownTokens.MatchString(line) {
		kinds = append(kinds, "private key or access token")
	}
	return kinds
}

// referenceSuffixes mark fields that name things rather than hold secrets
// (token_id, a secret_key localization key, …).
var referenceSuffixes = []string{"_id", "_ids", "_ref", "_key", "_tier", "_count", "_rule"}

// credentialLiteral reports a credential-like key assigned a literal value,
// skipping keys that are references by name.
func credentialLiteral(line string) bool {
	for _, re := range []*regexp.Regexp{credentialQuoted, credentialEnvYAML} {
		m := re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := strings.ToLower(m[re.SubexpIndex("key")])
		named := false
		for _, suf := range referenceSuffixes {
			if strings.HasSuffix(key, suf) {
				named = true
			}
		}
		if !named {
			return true
		}
	}
	return false
}

// runSecrets scans the listed files (one path per line, from -files or stdin)
// and fails on anything that looks like an internal address, password or
// token (AGENTS.md §9; NFR-SEC-005). Binary files are skipped.
func runSecrets(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("secrets", flag.ContinueOnError)
	fs.SetOutput(out)
	filesList := fs.String("files", "-", "file with one path per line; - for stdin")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	files, err := readLines(*filesList)
	if err != nil {
		fmt.Fprintf(out, "secrets: %v\n", err)
		return exitUsage
	}
	var found []string
	for _, f := range files {
		fs, err := scanFile(f)
		if err != nil {
			fmt.Fprintf(out, "secrets: %v\n", err)
			return exitUsage
		}
		found = append(found, fs...)
	}
	return report(out, "secrets", found)
}

func scanFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // deleted in the change being checked
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, nil // binary
	}
	var found []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		for _, kind := range scanLine(sc.Text()) {
			found = append(found, fmt.Sprintf("%s:%d: %s", path, n, kind))
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", path, err)
	}
	return found, nil
}

func readLines(file string) ([]string, error) {
	var r io.Reader = os.Stdin
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", file, err)
		}
		defer f.Close()
		r = f
	}
	var lines []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			lines = append(lines, l)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read list: %w", err)
	}
	return lines, nil
}
