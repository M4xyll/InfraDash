package storage

import (
	"encoding/json"
	"testing"
)

func TestFreeBytes(t *testing.T) {
	cases := []struct{ total, used, want int64 }{
		{100, 40, 60},
		{100, 100, 0},
		{100, 150, 0}, // over-full thin pool: never negative
		{0, 0, 0},
		{0, 10, 0},
	}
	for _, c := range cases {
		if got := freeBytes(c.total, c.used); got != c.want {
			t.Errorf("freeBytes(%d, %d) = %d, want %d", c.total, c.used, got, c.want)
		}
	}
}

func TestPercentOf(t *testing.T) {
	cases := []struct {
		part, total int64
		want        float64
	}{
		{50, 100, 50},
		{1, 3, 33.33},
		{2, 3, 66.67},
		{0, 100, 0},
		{10, 0, 0},   // unknown size
		{-5, 100, 0}, // defensive
		{300, 100, 300},
		{1, 1 << 50, 0},
	}
	for _, c := range cases {
		if got := percentOf(c.part, c.total); got != c.want {
			t.Errorf("percentOf(%d, %d) = %v, want %v", c.part, c.total, got, c.want)
		}
	}
}

func TestPoolFillComputed(t *testing.T) {
	p := Pool{TotalBytes: 1000, UsedBytes: 250, AllocatedBytes: 1500}
	p.fillComputed()
	if p.FreeBytes != 750 || p.UsagePct != 25 || p.OvercommitPct != 150 {
		t.Fatalf("computed %+v", p)
	}
	tg := Target{TotalBytes: 400, UsedBytes: 500}
	tg.fillComputed()
	if tg.FreeBytes != 0 || tg.UsagePct != 125 {
		t.Fatalf("target computed %+v", tg)
	}
}

func TestNullableDecoding(t *testing.T) {
	var in updatePoolRequest
	if err := json.Unmarshal([]byte(`{"asset_id": null, "notes": "x"}`), &in); err != nil {
		t.Fatal(err)
	}
	if !in.AssetID.Set || in.AssetID.Value != nil {
		t.Fatalf("explicit null: %+v", in.AssetID)
	}
	if in.LocationID.Set {
		t.Fatalf("absent key must not be set: %+v", in.LocationID)
	}
	cur := "a"
	if got := in.LocationID.apply(&cur); got == nil || *got != "a" {
		t.Fatalf("absent keeps current, got %v", got)
	}
	if got := in.AssetID.apply(&cur); got != nil {
		t.Fatalf("null clears, got %v", *got)
	}
	var in2 updatePoolRequest
	if err := json.Unmarshal([]byte(`{"location_id": "b"}`), &in2); err != nil {
		t.Fatal(err)
	}
	if got := in2.LocationID.apply(&cur); got == nil || *got != "b" {
		t.Fatalf("value replaces, got %v", got)
	}
}
