package dashboard

import (
	"context"
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

//go:embed index.html
var indexHTML []byte

type DashboardService interface {
	Get(context.Context) (model.Dashboard, error)
}

type Dashboard struct {
	svc DashboardService
}

func NewDashboard(svc DashboardService) *Dashboard {
	return &Dashboard{svc: svc}
}

func (h *Dashboard) Get(c *gin.Context) {
	data, err := h.svc.Get(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, data)
}

func (h *Dashboard) Page(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
}
