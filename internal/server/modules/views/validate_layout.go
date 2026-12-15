package views

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Layout limits. Positions are keyed by node id ("server:<uuid>" is 43
// characters); 100 leaves room for future node types without allowing
// arbitrary blobs as keys.
const (
	layoutNameMax        = 128
	layoutMaxPositions   = 10_000
	layoutPositionKeyMax = 100
	layoutOptionsMax     = 16 << 10
	layoutZoomMax        = 100
	// layoutBodyMax exceeds the default 1 MiB request limit: 10 000 positions
	// with maximal keys need about 1.4 MB.
	layoutBodyMax = 2 << 20
)

// validate checks a create/replace body and returns the normalised input.
func (in *layoutRequest) validate() (layoutInput, error) {
	v := httpx.NewValidator()
	var out layoutInput

	if in.Name == nil {
		v.Add("name", "is required")
	} else {
		out.Name = strings.TrimSpace(*in.Name)
		v.Required("name", out.Name)
		v.MaxLen("name", out.Name, layoutNameMax)
		v.NoControlChars("name", out.Name, false)
	}
	out.IsDefault = in.IsDefault != nil && *in.IsDefault

	if positions, err := validatePositions(in.Positions); err != "" {
		v.Add("positions", err)
	} else {
		out.Positions, out.PositionCount = positions, len(in.Positions)
	}

	if vp, err := validateViewport(in.Viewport); err != "" {
		v.Add("viewport", err)
	} else {
		out.Viewport = vp
	}

	if opts, err := validateOptions(in.Options); err != "" {
		v.Add("options", err)
	} else {
		out.Options = opts
	}

	if err := v.Err(); err != nil {
		return layoutInput{}, err
	}
	return out, nil
}

// validatePositions returns the canonical JSON of the positions map, or a
// validation message.
func validatePositions(positions map[string]positionInput) ([]byte, string) {
	if positions == nil {
		return nil, "is required"
	}
	if len(positions) > layoutMaxPositions {
		return nil, fmt.Sprintf("must contain at most %d entries", layoutMaxPositions)
	}
	clean := make(map[string]Position, len(positions))
	for key, p := range positions {
		if key == "" || utf8.RuneCountInString(key) > layoutPositionKeyMax || hasControlChars(key) {
			return nil, fmt.Sprintf("keys must be 1-%d printable characters", layoutPositionKeyMax)
		}
		if p.X == nil || p.Y == nil || !isFinite(*p.X) || !isFinite(*p.Y) {
			return nil, "every entry must be an object with finite numbers x and y"
		}
		clean[key] = Position{X: *p.X, Y: *p.Y}
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return nil, "contains invalid values"
	}
	return raw, ""
}

func validateViewport(vp *viewportInput) (Viewport, string) {
	if vp == nil {
		return Viewport{}, "is required"
	}
	if vp.X == nil || vp.Y == nil || vp.Zoom == nil {
		return Viewport{}, "must contain x, y and zoom"
	}
	if !isFinite(*vp.X) || !isFinite(*vp.Y) {
		return Viewport{}, "x and y must be finite numbers"
	}
	if !isFinite(*vp.Zoom) || *vp.Zoom <= 0 || *vp.Zoom > layoutZoomMax {
		return Viewport{}, fmt.Sprintf("zoom must be greater than 0 and at most %d", layoutZoomMax)
	}
	return Viewport{X: *vp.X, Y: *vp.Y, Zoom: *vp.Zoom}, ""
}

// validateOptions accepts a missing/null value (stored as {}) or a JSON
// object of at most layoutOptionsMax bytes once compacted.
func validateOptions(raw json.RawMessage) ([]byte, string) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []byte("{}"), ""
	}
	if trimmed[0] != '{' {
		return nil, "must be a JSON object"
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return nil, "must be a JSON object"
	}
	if buf.Len() > layoutOptionsMax {
		return nil, fmt.Sprintf("must be at most %d bytes", layoutOptionsMax)
	}
	// PostgreSQL jsonb cannot store U+0000; refuse it here rather than fail
	// with a 500 on insert (a literal "\\u0000" is refused too, harmlessly).
	if bytes.Contains(buf.Bytes(), []byte(`\u0000`)) {
		return nil, "must not contain NUL characters"
	}
	return buf.Bytes(), ""
}

func isFinite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

func hasControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
