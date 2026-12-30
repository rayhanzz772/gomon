package monitor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

type fakeMonitorService struct {
	monitor model.Monitor
	err     error
	got     model.MonitorInput
	history []model.HistoryBucket
	gotHrs  int
}

func (f *fakeMonitorService) Create(_ context.Context, in model.MonitorInput) (model.Monitor, error) {
	f.got = in
	return f.monitor, f.err
}

func (f *fakeMonitorService) List(context.Context) ([]model.Monitor, error) {
	return nil, f.err
}

func (f *fakeMonitorService) Get(context.Context, int64) (model.Monitor, error) {
	return f.monitor, f.err
}

func (f *fakeMonitorService) Update(context.Context, int64, model.MonitorInput) (model.Monitor, error) {
	return f.monitor, f.err
}

func (f *fakeMonitorService) Delete(context.Context, int64) error {
	return f.err
}

func (f *fakeMonitorService) History(_ context.Context, _ int64, hours int) ([]model.HistoryBucket, error) {
	f.gotHrs = hours
	return f.history, f.err
}

func TestCreateMonitor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &fakeMonitorService{monitor: model.Monitor{ID: 7, Name: "API", URL: "https://example.com"}}
	h := NewMonitor(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/monitors",
		strings.NewReader(`{"name":"API","url":"https://example.com"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.Create(c)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusCreated)
	}
	if svc.got.Name != "API" || svc.got.URL != "https://example.com" {
		t.Fatalf("service input = %+v", svc.got)
	}
}

func TestCreateMonitorInvalidInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMonitor(&fakeMonitorService{err: model.ErrInvalidInput})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/monitors",
		strings.NewReader(`{"name":"API","url":"https://example.com","interval_seconds":1}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.Create(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestGetMonitorNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMonitor(&fakeMonitorService{err: model.ErrMonitorNotFound})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "42"}}
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/monitors/42", nil)

	h.Get(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHistoryMonitor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	avg := 245.0
	svc := &fakeMonitorService{history: []model.HistoryBucket{{Total: 60, Up: 58, AvgLatencyMS: &avg}}}
	h := NewMonitor(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "42"}}
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/monitors/42/history?hours=24", nil)

	h.History(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if svc.gotHrs != 24 || !strings.Contains(w.Body.String(), `"total":60`) {
		t.Fatalf("hours/body salah: %d / %s", svc.gotHrs, w.Body.String())
	}
}

func TestHistoryMonitorNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMonitor(&fakeMonitorService{err: model.ErrMonitorNotFound})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: "42"}}
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/monitors/42/history", nil)

	h.History(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestCreateMonitorAtLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMonitor(&fakeMonitorService{err: model.ErrMonitorLimitReached})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/monitors",
		strings.NewReader(`{"name":"API","url":"https://example.com"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.Create(c)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusConflict)
	}
}
