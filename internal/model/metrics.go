package model

import "time"

// MetricsSnapshot adalah kondisi OS terakhir yang diambil sampler.
// Domain bernilai null bila collector gagal atau metrics tidak didukung OS.
type MetricsSnapshot struct {
	Timestamp time.Time       `json:"timestamp"`
	CPU       *CPUMetrics     `json:"cpu"`
	Memory    *MemoryMetrics  `json:"memory"`
	Disk      *DiskMetrics    `json:"disk"`
	Network   *NetworkMetrics `json:"network"`
	System    *SystemMetrics  `json:"system"`
}

type CPUMetrics struct {
	UsagePercent   *float64   `json:"usage_percent"`
	PerCorePercent []*float64 `json:"per_core_percent"`
	LogicalCores   int        `json:"logical_cores"`
	PhysicalCores  *int       `json:"physical_cores"`
	Model          string     `json:"model"`
	LoadAvg        *LoadAvg   `json:"load_avg"`
}

type LoadAvg struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

type MemoryMetrics struct {
	TotalBytes     uint64       `json:"total_bytes"`
	UsedBytes      uint64       `json:"used_bytes"`
	AvailableBytes uint64       `json:"available_bytes"`
	FreeBytes      uint64       `json:"free_bytes"`
	CachedBytes    *uint64      `json:"cached_bytes"`
	UsagePercent   float64      `json:"usage_percent"`
	Swap           *SwapMetrics `json:"swap"`
}

type SwapMetrics struct {
	TotalBytes   uint64  `json:"total_bytes"`
	UsedBytes    uint64  `json:"used_bytes"`
	FreeBytes    uint64  `json:"free_bytes"`
	UsagePercent float64 `json:"usage_percent"`
}

type DiskMetrics struct {
	Partitions []DiskPartition `json:"partitions"`
	IO         []DiskIO        `json:"io"`
}

type DiskPartition struct {
	Device       string  `json:"device"`
	Mountpoint   string  `json:"mountpoint"`
	Fstype       string  `json:"fstype"`
	TotalBytes   uint64  `json:"total_bytes"`
	UsedBytes    uint64  `json:"used_bytes"`
	FreeBytes    uint64  `json:"free_bytes"`
	UsagePercent float64 `json:"usage_percent"`
}

// DiskIO adalah statistik I/O per device, terpisah dari kapasitas partisi.
type DiskIO struct {
	Device           string   `json:"device"`
	ReadBytes        uint64   `json:"read_bytes"`
	WriteBytes       uint64   `json:"write_bytes"`
	ReadBytesPerSec  *float64 `json:"read_bytes_per_sec"`
	WriteBytesPerSec *float64 `json:"write_bytes_per_sec"`
	BusyPercent      *float64 `json:"busy_percent"`
}

type NetworkMetrics struct {
	Interfaces []NetworkInterface `json:"interfaces"`
}

type NetworkInterface struct {
	Name            string   `json:"name"`
	Up              bool     `json:"up"`
	BytesRecv       uint64   `json:"bytes_recv"`
	BytesSent       uint64   `json:"bytes_sent"`
	PacketsRecv     uint64   `json:"packets_recv"`
	PacketsSent     uint64   `json:"packets_sent"`
	RecvBytesPerSec *float64 `json:"recv_bytes_per_sec"`
	SentBytesPerSec *float64 `json:"sent_bytes_per_sec"`
}

type SystemMetrics struct {
	Hostname        string    `json:"hostname"`
	OS              string    `json:"os"`
	Platform        string    `json:"platform"`
	PlatformVersion string    `json:"platform_version"`
	KernelVersion   string    `json:"kernel_version"`
	Architecture    string    `json:"architecture"`
	UptimeSeconds   uint64    `json:"uptime_seconds"`
	BootTime        time.Time `json:"boot_time"`
	GoVersion       string    `json:"go_version"`
	GoOS            string    `json:"go_os"`
	GoArch          string    `json:"go_arch"`
	NumCPU          int       `json:"num_cpu"`
	GOMAXPROCS      int       `json:"gomaxprocs"`
}
