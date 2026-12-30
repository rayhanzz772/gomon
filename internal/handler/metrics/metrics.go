package metrics

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"gomon/internal/model"
)

type SnapshotProvider interface {
	Snapshot() model.MetricsSnapshot
}

type Metrics struct {
	provider SnapshotProvider
}

func NewMetrics(provider SnapshotProvider) *Metrics {
	return &Metrics{provider: provider}
}

func (h *Metrics) Snapshot(c *gin.Context) {
	c.JSON(http.StatusOK, h.provider.Snapshot())
}

func (h *Metrics) CPU(c *gin.Context) {
	s := h.provider.Snapshot()
	respond(c, "cpu", s.Timestamp, s.CPU)
}

func (h *Metrics) Memory(c *gin.Context) {
	s := h.provider.Snapshot()
	respond(c, "memory", s.Timestamp, s.Memory)
}

func (h *Metrics) Disk(c *gin.Context) {
	s := h.provider.Snapshot()
	respond(c, "disk", s.Timestamp, s.Disk)
}

func (h *Metrics) Network(c *gin.Context) {
	s := h.provider.Snapshot()
	respond(c, "network", s.Timestamp, s.Network)
}

func (h *Metrics) System(c *gin.Context) {
	s := h.provider.Snapshot()
	respond(c, "system", s.Timestamp, s.System)
}

func respond[T any](c *gin.Context, name string, ts any, value *T) {
	if value == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": name + " metrics unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"timestamp": ts, name: value})
}
