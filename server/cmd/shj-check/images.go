package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// imageExts are the image formats that never enter git unless allow-listed:
// generated images (art, screenshots, packs) live outside the repository and
// .gitignore alone is not trusted to keep them out (user, 2026-12-16).
var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".psd": true}

func isImagePath(p string) bool {
	return imageExts[strings.ToLower(filepath.Ext(strings.TrimSpace(p)))]
}

// runImages reads repository-relative paths (one per line, from -files) and
// fails on any image not named in the -allow list (one path per line; blank
// lines and lines starting with # are ignored). The allow list is required.
func runImages(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("images", flag.ContinueOnError)
	fs.SetOutput(out)
	filesList := fs.String("files", "-", "file with one path per line; - for stdin")
	allowList := fs.String("allow", "", "allow-list file: image paths that may be committed")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *allowList == "" {
		fmt.Fprintln(out, "images: -allow is required")
		return exitUsage
	}
	allowed, err := readLines(*allowList)
	if err != nil {
		fmt.Fprintf(out, "images: %v\n", err)
		return exitUsage
	}
	ok := map[string]bool{}
	for _, l := range allowed {
		if !strings.HasPrefix(l, "#") {
			ok[strings.TrimPrefix(l, "./")] = true
		}
	}
	paths, err := readLines(*filesList)
	if err != nil {
		fmt.Fprintf(out, "images: %v\n", err)
		return exitUsage
	}
	var bad []string
	for _, p := range paths {
		p = strings.TrimPrefix(p, "./")
		if isImagePath(p) && !ok[p] {
			bad = append(bad, "image must not be committed (not in tools/checks/image_allowlist.txt): "+p)
		}
	}
	return report(out, "images", bad)
}
