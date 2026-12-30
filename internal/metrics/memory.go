package metrics

import (
	"context"

	"github.com/shirou/gopsutil/v4/mem"

	"gomon/internal/model"
)

type memoryCollector struct {
	virtual func(context.Context) (*mem.VirtualMemoryStat, error)
	swap    func(context.Context) (*mem.SwapMemoryStat, error)
}

func NewMemoryCollector() MemoryCollector {
	return &memoryCollector{virtual: mem.VirtualMemoryWithContext, swap: mem.SwapMemoryWithContext}
}

func (c *memoryCollector) Collect(ctx context.Context) (model.MemoryMetrics, error) {
	vm, err := c.virtual(ctx)
	if err != nil {
		return model.MemoryMetrics{}, err
	}
	out := model.MemoryMetrics{
		TotalBytes:     vm.Total,
		UsedBytes:      vm.Used,
		AvailableBytes: vm.Available,
		FreeBytes:      vm.Free,
		UsagePercent:   vm.UsedPercent,
	}
	if vm.Cached > 0 {
		cached := vm.Cached
		out.CachedBytes = &cached
	}
	if c.swap != nil {
		if sw, err := c.swap(ctx); err == nil {
			out.Swap = &model.SwapMetrics{
				TotalBytes:   sw.Total,
				UsedBytes:    sw.Used,
				FreeBytes:    sw.Free,
				UsagePercent: sw.UsedPercent,
			}
		}
	}
	return out, nil
}
