package ddos

import (
	"errors"
	"strconv"
	"strings"
)

// pathStep is one step of a dot path: an object key, or an array index
// written "[n]". A numeric key also indexes arrays ("items.0.ip").
type pathStep struct {
	key   string
	index int
	isIdx bool
}

// dotPath is a compiled JSON path such as "data.attacks", "result[0].items"
// or "a.b.2.c". The empty path designates the document itself.
type dotPath []pathStep

const (
	maxPathLen   = 256
	maxPathSteps = 32
)

var errPathSyntax = errors.New("invalid path syntax")

// parseDotPath compiles a path. Keys cannot contain '.', '[' or ']'.
func parseDotPath(s string) (dotPath, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return dotPath{}, nil
	}
	if len(s) > maxPathLen {
		return nil, errPathSyntax
	}
	var steps dotPath
	for _, seg := range strings.Split(s, ".") {
		key, rest, _ := strings.Cut(seg, "[")
		if key == "" && rest == "" {
			return nil, errPathSyntax // empty segment ("a..b", trailing dot)
		}
		if strings.ContainsAny(key, "]") {
			return nil, errPathSyntax
		}
		if key != "" {
			steps = append(steps, pathStep{key: key})
		}
		if !strings.Contains(seg, "[") {
			continue
		}
		// Bracket indices: "[0]", "[0][1]".
		idx := seg[len(key):]
		for idx != "" {
			if idx[0] != '[' {
				return nil, errPathSyntax
			}
			end := strings.IndexByte(idx, ']')
			if end < 2 {
				return nil, errPathSyntax
			}
			n, err := strconv.Atoi(idx[1:end])
			if err != nil || n < 0 {
				return nil, errPathSyntax
			}
			steps = append(steps, pathStep{index: n, isIdx: true})
			idx = idx[end+1:]
		}
	}
	if len(steps) > maxPathSteps {
		return nil, errPathSyntax
	}
	return steps, nil
}

// lookup walks doc (decoded JSON: map[string]any, []any, scalars) and
// reports whether the path exists. A JSON null is reported as found=false.
func (p dotPath) lookup(doc any) (any, bool) {
	cur := doc
	for _, st := range p {
		switch v := cur.(type) {
		case map[string]any:
			if st.isIdx {
				return nil, false
			}
			next, ok := v[st.key]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			i := st.index
			if !st.isIdx {
				n, err := strconv.Atoi(st.key)
				if err != nil || n < 0 {
					return nil, false
				}
				i = n
			}
			if i >= len(v) {
				return nil, false
			}
			cur = v[i]
		default:
			return nil, false
		}
	}
	return cur, cur != nil
}
