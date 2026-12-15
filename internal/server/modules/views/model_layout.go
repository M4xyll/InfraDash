package views

import (
	"encoding/json"
	"time"
)

// Position is the saved position of one node.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Viewport is the saved camera of a topology layout.
type Viewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

// TopologyLayout is a saved arrangement of the topology graph (docs/api.md §9).
// Positions and options are passed through as stored JSON: they were
// validated on write and re-encoding 10 000 positions on every read would be
// wasted work.
type TopologyLayout struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	IsDefault bool            `json:"is_default"`
	Positions json.RawMessage `json:"positions"`
	Viewport  Viewport        `json:"viewport"`
	Options   json.RawMessage `json:"options"`
	UpdatedAt time.Time       `json:"updated_at"`
	CreatedAt time.Time       `json:"created_at"`
}

// layoutRequest is the body of POST /topology/layouts and PUT (full replace).
// Pointers distinguish missing required members from zero values.
type layoutRequest struct {
	Name      *string                  `json:"name"`
	IsDefault *bool                    `json:"is_default"`
	Positions map[string]positionInput `json:"positions"`
	Viewport  *viewportInput           `json:"viewport"`
	Options   json.RawMessage          `json:"options"`
}

type positionInput struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
}

type viewportInput struct {
	X    *float64 `json:"x"`
	Y    *float64 `json:"y"`
	Zoom *float64 `json:"zoom"`
}

// layoutInput is a validated layoutRequest, ready to be stored.
type layoutInput struct {
	Name          string
	IsDefault     bool
	Positions     []byte // JSON object {"<node id>": {"x": n, "y": n}}
	PositionCount int
	Viewport      Viewport
	Options       []byte // JSON object
}
