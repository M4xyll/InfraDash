package seed

import "fmt"

// Size selects how much data the plan contains.
type Size string

const (
	SizeSmall  Size = "small"  // a handful of hosts, quick to seed
	SizeMedium Size = "medium" // the reference demo (docs/demo.md)
	SizeLarge  Size = "large"  // medium plus generated hypervisors
)

// ParseSize validates a --size value.
func ParseSize(s string) (Size, error) {
	switch Size(s) {
	case SizeSmall, SizeMedium, SizeLarge:
		return Size(s), nil
	}
	return "", fmt.Errorf("unknown size %q (want small, medium or large)", s)
}

// includes reports whether catalog entries tagged min belong to size s.
func (s Size) includes(min Size) bool {
	return s.rank() >= min.rank()
}

func (s Size) rank() int {
	switch s {
	case SizeSmall:
		return 0
	case SizeMedium:
		return 1
	default:
		return 2
	}
}
