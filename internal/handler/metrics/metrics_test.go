package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

type fakeProvider struct {
	snap model.MetricsSnapshot
}

func (f *fakeProvider) Snapshot() model.MetricsSnapshot { return f.snap }

func testContext() (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/metrics", nil)
	return c, w
}

func TestMetricsSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMetrics(&fakeProvider{snap: model.MetricsSnapshot{
		Timestamp: time.Unix(1700000000, 0).UTC(),
		CPU:       &model.CPUMetrics{LogicalCores: 4},
	}}, 3*time.Second)

	c, w := testContext()
	h.Snapshot(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if got := w.Header().Get("X-Metrics-Interval"); got != "3000" {
		t.Fatalf("X-Metrics-Interval = %q, want 3000", got)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"logical_cores":4`) || !strings.Contains(body, `"timestamp"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestMetricsDomain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMetrics(&fakeProvider{snap: model.MetricsSnapshot{
		Timestamp: time.Unix(1700000000, 0).UTC(),
		CPU:       &model.CPUMetrics{LogicalCores: 4},
	}}, 3*time.Second)

	c, w := testContext()
	h.CPU(c)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"cpu"`) {
		t.Fatalf("cpu status=%d body=%s", w.Code, w.Body.String())
	}

	c, w = testContext()
	h.Memory(c)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "memory metrics unavailable") {
		t.Fatalf("memory status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestMetricsConcurrentRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMetrics(&fakeProvider{snap: model.MetricsSnapshot{
		Timestamp: time.Unix(1700000000, 0).UTC(),
		CPU:       &model.CPUMetrics{LogicalCores: 4},
		Memory:    &model.MemoryMetrics{TotalBytes: 100},
		Disk:      &model.DiskMetrics{},
		Network:   &model.NetworkMetrics{},
		System:    &model.SystemMetrics{Hostname: "host"},
	}}, 3*time.Second)

	handlers := []func(*gin.Context){h.Snapshot, h.CPU, h.Memory, h.Disk, h.Network, h.System}
	const workers = 12
	statuses := make([]int, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, w := testContext()
			handlers[i%len(handlers)](c)
			statuses[i] = w.Code
		}(i)
	}
	wg.Wait()
	for i, code := range statuses {
		if code != http.StatusOK {
			t.Fatalf("worker %d status = %d", i, code)
		}
	}
}
