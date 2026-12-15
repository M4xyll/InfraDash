package inventory

import "encoding/json"

// nullable is a PATCH field that distinguishes "absent" (Set=false, keep the
// current value) from an explicit JSON null (Set=true, Value=nil, clear it)
// and from a value (Set=true, Value non-nil). encoding/json calls
// UnmarshalJSON for null literals on non-pointer fields, and never for absent
// keys, which is exactly the distinction needed.
type nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON implements json.Unmarshaler.
func (n *nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if string(b) == "null" {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

// apply returns the patched value: cur when absent, else the new value.
func (n nullable[T]) apply(cur *T) *T {
	if !n.Set {
		return cur
	}
	return n.Value
}
