// Package yamlx parses configuration YAML under the restrictions of
// data/README.md §3: UTF-8 without BOM, one document, no anchors, aliases,
// merge keys or explicit tags, no duplicate keys, string keys only, decimal
// integers and plain decimals only.
//
// Values come back as map[string]any, []any, string, bool, nil, int64 and
// Decimal. Decimal keeps the literal text (normalized), so hashing and the
// `_m` millimetre conversion never go through float64.
package yamlx

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// Decimal is a plain decimal literal in normal form: no exponent, no
// trailing zeros in the fraction, no trailing point ("12.50" -> "12.5",
// "3.0" -> "3").
type Decimal string

var (
	intLiteral     = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
	decimalLiteral = regexp.MustCompile(`^-?(0|[1-9][0-9]*)\.[0-9]+$`)
)

// Parse decodes one restricted YAML document. An empty document yields nil.
func Parse(src []byte) (any, error) {
	if bytes.HasPrefix(src, []byte("\xEF\xBB\xBF")) {
		return nil, fmt.Errorf("yaml: byte order mark not allowed")
	}
	file, err := parser.ParseBytes(src, 0)
	if err != nil {
		return nil, fmt.Errorf("yaml: %w", err)
	}
	if len(file.Docs) > 1 {
		return nil, fmt.Errorf("yaml: %d documents, want one", len(file.Docs))
	}
	if len(file.Docs) == 0 || file.Docs[0].Body == nil {
		return nil, nil
	}
	return convert(file.Docs[0].Body)
}

func convert(n ast.Node) (any, error) {
	switch v := n.(type) {
	case *ast.MappingNode:
		return convertPairs(v.Values)
	case *ast.MappingValueNode:
		return convertPairs([]*ast.MappingValueNode{v})
	case *ast.SequenceNode:
		out := make([]any, 0, len(v.Values))
		for _, item := range v.Values {
			x, err := convert(item)
			if err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, nil
	case *ast.StringNode:
		return v.Value, nil
	case *ast.LiteralNode:
		return v.Value.Value, nil
	case *ast.BoolNode:
		return v.Value, nil
	case *ast.NullNode:
		return nil, nil
	case *ast.IntegerNode:
		return convertInt(v)
	case *ast.FloatNode:
		return convertFloat(v)
	case *ast.AnchorNode:
		return nil, errAt(n, "anchors are not allowed")
	case *ast.AliasNode:
		return nil, errAt(n, "aliases are not allowed")
	case *ast.TagNode:
		return nil, errAt(n, "explicit tags are not allowed")
	case *ast.MergeKeyNode:
		return nil, errAt(n, "merge keys are not allowed")
	default:
		return nil, errAt(n, fmt.Sprintf("unsupported YAML node %s", n.Type()))
	}
}

func convertPairs(pairs []*ast.MappingValueNode) (map[string]any, error) {
	out := make(map[string]any, len(pairs))
	for _, p := range pairs {
		if _, merge := p.Key.(*ast.MergeKeyNode); merge {
			return nil, errAt(p.Key, "merge keys are not allowed")
		}
		key, ok := p.Key.(*ast.StringNode)
		if !ok {
			return nil, errAt(p.Key, "mapping keys must be strings")
		}
		if _, dup := out[key.Value]; dup {
			return nil, errAt(p.Key, fmt.Sprintf("duplicate key %q", key.Value))
		}
		val, err := convert(p.Value)
		if err != nil {
			return nil, err
		}
		out[key.Value] = val
	}
	return out, nil
}

func convertInt(n *ast.IntegerNode) (any, error) {
	text := n.Token.Value
	if !intLiteral.MatchString(text) {
		return nil, errAt(n, fmt.Sprintf("integer %q must be plain decimal", text))
	}
	i, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil, errAt(n, fmt.Sprintf("integer %q out of int64 range", text))
	}
	return i, nil
}

func convertFloat(n *ast.FloatNode) (any, error) {
	text := n.Token.Value
	if !decimalLiteral.MatchString(text) {
		return nil, errAt(n, fmt.Sprintf("number %q must be a plain decimal like 12.5", text))
	}
	return NormalizeDecimal(text), nil
}

// NormalizeDecimal strips trailing fraction zeros and a trailing point.
func NormalizeDecimal(text string) Decimal {
	if strings.Contains(text, ".") {
		text = strings.TrimRight(text, "0")
		text = strings.TrimSuffix(text, ".")
	}
	if text == "-0" {
		text = "0"
	}
	return Decimal(text)
}

func errAt(n ast.Node, msg string) error {
	if tk := n.GetToken(); tk != nil && tk.Position != nil {
		return fmt.Errorf("yaml: line %d: %s", tk.Position.Line, msg)
	}
	return fmt.Errorf("yaml: %s", msg)
}
