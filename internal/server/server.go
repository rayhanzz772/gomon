package server

import (
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"gomon/internal/handler"
	dashboardhandler "gomon/internal/handler/dashboard"
	metricsHandler "gomon/internal/handler/metrics"
	monitorhandler "gomon/internal/handler/monitor"
)

type Deps struct {
	Monitors  *monitorhandler.Monitor
	Dashboard *dashboardhandler.Dashboard
	Metrics   *metricsHandler.Metrics
}

func New(mode, host, port string, deps Deps) *http.Server {
	gin.SetMode(mode)

	router := gin.Default()
	router.GET("/healthz", handler.Health)
	router.GET("/", deps.Dashboard.Page)

	v1 := router.Group("/v1")
	{
		v1.POST("/monitors", deps.Monitors.Create)
		v1.GET("/monitors", deps.Monitors.List)
		v1.GET("/monitors/:id", deps.Monitors.Get)
		v1.GET("/monitors/:id/history", deps.Monitors.History)
		v1.PATCH("/monitors/:id", deps.Monitors.Update)
		v1.DELETE("/monitors/:id", deps.Monitors.Delete)

		v1.GET("/dashboard", deps.Dashboard.Get)

		v1.GET("/metrics", deps.Metrics.Snapshot)
		v1.GET("/metrics/cpu", deps.Metrics.CPU)
		v1.GET("/metrics/memory", deps.Metrics.Memory)
		v1.GET("/metrics/disk", deps.Metrics.Disk)
		v1.GET("/metrics/network", deps.Metrics.Network)
		v1.GET("/metrics/system", deps.Metrics.System)
	}

	return &http.Server{
		Addr:              net.JoinHostPort(host, port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
