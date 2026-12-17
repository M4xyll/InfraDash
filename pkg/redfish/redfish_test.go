package redfish

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeBMC serves canned Redfish resources and counts requests per path.
type fakeBMC struct {
	resources map[string]string
	hits      map[string]*atomic.Int32
}

func newFakeBMC(resources map[string]string) (*httptest.Server, *fakeBMC) {
	f := &fakeBMC{resources: resources, hits: map[string]*atomic.Int32{}}
	for p := range resources {
		f.hits[p] = &atomic.Int32{}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "root" || pass != "calvin" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, found := f.resources[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		f.hits[r.URL.Path].Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	return srv, f
}

func newClient(t *testing.T, srv *httptest.Server, mutate func(*Config)) *Client {
	t.Helper()
	cfg := Config{BaseURL: srv.URL, Username: "root", Password: "calvin", HTTPClient: srv.Client()}
	if mutate != nil {
		mutate(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const chassisCollection = `{"Members":[{"@odata.id":"/redfish/v1/Chassis/Enclosure"},{"@odata.id":"/redfish/v1/Chassis/System.Embedded.1"}]}`

func TestLegacyPowerResource(t *testing.T) {
	srv, f := newFakeBMC(map[string]string{
		"/redfish/v1/Chassis": chassisCollection,
		// The enclosure has no power data: the walk goes on.
		"/redfish/v1/Chassis/Enclosure":               `{"Id":"Enclosure"}`,
		"/redfish/v1/Chassis/System.Embedded.1":       `{"Power":{"@odata.id":"/redfish/v1/Chassis/System.Embedded.1/Power"}}`,
		"/redfish/v1/Chassis/System.Embedded.1/Power": `{"PowerControl":[{"PowerConsumedWatts":null},{"PowerConsumedWatts":231},{"PowerConsumedWatts":40}]}`,
	})
	defer srv.Close()
	c := newClient(t, srv, nil)

	r, err := c.ReadPower(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Watts != 231 || r.Source != "Power" || r.Chassis != "/redfish/v1/Chassis/System.Embedded.1" {
		t.Fatalf("unexpected reading %+v", r)
	}
	// The second read goes straight to the cached resource.
	if _, err := c.ReadPower(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := f.hits["/redfish/v1/Chassis"].Load(); n != 1 {
		t.Fatalf("chassis collection fetched %d times, want 1", n)
	}
	if n := f.hits["/redfish/v1/Chassis/System.Embedded.1/Power"].Load(); n != 2 {
		t.Fatalf("power resource fetched %d times, want 2", n)
	}
}

func TestEnvironmentMetricsPreferred(t *testing.T) {
	srv, _ := newFakeBMC(map[string]string{
		"/redfish/v1/Chassis":                      `{"Members":[{"@odata.id":"/redfish/v1/Chassis/1"}]}`,
		"/redfish/v1/Chassis/1":                    `{"Power":{"@odata.id":"/redfish/v1/Chassis/1/Power"},"EnvironmentMetrics":{"@odata.id":"/redfish/v1/Chassis/1/EnvironmentMetrics"}}`,
		"/redfish/v1/Chassis/1/EnvironmentMetrics": `{"PowerWatts":{"Reading":118.5}}`,
		"/redfish/v1/Chassis/1/Power":              `{"PowerControl":[{"PowerConsumedWatts":999}]}`,
	})
	defer srv.Close()
	r, err := newClient(t, srv, nil).ReadPower(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Watts != 118.5 || r.Source != "EnvironmentMetrics" {
		t.Fatalf("unexpected reading %+v", r)
	}
}

func TestEnvironmentMetricsWithoutReadingFallsBack(t *testing.T) {
	srv, _ := newFakeBMC(map[string]string{
		"/redfish/v1/Chassis":                      `{"Members":[{"@odata.id":"/redfish/v1/Chassis/1"}]}`,
		"/redfish/v1/Chassis/1":                    `{"Power":{"@odata.id":"/redfish/v1/Chassis/1/Power"},"EnvironmentMetrics":{"@odata.id":"/redfish/v1/Chassis/1/EnvironmentMetrics"}}`,
		"/redfish/v1/Chassis/1/EnvironmentMetrics": `{"TemperatureCelsius":{"Reading":30}}`,
		"/redfish/v1/Chassis/1/Power":              `{"PowerControl":[{"PowerConsumedWatts":77}]}`,
	})
	defer srv.Close()
	r, err := newClient(t, srv, nil).ReadPower(context.Background())
	if err != nil || r.Watts != 77 {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestChassisID(t *testing.T) {
	srv, _ := newFakeBMC(map[string]string{
		"/redfish/v1/Chassis":                         chassisCollection,
		"/redfish/v1/Chassis/Enclosure":               `{"Power":{"@odata.id":"/redfish/v1/Chassis/Enclosure/Power"}}`,
		"/redfish/v1/Chassis/Enclosure/Power":         `{"PowerControl":[{"PowerConsumedWatts":1500}]}`,
		"/redfish/v1/Chassis/System.Embedded.1":       `{"Power":{"@odata.id":"/redfish/v1/Chassis/System.Embedded.1/Power"}}`,
		"/redfish/v1/Chassis/System.Embedded.1/Power": `{"PowerControl":[{"PowerConsumedWatts":231}]}`,
	})
	defer srv.Close()
	r, err := newClient(t, srv, func(c *Config) { c.ChassisID = "System.Embedded.1" }).ReadPower(context.Background())
	if err != nil || r.Watts != 231 {
		t.Fatalf("got %+v, %v", r, err)
	}
	_, err = newClient(t, srv, func(c *Config) { c.ChassisID = "Nope" }).ReadPower(context.Background())
	if err == nil || !strings.Contains(err.Error(), `chassis "Nope" not found`) {
		t.Fatalf("unknown chassis: %v", err)
	}
}

func TestErrors(t *testing.T) {
	srv, _ := newFakeBMC(map[string]string{
		"/redfish/v1/Chassis":   `{"Members":[{"@odata.id":"/redfish/v1/Chassis/1"}]}`,
		"/redfish/v1/Chassis/1": `{"Id":"1"}`,
	})
	defer srv.Close()

	_, err := newClient(t, srv, func(c *Config) { c.Password = "wrong" }).ReadPower(context.Background())
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("wrong password: %v", err)
	}
	if strings.Contains(err.Error(), "wrong") {
		t.Fatal("the error must not echo the password")
	}

	_, err = newClient(t, srv, nil).ReadPower(context.Background())
	if !errors.Is(err, ErrNoReading) {
		t.Fatalf("no power data: %v", err)
	}
}

func TestForeignPathsRefused(t *testing.T) {
	srv, _ := newFakeBMC(map[string]string{
		"/redfish/v1/Chassis": `{"Members":[{"@odata.id":"https://evil.example/x"}]}`,
	})
	defer srv.Close()
	_, err := newClient(t, srv, nil).ReadPower(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unexpected resource path") {
		t.Fatalf("got %v", err)
	}
}

func TestNewValidation(t *testing.T) {
	bad := []string{"", "ftp://bmc", "https://", "https://user:pw@bmc", "https://bmc/redfish/v1", "https://bmc?x=1", "bmc.example"}
	for _, u := range bad {
		if _, err := New(Config{BaseURL: u, HTTPClient: http.DefaultClient}); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	for _, u := range []string{"https://10.0.0.5", "https://bmc.example:8443/", "http://[fd00::5]"} {
		if _, err := New(Config{BaseURL: u, HTTPClient: http.DefaultClient}); err != nil {
			t.Errorf("%q refused: %v", u, err)
		}
	}
	if _, err := New(Config{BaseURL: "https://bmc"}); err == nil {
		t.Error("missing HTTP client accepted")
	}
}
