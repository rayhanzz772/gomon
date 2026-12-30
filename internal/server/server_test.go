package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	dashboardhandler "gomon/internal/handler/dashboard"
	metricsHandler "gomon/internal/handler/metrics"
	monitorhandler "gomon/internal/handler/monitor"
	"gomon/internal/model"
)

type fakeSnapshot struct{ snap model.MetricsSnapshot }

func (f fakeSnapshot) Snapshot() model.MetricsSnapshot { return f.snap }

func testServer() http.Handler {
	ts := time.Unix(1700000000, 0).UTC()
	srv := New("test", "127.0.0.1", "0", Deps{
		Monitors:  &monitorhandler.Monitor{},
		Dashboard: &dashboardhandler.Dashboard{},
		Metrics: metricsHandler.NewMetrics(fakeSnapshot{snap: model.MetricsSnapshot{
			Timestamp: ts,
			CPU:       &model.CPUMetrics{LogicalCores: 4},
			Memory:    &model.MemoryMetrics{TotalBytes: 100},
			Disk:      &model.DiskMetrics{},
			Network:   &model.NetworkMetrics{},
			System:    &model.SystemMetrics{Hostname: "host"},
		}}, 3*time.Second),
	})
	return srv.Handler
}

func TestMetricsRoutes(t *testing.T) {
	h := testServer()
	cases := []struct {
		path string
		key  string
	}{
		{"/v1/metrics", "cpu"},
		{"/v1/metrics/cpu", "cpu"},
		{"/v1/metrics/memory", "memory"},
		{"/v1/metrics/disk", "disk"},
		{"/v1/metrics/network", "network"},
		{"/v1/metrics/system", "system"},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.path, w.Code)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s body tidak valid: %v", tc.path, err)
		}
		if _, ok := body[tc.key]; !ok {
			t.Fatalf("%s tidak berisi %q: %s", tc.path, tc.key, w.Body.String())
		}
	}
}

func TestMetricsRouteUnavailable(t *testing.T) {
	srv := New("test", "127.0.0.1", "0", Deps{
		Monitors:  &monitorhandler.Monitor{},
		Dashboard: &dashboardhandler.Dashboard{},
		Metrics:   metricsHandler.NewMetrics(fakeSnapshot{snap: model.MetricsSnapshot{Timestamp: time.Unix(1, 0).UTC()}}, 3*time.Second),
	})
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/metrics/cpu", nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "cpu metrics unavailable") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestDashboardPageHasMetricsPanel(t *testing.T) {
	w := httptest.NewRecorder()
	testServer().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `id="page-metrics"`) || !strings.Contains(body, "/v1/metrics") {
		t.Fatal("halaman dashboard tidak memuat panel GoMetrics")
	}
	if strings.Contains(body, "GoMetrics Soon") {
		t.Fatal("placeholder GoMetrics Soon masih ada")
	}
}
