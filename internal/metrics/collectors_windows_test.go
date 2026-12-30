//go:build windows

package metrics

import (
	"context"
	"testing"
	"time"
)

func TestWindowsCollectorsIntegration(t *testing.T) {
	ctx := context.Background()
	collectors := DefaultCollectors()

	mem, err := collectors.Memory.Collect(ctx)
	if err != nil {
		t.Fatalf("memory: %v", err)
	}
	if mem.TotalBytes == 0 || mem.UsagePercent < 0 || mem.UsagePercent > 100 {
		t.Fatalf("memory tidak wajar: %+v", mem)
	}

	sys, err := collectors.System.Collect(ctx)
	if err != nil {
		t.Fatalf("system: %v", err)
	}
	if sys.Hostname == "" || sys.OS != "windows" || sys.UptimeSeconds == 0 {
		t.Fatalf("system tidak wajar: %+v", sys)
	}

	first, err := collectors.CPU.Collect(ctx)
	if err != nil {
		t.Fatalf("cpu: %v", err)
	}
	if first.LogicalCores == 0 {
		t.Fatalf("logical cores = 0")
	}
	var usage *float64
	for attempt := 0; attempt < 3 && usage == nil; attempt++ {
		time.Sleep(150 * time.Millisecond)
		next, err := collectors.CPU.Collect(ctx)
		if err != nil {
			t.Fatalf("cpu: %v", err)
		}
		usage = next.UsagePercent
	}
	if usage == nil || *usage < 0 || *usage > 100 {
		t.Fatalf("cpu usage = %v", usage)
	}

	netFirst, err := collectors.Network.Collect(ctx)
	if err != nil {
		t.Fatalf("network: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	netSecond, err := collectors.Network.Collect(ctx)
	if err != nil {
		t.Fatalf("network: %v", err)
	}
	if len(netFirst.Interfaces) == 0 || len(netSecond.Interfaces) == 0 {
		t.Fatal("tidak ada network interface")
	}

	diskMetrics, err := collectors.Disk.Collect(ctx)
	if err != nil {
		t.Fatalf("disk: %v", err)
	}
	for _, p := range diskMetrics.Partitions {
		if p.TotalBytes == 0 || p.UsagePercent < 0 || p.UsagePercent > 100 {
			t.Fatalf("partisi tidak wajar: %+v", p)
		}
	}
}
