package metrics

import (
	"context"
	"errors"
	stdnet "net"
	"sync"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"

	"gomon/internal/model"
)

func TestCPUCollectorSampling(t *testing.T) {
	calls := 0
	frames := [][]cpu.TimesStat{
		{{User: 10, Idle: 90}, {User: 10, Idle: 90}},
		{{User: 30, Idle: 170}, {User: 30, Idle: 170}},
	}
	c := &cpuCollector{
		times: func(context.Context, bool) ([]cpu.TimesStat, error) {
			f := frames[calls]
			calls++
			return f, nil
		},
		counts: func(logical bool) (int, error) {
			if logical {
				return 2, nil
			}
			return 1, nil
		},
		info: func(context.Context) ([]cpu.InfoStat, error) {
			return []cpu.InfoStat{{ModelName: "Test CPU"}}, nil
		},
		loadAvg: func() (*load.AvgStat, error) { return &load.AvgStat{Load1: 1.5, Load5: 1, Load15: 0.5}, nil },
		loadOK:  true,
	}

	first, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("first error = %v", err)
	}
	if first.UsagePercent != nil {
		t.Fatalf("sampel pertama usage = %v, want nil", *first.UsagePercent)
	}
	if first.LogicalCores != 2 || first.PhysicalCores == nil || *first.PhysicalCores != 1 || first.Model != "Test CPU" {
		t.Fatalf("info = %+v", first)
	}
	if first.LoadAvg == nil || first.LoadAvg.Load1 != 1.5 {
		t.Fatalf("load = %+v", first.LoadAvg)
	}

	second, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("second error = %v", err)
	}
	if second.UsagePercent == nil || !almostEqual(*second.UsagePercent, 20) {
		t.Fatalf("usage = %v, want 20", second.UsagePercent)
	}
	if len(second.PerCorePercent) != 2 || second.PerCorePercent[0] == nil || !almostEqual(*second.PerCorePercent[0], 20) {
		t.Fatalf("per core = %v", second.PerCorePercent)
	}
}

func TestCPUCollectorError(t *testing.T) {
	c := &cpuCollector{times: func(context.Context, bool) ([]cpu.TimesStat, error) {
		return nil, errors.New("boom")
	}}
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("error expected")
	}
}

func TestMemoryCollector(t *testing.T) {
	c := &memoryCollector{
		virtual: func(context.Context) (*mem.VirtualMemoryStat, error) {
			return &mem.VirtualMemoryStat{Total: 1000, Used: 400, Available: 600, Free: 500, Cached: 0, UsedPercent: 40}, nil
		},
		swap: func(context.Context) (*mem.SwapMemoryStat, error) { return nil, errors.New("no swap") },
	}
	m, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if m.TotalBytes != 1000 || m.UsedBytes != 400 || m.UsagePercent != 40 {
		t.Fatalf("memory = %+v", m)
	}
	if m.CachedBytes != nil {
		t.Fatalf("cached = %v, want nil", *m.CachedBytes)
	}
	if m.Swap != nil {
		t.Fatalf("swap = %+v, want nil", m.Swap)
	}

	c.virtual = func(context.Context) (*mem.VirtualMemoryStat, error) {
		return &mem.VirtualMemoryStat{Total: 1000, Used: 400, Cached: 100, UsedPercent: 40}, nil
	}
	c.swap = func(context.Context) (*mem.SwapMemoryStat, error) {
		return &mem.SwapMemoryStat{Total: 200, Used: 50, Free: 150, UsedPercent: 25}, nil
	}
	m, err = c.Collect(context.Background())
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if m.CachedBytes == nil || *m.CachedBytes != 100 || m.Swap == nil || m.Swap.TotalBytes != 200 {
		t.Fatalf("memory = %+v", m)
	}

	c.virtual = func(context.Context) (*mem.VirtualMemoryStat, error) { return nil, errors.New("boom") }
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("error expected")
	}
}

func TestDiskCollector(t *testing.T) {
	t0 := time.Unix(1000, 0)
	now := t0
	ioCalls := 0
	c := &diskCollector{
		partitions: func(context.Context, bool) ([]disk.PartitionStat, error) {
			return []disk.PartitionStat{
				{Device: "C:", Mountpoint: "C:", Fstype: "NTFS"},
				{Device: "D:", Mountpoint: "D:", Fstype: "NTFS"},
			}, nil
		},
		usage: func(_ context.Context, path string) (*disk.UsageStat, error) {
			if path == "C:" {
				return &disk.UsageStat{Total: 1000, Used: 400, Free: 600, UsedPercent: 40}, nil
			}
			return nil, errors.New("access denied")
		},
		ioCounters: func(context.Context, ...string) (map[string]disk.IOCountersStat, error) {
			ioCalls++
			if ioCalls == 1 {
				return map[string]disk.IOCountersStat{"sda": {ReadBytes: 100, WriteBytes: 200, ReadTime: 100, WriteTime: 50}}, nil
			}
			return map[string]disk.IOCountersStat{"sda": {ReadBytes: 300, WriteBytes: 500, ReadTime: 400, WriteTime: 250}}, nil
		},
		rates:    NewRateTracker(),
		activity: NewActivityTracker(),
		now:      func() time.Time { return now },
	}

	first, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("first error = %v", err)
	}
	if len(first.Partitions) != 1 || first.Partitions[0].Mountpoint != "C:" || first.Partitions[0].TotalBytes != 1000 {
		t.Fatalf("partitions = %+v", first.Partitions)
	}
	if len(first.IO) != 1 || first.IO[0].ReadBytesPerSec != nil || first.IO[0].WriteBytesPerSec != nil || first.IO[0].BusyPercent != nil {
		t.Fatalf("io first = %+v", first.IO)
	}

	now = t0.Add(2 * time.Second)
	second, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("second error = %v", err)
	}
	if second.IO[0].ReadBytesPerSec == nil || !almostEqual(*second.IO[0].ReadBytesPerSec, 100) {
		t.Fatalf("read rate = %v", second.IO[0].ReadBytesPerSec)
	}
	if second.IO[0].WriteBytesPerSec == nil || !almostEqual(*second.IO[0].WriteBytesPerSec, 150) {
		t.Fatalf("write rate = %v", second.IO[0].WriteBytesPerSec)
	}
	if second.IO[0].BusyPercent == nil || !almostEqual(*second.IO[0].BusyPercent, 25) {
		t.Fatalf("busy = %v, want 25", second.IO[0].BusyPercent)
	}
}

func TestDiskCollectorBothFail(t *testing.T) {
	c := &diskCollector{
		partitions: func(context.Context, bool) ([]disk.PartitionStat, error) { return nil, errors.New("part") },
		usage:      func(context.Context, string) (*disk.UsageStat, error) { return nil, nil },
		ioCounters: func(context.Context, ...string) (map[string]disk.IOCountersStat, error) {
			return nil, errors.New("io")
		},
		rates: NewRateTracker(),
		now:   time.Now,
	}
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("error expected")
	}
}

func TestNetworkCollector(t *testing.T) {
	t0 := time.Unix(1000, 0)
	now := t0
	call := 0
	c := &networkCollector{
		counters: func(context.Context, bool) ([]gnet.IOCountersStat, error) {
			call++
			if call == 1 {
				return []gnet.IOCountersStat{
					{Name: "eth0", BytesRecv: 100, BytesSent: 200, PacketsRecv: 1, PacketsSent: 2},
					{Name: "eth1", BytesRecv: 10, BytesSent: 20},
				}, nil
			}
			return []gnet.IOCountersStat{
				{Name: "eth0", BytesRecv: 300, BytesSent: 500, PacketsRecv: 3, PacketsSent: 4},
				{Name: "eth1", BytesRecv: 30, BytesSent: 40},
			}, nil
		},
		interfaces: func() ([]stdnet.Interface, error) {
			return []stdnet.Interface{
				{Name: "eth0", Flags: stdnet.FlagUp},
				{Name: "eth1"},
			}, nil
		},
		rates: NewRateTracker(),
		now:   func() time.Time { return now },
	}

	first, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("first error = %v", err)
	}
	if len(first.Interfaces) != 2 || first.Interfaces[0].Name != "eth0" || first.Interfaces[1].Name != "eth1" {
		t.Fatalf("interfaces = %+v", first.Interfaces)
	}
	if !first.Interfaces[0].Up || first.Interfaces[1].Up {
		t.Fatalf("status = %+v", first.Interfaces)
	}
	if first.Interfaces[0].RecvBytesPerSec != nil || first.Interfaces[0].SentBytesPerSec != nil {
		t.Fatalf("first rates harus nil: %+v", first.Interfaces[0])
	}

	now = t0.Add(2 * time.Second)
	second, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("second error = %v", err)
	}
	eth0 := second.Interfaces[0]
	if eth0.RecvBytesPerSec == nil || !almostEqual(*eth0.RecvBytesPerSec, 100) {
		t.Fatalf("recv rate = %v", eth0.RecvBytesPerSec)
	}
	if eth0.SentBytesPerSec == nil || !almostEqual(*eth0.SentBytesPerSec, 150) {
		t.Fatalf("sent rate = %v", eth0.SentBytesPerSec)
	}
	if eth0.PacketsRecv != 3 || eth0.PacketsSent != 4 {
		t.Fatalf("packets = %+v", eth0)
	}
}

func TestNetworkCollectorErrors(t *testing.T) {
	c := &networkCollector{
		counters: func(context.Context, bool) ([]gnet.IOCountersStat, error) {
			return nil, errors.New("boom")
		},
		rates: NewRateTracker(),
		now:   time.Now,
	}
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("error expected")
	}

	c.counters = func(context.Context, bool) ([]gnet.IOCountersStat, error) {
		return []gnet.IOCountersStat{{Name: "eth0"}}, nil
	}
	c.interfaces = func() ([]stdnet.Interface, error) { return nil, errors.New("iface") }
	m, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("interface error tidak boleh menggagalkan collector: %v", err)
	}
	if len(m.Interfaces) != 1 || m.Interfaces[0].Up {
		t.Fatalf("interfaces = %+v", m.Interfaces)
	}
}

func TestSystemCollector(t *testing.T) {
	c := &systemCollector{
		info: func(context.Context) (*host.InfoStat, error) {
			return &host.InfoStat{
				Hostname: "host", OS: "windows", Platform: "Windows 11", PlatformVersion: "10.0",
				KernelVersion: "10.0", KernelArch: "x86_64", Uptime: 123, BootTime: 1700000000,
			}, nil
		},
	}
	m, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if m.Hostname != "host" || m.OS != "windows" || m.UptimeSeconds != 123 || m.BootTime.Unix() != 1700000000 {
		t.Fatalf("system = %+v", m)
	}
	if m.GoVersion == "" || m.NumCPU == 0 {
		t.Fatalf("runtime info = %+v", m)
	}

	c.info = func(context.Context) (*host.InfoStat, error) { return nil, errors.New("boom") }
	if _, err := c.Collect(context.Background()); err == nil {
		t.Fatal("error expected")
	}
}

type stubCPU struct{}

func (stubCPU) Collect(context.Context) (model.CPUMetrics, error) {
	return model.CPUMetrics{LogicalCores: 4}, nil
}

type stubMemory struct{ err error }

func (s stubMemory) Collect(context.Context) (model.MemoryMetrics, error) {
	if s.err != nil {
		return model.MemoryMetrics{}, s.err
	}
	return model.MemoryMetrics{TotalBytes: 100}, nil
}

type stubDisk struct{}

func (stubDisk) Collect(context.Context) (model.DiskMetrics, error) {
	return model.DiskMetrics{}, nil
}

type stubNetwork struct{}

func (stubNetwork) Collect(context.Context) (model.NetworkMetrics, error) {
	return model.NetworkMetrics{}, nil
}

type stubSystem struct{}

func (stubSystem) Collect(context.Context) (model.SystemMetrics, error) {
	return model.SystemMetrics{Hostname: "host"}, nil
}

func TestSamplerPartialFailure(t *testing.T) {
	s := NewSampler(time.Second, Collectors{
		CPU:     stubCPU{},
		Memory:  stubMemory{err: errors.New("boom")},
		Disk:    stubDisk{},
		Network: stubNetwork{},
		System:  stubSystem{},
	})
	s.sample(context.Background())
	snap := s.Snapshot()
	if snap.Timestamp.IsZero() {
		t.Fatal("timestamp kosong")
	}
	if snap.CPU == nil || snap.Disk == nil || snap.Network == nil || snap.System == nil {
		t.Fatalf("domain lain harus tetap terisi: %+v", snap)
	}
	if snap.Memory != nil {
		t.Fatalf("memory harus nil saat gagal: %+v", snap.Memory)
	}
}

func TestSamplerConcurrentSnapshot(t *testing.T) {
	s := NewSampler(time.Second, Collectors{
		CPU: stubCPU{}, Memory: stubMemory{}, Disk: stubDisk{}, Network: stubNetwork{}, System: stubSystem{},
	})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			s.sample(context.Background())
		}
	}()
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				snap := s.Snapshot()
				_ = snap.CPU
			}
		}()
	}
	wg.Wait()
	if s.Snapshot().CPU == nil {
		t.Fatal("snapshot akhir kosong")
	}
}
