package metrics

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"gomon/internal/model"
)

type diskCollector struct {
	partitions func(context.Context, bool) ([]disk.PartitionStat, error)
	usage      func(context.Context, string) (*disk.UsageStat, error)
	ioCounters func(context.Context, ...string) (map[string]disk.IOCountersStat, error)
	rates      *RateTracker
	activity   *ActivityTracker
	now        func() time.Time
}

func NewDiskCollector() DiskCollector {
	return &diskCollector{
		partitions: disk.PartitionsWithContext,
		usage:      disk.UsageWithContext,
		ioCounters: disk.IOCountersWithContext,
		rates:      NewRateTracker(),
		activity:   NewActivityTracker(),
		now:        time.Now,
	}
}

func (c *diskCollector) Collect(ctx context.Context) (model.DiskMetrics, error) {
	out := model.DiskMetrics{Partitions: []model.DiskPartition{}, IO: []model.DiskIO{}}
	var partErr, ioErr error

	parts, err := c.partitions(ctx, false)
	if err != nil {
		partErr = err
	}
	for _, p := range parts {
		usage, err := c.usage(ctx, p.Mountpoint)
		if err != nil {
			// Partisi tanpa izin/tidak siap dilewati; partisi lain tetap dilaporkan.
			continue
		}
		out.Partitions = append(out.Partitions, model.DiskPartition{
			Device:       p.Device,
			Mountpoint:   p.Mountpoint,
			Fstype:       p.Fstype,
			TotalBytes:   usage.Total,
			UsedBytes:    usage.Used,
			FreeBytes:    usage.Free,
			UsagePercent: usage.UsedPercent,
		})
	}

	// Minta gopsutil memakai milidetik untuk ReadTime/WriteTime di Windows
	// (default-nya detik, terlalu kasar untuk interval 3 detik).
	ioCtx := context.WithValue(ctx, disk.WillBeDeletedOptInWindowsIOTimeMs, true)
	counters, err := c.ioCounters(ioCtx)
	if err != nil {
		ioErr = err
	}
	if counters != nil {
		if c.activity == nil {
			c.activity = NewActivityTracker()
		}
		now := c.now()
		cur := make(map[string]CounterPair, len(counters))
		timeCur := make(map[string]TimePair, len(counters))
		for name, io := range counters {
			cur[name] = CounterPair{In: io.ReadBytes, Out: io.WriteBytes}
			timeCur[name] = TimePair{Read: io.ReadTime, Write: io.WriteTime}
		}
		rates := c.rates.Rates(now, cur)
		busy := c.activity.BusyPercents(now, timeCur)
		names := make([]string, 0, len(counters))
		for name := range counters {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			io := counters[name]
			r := rates[name]
			out.IO = append(out.IO, model.DiskIO{
				Device:           name,
				ReadBytes:        io.ReadBytes,
				WriteBytes:       io.WriteBytes,
				ReadBytesPerSec:  r.In,
				WriteBytesPerSec: r.Out,
				BusyPercent:      busy[name],
			})
		}
	}

	if partErr != nil && ioErr != nil {
		return model.DiskMetrics{}, errors.Join(partErr, ioErr)
	}
	return out, nil
}
