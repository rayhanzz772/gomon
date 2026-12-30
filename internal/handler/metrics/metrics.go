package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

type SnapshotProvider interface {
	Snapshot() model.MetricsSnapshot
}

type Metrics struct {
	provider SnapshotProvider
	interval time.Duration
}

func NewMetrics(provider SnapshotProvider, interval time.Duration) *Metrics {
	return &Metrics{provider: provider, interval: interval}
}

func (h *Metrics) setInterval(c *gin.Context) {
	if h.interval > 0 {
		c.Header("X-Metrics-Interval", strconv.FormatInt(h.interval.Milliseconds(), 10))
	}
}

func (h *Metrics) Snapshot(c *gin.Context) {
	h.setInterval(c)
	c.JSON(http.StatusOK, h.provider.Snapshot())
}

func (h *Metrics) CPU(c *gin.Context) {
	s := h.provider.Snapshot()
	h.respond(c, "cpu", s.Timestamp, s.CPU)
}

func (h *Metrics) Memory(c *gin.Context) {
	s := h.provider.Snapshot()
	h.respond(c, "memory", s.Timestamp, s.Memory)
}

func (h *Metrics) Disk(c *gin.Context) {
	s := h.provider.Snapshot()
	h.respond(c, "disk", s.Timestamp, s.Disk)
}

func (h *Metrics) Network(c *gin.Context) {
	s := h.provider.Snapshot()
	h.respond(c, "network", s.Timestamp, s.Network)
}

func (h *Metrics) System(c *gin.Context) {
	s := h.provider.Snapshot()
	h.respond(c, "system", s.Timestamp, s.System)
}

func (h *Metrics) respond[T any](c *gin.Context, name string, ts any, value *T) {
	h.setInterval(c)
	if value == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": name + " metrics unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"timestamp": ts, name: value})
}
