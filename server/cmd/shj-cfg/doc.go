package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// metaKeys are left out of the reference tables except id and status.
var metaKeys = map[string]bool{"schema_version": true, "content_version": true, "display_name_key": true, "owner_role": true,
	"effective_at": true, "expires_at": true, "environment_scope": true, "server_scope": true, "tags": true, "change_id": true}

func (a app) runDoc(args []string) int {
	var c common
	fs := a.flags("doc", &c)
	outPath := fs.String("out", "", "write the reference to this file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	_, snap, issues, err := a.build(c)
	if err != nil {
		fmt.Fprintf(a.out, "shj-cfg doc: %v\n", err)
		return exitUsage
	}
	var b strings.Builder
	writeDoc(&b, snap, len(issues))
	if *outPath == "" {
		io.WriteString(a.out, b.String())
		return exitOK
	}
	if err := os.WriteFile(*outPath, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintf(a.out, "shj-cfg doc: %v\n", err)
		return exitUsage
	}
	fmt.Fprintf(a.out, "wrote %s\n", *outPath)
	return exitOK
}

// writeDoc renders the snapshot as Markdown reference tables for checking
// against the design documents (06_data/04§17 “生成参考文档”).
func writeDoc(b *strings.Builder, snap *gamedata.Snapshot, problems int) {
	id := snap.Identity()
	fmt.Fprintf(b, "# 配置参考表\n\n- config_version: %s\n- config_hash: %s\n- effective_at: %s\n- 草稿对象: %d\n",
		id.ConfigVersion, id.ConfigHash, id.EffectiveAt, snap.DraftCount())
	if problems > 0 {
		fmt.Fprintf(b, "- 注意：有 %d 个 Schema 问题，先运行 shj-cfg check\n", problems)
	}
	for _, t := range snap.Tables() {
		fmt.Fprintf(b, "\n## %s\n\n文件：%s；表哈希：%s\n\n", t, strings.Join(snap.TableFiles(t), "、"), snap.TableHash(t))
		writeRows(b, snap.Rows(t))
	}
	uses := snap.ParamUses()
	for _, sid := range snap.ParamSetIDs() {
		ps, _ := snap.ParamSet(sid)
		fmt.Fprintf(b, "\n## 参数集 %s\n\n文件：%s；状态：%s；出处：%s\n\n| 参数键 | 类型 | 值 | 被引用 |\n|---|---|---|---|\n",
			sid, ps.File, ps.Status, strings.Join(ps.Sources, "、"))
		keys := make([]string, 0, len(ps.Params))
		for k := range ps.Params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := ps.Params[k]
			fmt.Fprintf(b, "| %s | %s | %s | %s |\n", k, p.Type, cell(p.Value), usedBy(uses, "param:"+sid+"/"+k))
		}
	}
}

func usedBy(uses []gamedata.ParamUse, ref string) string {
	var out []string
	for _, u := range uses {
		if u.Ref == ref {
			out = append(out, u.Table+"["+u.Row+"]"+u.Path)
		}
	}
	return strings.Join(out, "<br>")
}

func writeRows(b *strings.Builder, rows []map[string]any) {
	cols := []string{"id", "status"}
	seen := map[string]bool{"id": true, "status": true}
	var rest []string
	for _, r := range rows {
		for k := range r {
			if !seen[k] && !metaKeys[k] {
				seen[k] = true
				rest = append(rest, k)
			}
		}
	}
	sort.Strings(rest)
	cols = append(cols, rest...)
	fmt.Fprintf(b, "| %s |\n|%s\n", strings.Join(cols, " | "), strings.Repeat("---|", len(cols)))
	for _, r := range rows {
		cells := make([]string, len(cols))
		for i, c := range cols {
			cells[i] = cell(r[c])
		}
		fmt.Fprintf(b, "| %s |\n", strings.Join(cells, " | "))
	}
}

// cell renders a value compactly: strings bare, the rest as JSON.
func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.ReplaceAll(x, "|", "\\|")
	}
	bs, err := json.Marshal(jsonable(v))
	if err != nil {
		return fmt.Sprint(v)
	}
	return strings.ReplaceAll(string(bs), "|", "\\|")
}

func jsonable(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = jsonable(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jsonable(e)
		}
		return out
	case yamlx.Decimal:
		return json.Number(string(x))
	}
	return v
}
