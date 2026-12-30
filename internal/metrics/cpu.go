package metrics

import (
	"context"
	"runtime"
	"sync"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"

	"gomon/internal/model"
)

type cpuCollector struct {
	times   func(context.Context, bool) ([]cpu.TimesStat, error)
	counts  func(bool) (int, error)
	info    func(context.Context) ([]cpu.InfoStat, error)
	loadAvg func() (*load.AvgStat, error)
	loadOK  bool

	mu         sync.Mutex
	prev       []CPUTimes
	infoLoaded bool
	logical    int
	physical   *int
	modelName  string
}

func NewCPUCollector() CPUCollector {
	return &cpuCollector{
		times:   cpu.TimesWithContext,
		counts:  cpu.Counts,
		info:    cpu.InfoWithContext,
		loadAvg: load.Avg,
		loadOK:  runtime.GOOS != "windows",
	}
}

func (c *cpuCollector) Collect(ctx context.Context) (model.CPUMetrics, error) {
	stats, err := c.times(ctx, true)
	if err != nil {
		return model.CPUMetrics{}, err
	}
	cur := make([]CPUTimes, len(stats))
	for i, s := range stats {
		cur[i] = CPUTimes{
			User: s.User, System: s.System, Nice: s.Nice, Idle: s.Idle,
			Iowait: s.Iowait, Irq: s.Irq, Softirq: s.Softirq, Steal: s.Steal,
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.infoLoaded {
		if n, err := c.counts(true); err == nil && n > 0 {
			c.logical = n
		}
		if n, err := c.counts(false); err == nil && n > 0 {
			c.physical = &n
		}
		if infos, err := c.info(ctx); err == nil && len(infos) > 0 {
			c.modelName = infos[0].ModelName
		}
		if c.modelName != "" || c.logical > 0 {
			c.infoLoaded = true
		}
	}

	out := model.CPUMetrics{
		PerCorePercent: CPUPercentPerCore(c.prev, cur),
		LogicalCores:   c.logical,
		PhysicalCores:  c.physical,
		Model:          c.modelName,
	}
	if out.LogicalCores == 0 {
		out.LogicalCores = len(cur)
	}
	if len(c.prev) == len(cur) && len(cur) > 0 {
		out.UsagePercent = CPUPercent(sumCPUTimes(c.prev), sumCPUTimes(cur))
	}
	if c.loadOK && c.loadAvg != nil {
		if la, err := c.loadAvg(); err == nil {
			out.LoadAvg = &model.LoadAvg{Load1: la.Load1, Load5: la.Load5, Load15: la.Load15}
		}
	}
	c.prev = cur
	return out, nil
}

func sumCPUTimes(list []CPUTimes) CPUTimes {
	var total CPUTimes
	for _, t := range list {
		total.User += t.User
		total.System += t.System
		total.Nice += t.Nice
		total.Idle += t.Idle
		total.Iowait += t.Iowait
		total.Irq += t.Irq
		total.Softirq += t.Softirq
		total.Steal += t.Steal
	}
	return total
}
