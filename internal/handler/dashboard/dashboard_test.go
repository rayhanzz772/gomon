package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

type fakeDashboardService struct {
	data model.Dashboard
	err  error
}

func (f *fakeDashboardService) Get(context.Context) (model.Dashboard, error) {
	return f.data, f.err
}

func TestDashboardGet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uptime := 99.5
	h := NewDashboard(&fakeDashboardService{data: model.Dashboard{
		DashboardStats: model.DashboardStats{Total: 3, Up: 2, Down: 1, Uptime24h: &uptime},
	}})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/dashboard", nil)

	h.Get(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"total":3`) {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestDashboardPageServesHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewDashboard(&fakeDashboardService{})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	h.Page(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type = %q", ct)
	}
	if !strings.Contains(w.Body.String(), "Gomon") || !strings.Contains(w.Body.String(), "/v1/dashboard") {
		t.Fatal("halaman tidak memuat markup dashboard")
	}
	if !strings.Contains(w.Body.String(), "Tambah Monitor") || !strings.Contains(w.Body.String(), "/v1/monitors") {
		t.Fatal("halaman tidak memuat form tambah monitor")
	}
}
