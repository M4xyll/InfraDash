package energy

import (
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
)

// Power source types (docs/api.md §11).
const (
	TypeRedfish = "redfish"
	TypeIPMI    = "ipmi"
	TypePDU     = "pdu"
	TypeManual  = "manual"
)

// Source statuses. The table stores pending/ok/error; "disabled" is reported
// for a source that is switched off whatever its last status.
const (
	statusPending  = "pending"
	statusOK       = "ok"
	statusError    = "error"
	statusDisabled = "disabled"
)

// Outlet is a PDU outlet feeding a server.
type Outlet struct {
	PDU    apitypes.NamedRef `json:"pdu"`
	Outlet int               `json:"outlet"`
}

// Source is the power source of a server (EnergySource).
type Source struct {
	Asset               apitypes.AssetRef `json:"asset"`
	Type                string            `json:"type"`
	Enabled             bool              `json:"enabled"`
	PollIntervalSeconds int               `json:"poll_interval_seconds"`
	Config              map[string]any    `json:"config"`
	SecretFieldsSet     []string          `json:"secret_fields_set"`
	Outlets             []Outlet          `json:"outlets"`
	Status              string            `json:"status"`
	LastError           string            `json:"last_error"`
	LastReadingAt       *time.Time        `json:"last_reading_at"`
	LastWatts           *float64          `json:"last_watts"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// PDUOutlet is a mapped outlet of a PDU and the server it feeds.
type PDUOutlet struct {
	Outlet int               `json:"outlet"`
	Asset  apitypes.AssetRef `json:"asset"`
}

// PDU is a rack PDU read over SNMP (EnergyPDU).
type PDU struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Location        *apitypes.NamedRef `json:"location"`
	Host            string             `json:"host"`
	Port            int                `json:"port"`
	SNMPVersion     string             `json:"snmp_version"`
	V3Username      string             `json:"v3_username"`
	V3AuthProtocol  string             `json:"v3_auth_protocol"`
	V3PrivProtocol  string             `json:"v3_priv_protocol"`
	Profile         string             `json:"profile"`
	OIDTemplate     string             `json:"oid_template"`
	Multiplier      float64            `json:"multiplier"`
	SecretFieldsSet []string           `json:"secret_fields_set"`
	Outlets         []PDUOutlet        `json:"outlets"`
	Notes           string             `json:"notes"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// Tariff is an electricity price (EnergyTariff).
type Tariff struct {
	ID            string             `json:"id"`
	Location      *apitypes.NamedRef `json:"location"`
	Currency      string             `json:"currency"`
	PricePerKWh   float64            `json:"price_per_kwh"`
	EffectiveFrom string             `json:"effective_from"`
	EffectiveTo   *string            `json:"effective_to"`
	Current       bool               `json:"current"`
	Notes         string             `json:"notes"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// TestResult is the answer of the test endpoints: a failed reading is a 200
// with ok=false, like integration tests.
type TestResult struct {
	OK      bool     `json:"ok"`
	Message string   `json:"message"`
	Watts   *float64 `json:"watts"`
}

// Money is an amount in a currency (major units, e.g. euros).
type Money struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

// TariffRef is the tariff in effect for a server.
type TariffRef struct {
	ID          string             `json:"id"`
	Currency    string             `json:"currency"`
	PricePerKWh float64            `json:"price_per_kwh"`
	Location    *apitypes.NamedRef `json:"location"`
}

// SourceBrief is the state of a server's source in the summary.
type SourceBrief struct {
	Type                string     `json:"type"`
	Enabled             bool       `json:"enabled"`
	Status              string     `json:"status"`
	LastError           string     `json:"last_error"`
	LastReadingAt       *time.Time `json:"last_reading_at"`
	PollIntervalSeconds int        `json:"poll_interval_seconds"`
}

// ServerEnergy is one server of the summary (EnergyServer).
type ServerEnergy struct {
	Asset           apitypes.AssetRef  `json:"asset"`
	Location        *apitypes.NamedRef `json:"location"`
	Source          *SourceBrief       `json:"source"`
	Watts           *float64           `json:"watts"`
	AvgWatts24h     *float64           `json:"avg_watts_24h"`
	MonthToDateKWh  float64            `json:"month_to_date_kwh"`
	ForecastKWh     float64            `json:"forecast_kwh"`
	LastMonthKWh    float64            `json:"last_month_kwh"`
	CoveragePct     *float64           `json:"coverage_pct"`
	Tariff          *TariffRef         `json:"tariff"`
	CostPerHour     *Money             `json:"cost_per_hour"`
	MonthToDateCost []Money            `json:"month_to_date_cost"`
	ForecastCost    []Money            `json:"forecast_cost"`
	LastMonthCost   []Money            `json:"last_month_cost"`
}

// CurrencyTotals are the summed costs in one currency.
type CurrencyTotals struct {
	Currency    string  `json:"currency"`
	CostPerHour float64 `json:"cost_per_hour"`
	MonthToDate float64 `json:"month_to_date"`
	Forecast    float64 `json:"forecast"`
	LastMonth   float64 `json:"last_month"`
}

// Summary is GET /energy/summary (EnergySummary).
type Summary struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Month       SummaryMonth     `json:"month"`
	Live        SummaryLive      `json:"live"`
	Energy      SummaryEnergy    `json:"energy"`
	Costs       []CurrencyTotals `json:"costs"`
	Servers     []ServerEnergy   `json:"servers"`
}

// SummaryMonth is the current UTC month.
type SummaryMonth struct {
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	ElapsedPct float64   `json:"elapsed_pct"`
}

// SummaryLive is the instantaneous picture.
type SummaryLive struct {
	Watts             float64 `json:"watts"`
	ServersReporting  int     `json:"servers_reporting"`
	ServersConfigured int     `json:"servers_configured"`
	Errors            int     `json:"errors"`
}

// SummaryEnergy sums the energy of every server.
type SummaryEnergy struct {
	MonthToDateKWh         float64 `json:"month_to_date_kwh"`
	ForecastKWh            float64 `json:"forecast_kwh"`
	LastMonthKWh           float64 `json:"last_month_kwh"`
	UncostedMonthToDateKWh float64 `json:"uncosted_month_to_date_kwh"`
}

// PowerPoint is one point of a power chart.
type PowerPoint struct {
	TS    time.Time `json:"ts"`
	Watts float64   `json:"watts"`
}

// PowerHistory is GET /energy/servers/{id}/history.
type PowerHistory struct {
	AssetID     string       `json:"asset_id"`
	Range       string       `json:"range"`
	StepSeconds int          `json:"step_seconds"`
	Points      []PowerPoint `json:"points"`
}

// DayEnergy is one day of GET /energy/daily.
type DayEnergy struct {
	Day   string  `json:"day"`
	KWh   float64 `json:"kwh"`
	Costs []Money `json:"costs"`
}

// Daily is GET /energy/daily.
type Daily struct {
	Month    string      `json:"month"`
	AssetID  *string     `json:"asset_id"`
	Days     []DayEnergy `json:"days"`
	TotalKWh float64     `json:"total_kwh"`
	Costs    []Money     `json:"costs"`
}
