package monitor

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

type MonitorService interface {
	Create(context.Context, model.MonitorInput) (model.Monitor, error)
	List(context.Context) ([]model.Monitor, error)
	Get(context.Context, int64) (model.Monitor, error)
	Update(context.Context, int64, model.MonitorInput) (model.Monitor, error)
	Delete(context.Context, int64) error
	History(context.Context, int64, int) ([]model.HistoryBucket, error)
}

type Monitor struct {
	svc MonitorService
}

func NewMonitor(svc MonitorService) *Monitor {
	return &Monitor{svc: svc}
}

func (h *Monitor) Create(c *gin.Context) {
	var in model.MonitorInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	monitor, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, monitor)
}

func (h *Monitor) List(c *gin.Context) {
	monitors, err := h.svc.List(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, monitors)
}

func (h *Monitor) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	monitor, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, monitor)
}

func (h *Monitor) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in model.MonitorInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	monitor, err := h.svc.Update(c.Request.Context(), id, in)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, monitor)
}

func (h *Monitor) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Monitor) History(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	hours := 168
	if raw := c.Query("hours"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid hours"})
			return
		}
		hours = n
	}
	buckets, err := h.svc.History(c.Request.Context(), id, hours)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, buckets)
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, false
	}
	return id, true
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrMonitorNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "monitor not found"})
	case errors.Is(err, model.ErrMonitorLimitReached):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, model.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}
