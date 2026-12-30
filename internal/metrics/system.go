package metrics

import (
	"context"
	"runtime"
	"time"

	"github.com/shirou/gopsutil/v4/host"

	"gomon/internal/model"
)

type systemCollector struct {
	info func(context.Context) (*host.InfoStat, error)
}

func NewSystemCollector() SystemCollector {
	return &systemCollector{info: host.InfoWithContext}
}

func (c *systemCollector) Collect(ctx context.Context) (model.SystemMetrics, error) {
	info, err := c.info(ctx)
	if err != nil {
		return model.SystemMetrics{}, err
	}
	arch := info.KernelArch
	if arch == "" {
		arch = runtime.GOARCH
	}
	return model.SystemMetrics{
		Hostname:        info.Hostname,
		OS:              info.OS,
		Platform:        info.Platform,
		PlatformVersion: info.PlatformVersion,
		KernelVersion:   info.KernelVersion,
		Architecture:    arch,
		UptimeSeconds:   info.Uptime,
		BootTime:        time.Unix(int64(info.BootTime), 0).UTC(),
		GoVersion:       runtime.Version(),
		GoOS:            runtime.GOOS,
		GoArch:          runtime.GOARCH,
		NumCPU:          runtime.NumCPU(),
		GOMAXPROCS:      runtime.GOMAXPROCS(0),
	}, nil
}
