package views

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func decodeLayoutRequest(t *testing.T, body string) *layoutRequest {
	t.Helper()
	var in layoutRequest
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return &in
}

func validationFields(t *testing.T, err error) map[string]string {
	t.Helper()
	apiErr, ok := httpx.AsError(err)
	if !ok || apiErr.Status != 422 {
		t.Fatalf("want a 422 validation error, got %v", err)
	}
	return apiErr.Details
}

func TestLayoutValidateOK(t *testing.T) {
	in := decodeLayoutRequest(t, `{"name":"  Main  ","is_default":true,
		"positions":{"server:b":{"x":1.5,"y":-2},"internet":{"x":0,"y":0}},
		"viewport":{"x":10,"y":20,"zoom":0.75},"options":{ "direction" : "DOWN" }}`)
	out, err := in.validate()
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "Main" || !out.IsDefault || out.PositionCount != 2 || out.Viewport.Zoom != 0.75 {
		t.Fatalf("unexpected %+v", out)
	}
	if string(out.Positions) != `{"internet":{"x":0,"y":0},"server:b":{"x":1.5,"y":-2}}` {
		t.Fatalf("positions %s", out.Positions)
	}
	if string(out.Options) != `{"direction":"DOWN"}` {
		t.Fatalf("options %s", out.Options)
	}
}

func TestLayoutValidateDefaults(t *testing.T) {
	for _, opts := range []string{``, `,"options":null`} {
		in := decodeLayoutRequest(t, `{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":1}`+opts+`}`)
		out, err := in.validate()
		if err != nil {
			t.Fatal(err)
		}
		if out.IsDefault || string(out.Options) != "{}" || string(out.Positions) != "{}" {
			t.Fatalf("defaults %+v", out)
		}
	}
}

func TestLayoutValidateErrors(t *testing.T) {
	longKey := strings.Repeat("k", layoutPositionKeyMax+1)
	bigOptions := `{"blob":"` + strings.Repeat("a", layoutOptionsMax) + `"}`
	cases := map[string]struct {
		body  string
		field string
	}{
		"missing name":       {`{"positions":{},"viewport":{"x":0,"y":0,"zoom":1}}`, "name"},
		"blank name":         {`{"name":"  ","positions":{},"viewport":{"x":0,"y":0,"zoom":1}}`, "name"},
		"long name":          {`{"name":"` + strings.Repeat("n", 129) + `","positions":{},"viewport":{"x":0,"y":0,"zoom":1}}`, "name"},
		"control char name":  {`{"name":"a\u0007b","positions":{},"viewport":{"x":0,"y":0,"zoom":1}}`, "name"},
		"missing positions":  {`{"name":"x","viewport":{"x":0,"y":0,"zoom":1}}`, "positions"},
		"null positions":     {`{"name":"x","positions":null,"viewport":{"x":0,"y":0,"zoom":1}}`, "positions"},
		"position without y": {`{"name":"x","positions":{"a":{"x":1}},"viewport":{"x":0,"y":0,"zoom":1}}`, "positions"},
		"empty key":          {`{"name":"x","positions":{"":{"x":1,"y":1}},"viewport":{"x":0,"y":0,"zoom":1}}`, "positions"},
		"long key":           {`{"name":"x","positions":{"` + longKey + `":{"x":1,"y":1}},"viewport":{"x":0,"y":0,"zoom":1}}`, "positions"},
		"missing viewport":   {`{"name":"x","positions":{}}`, "viewport"},
		"partial viewport":   {`{"name":"x","positions":{},"viewport":{"x":0,"y":0}}`, "viewport"},
		"zero zoom":          {`{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":0}}`, "viewport"},
		"huge zoom":          {`{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":1000}}`, "viewport"},
		"array options":      {`{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":1},"options":[1]}`, "options"},
		"string options":     {`{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":1},"options":"x"}`, "options"},
		"options with NUL":   {`{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":1},"options":{"a":"\u0000"}}`, "options"},
		"options too large":  {`{"name":"x","positions":{},"viewport":{"x":0,"y":0,"zoom":1},"options":` + bigOptions + `}`, "options"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := decodeLayoutRequest(t, tc.body).validate()
			if fields := validationFields(t, err); fields[tc.field] == "" {
				t.Fatalf("want an error on %q, got %v", tc.field, fields)
			}
		})
	}
}

func TestLayoutValidateMaxPositions(t *testing.T) {
	build := func(n int) *layoutRequest {
		in := &layoutRequest{Name: ptr("big"), Viewport: &viewportInput{X: ptr(0.0), Y: ptr(0.0), Zoom: ptr(1.0)},
			Positions: make(map[string]positionInput, n)}
		for i := range n {
			in.Positions[fmt.Sprintf("server:%d", i)] = positionInput{X: ptr(float64(i)), Y: ptr(1.0)}
		}
		return in
	}
	if out, err := build(layoutMaxPositions).validate(); err != nil || out.PositionCount != layoutMaxPositions {
		t.Fatalf("10 000 positions must be accepted: %v", err)
	}
	if _, err := build(layoutMaxPositions + 1).validate(); validationFields(t, err)["positions"] == "" {
		t.Fatal("10 001 positions must be rejected")
	}
}
