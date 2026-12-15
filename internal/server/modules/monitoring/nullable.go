package monitoring

import (
	"bytes"
	"encoding/json"
)

// nullable distinguishes, in a PATCH body, an absent field (Set=false) from
// an explicit null (Set=true, Null=true) and from a value.
type nullable[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON is only called when the field is present in the body.
func (n *nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		n.Null = true
		return nil
	}
	return json.Unmarshal(b, &n.Value)
}

// Ptr returns nil for null, else a pointer to a copy of the value.
func (n nullable[T]) Ptr() *T {
	if n.Null {
		return nil
	}
	v := n.Value
	return &v
}
