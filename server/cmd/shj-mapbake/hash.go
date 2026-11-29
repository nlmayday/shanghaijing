package main

import (
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

func parseYAML(src []byte) (any, error) { return yamlx.Parse(src) }

// contentHash reads content_hash back from a bake product for the log line.
func contentHash(bake []byte) string {
	doc, err := yamlx.Parse(bake)
	if err != nil {
		return "?"
	}
	root, _ := doc.(map[string]any)
	h, _ := root["content_hash"].(string)
	return h
}
