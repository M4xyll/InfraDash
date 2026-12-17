package energy

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// Limits of a tariff.
const (
	maxPricePerKWh = 1000
	priceDecimals  = 6
	dateLayout     = "2006-01-02"
)

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// tariffRequest is the body of POST and PATCH /energy/tariffs. location_id
// is only accepted on creation (null or absent = default tariff).
type tariffRequest struct {
	LocationID    nullable[string] `json:"location_id"`
	Currency      *string          `json:"currency"`
	PricePerKWh   *float64         `json:"price_per_kwh"`
	EffectiveFrom *string          `json:"effective_from"`
	Notes         *string          `json:"notes"`
}

// tariffRow is a tariff as stored.
type tariffRow struct {
	ID            string
	LocationID    *string
	Currency      string
	PricePerKWh   float64
	EffectiveFrom time.Time // UTC midnight
	Notes         string
}

// apply copies the provided fields of in onto t and validates the result.
func (in *tariffRequest) apply(v *httpx.Validator, t *tariffRow) {
	if in.Currency != nil {
		t.Currency = strings.ToUpper(strings.TrimSpace(*in.Currency))
	}
	if in.PricePerKWh != nil {
		t.PricePerKWh = *in.PricePerKWh
	}
	if in.EffectiveFrom != nil {
		d, err := time.Parse(dateLayout, strings.TrimSpace(*in.EffectiveFrom))
		if err != nil {
			v.Add("effective_from", "must be a date (YYYY-MM-DD)")
		} else {
			t.EffectiveFrom = d
		}
	}
	if in.Notes != nil {
		t.Notes = strings.TrimSpace(*in.Notes)
	}
	if !currencyRe.MatchString(t.Currency) {
		v.Add("currency", "must be a three-letter ISO 4217 code such as EUR or USD")
	}
	if math.IsNaN(t.PricePerKWh) || t.PricePerKWh < 0 || t.PricePerKWh > maxPricePerKWh {
		v.Add("price_per_kwh", fmt.Sprintf("must be between 0 and %d", maxPricePerKWh))
	} else if round(t.PricePerKWh, priceDecimals) != t.PricePerKWh {
		v.Add("price_per_kwh", fmt.Sprintf("must have at most %d decimals", priceDecimals))
	}
	if t.EffectiveFrom.IsZero() && v.Valid() {
		v.Add("effective_from", "is required")
	}
	if !t.EffectiveFrom.IsZero() && t.EffectiveFrom.Year() < 2000 {
		v.Add("effective_from", "must be in year 2000 or later")
	}
	v.MaxLen("notes", t.Notes, maxNotesLen)
}
