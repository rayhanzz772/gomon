package metrics

import (
	"context"
	"log"
	"sync"
	"time"

	"gomon/internal/model"
)

type CPUCollector interface {
	Collect(context.Context) (model.CPUMetrics, error)
}

type MemoryCollector interface {
	Collect(context.Context) (model.MemoryMetrics, error)
}

type DiskCollector interface {
	Collect(context.Context) (model.DiskMetrics, error)
}

type NetworkCollector interface {
	Collect(context.Context) (model.NetworkMetrics, error)
}

type SystemCollector interface {
	Collect(context.Context) (model.SystemMetrics, error)
}

type Collectors struct {
	CPU     CPUCollector
	Memory  MemoryCollector
	Disk    DiskCollector
	Network NetworkCollector
	System  SystemCollector
}

func DefaultCollectors() Collectors {
	return Collectors{
		CPU:     NewCPUCollector(),
		Memory:  NewMemoryCollector(),
		Disk:    NewDiskCollector(),
		Network: NewNetworkCollector(),
		System:  NewSystemCollector(),
	}
}

const collectorTimeout = 5 * time.Second

// Sampler mengambil metrics secara berkala di satu goroutine dan menyimpan
// snapshot terakhir. Request API hanya membaca snapshot lewat Snapshot().
type Sampler struct {
	interval   time.Duration
	collectors Collectors

	mu       sync.RWMutex
	snapshot model.MetricsSnapshot

	sampleMu sync.Mutex
	errMu    sync.Mutex
	lastErr  map[string]string
}

func NewSampler(interval time.Duration, collectors Collectors) *Sampler {
	if interval < time.Second {
		interval = 3 * time.Second
	}
	return &Sampler{
		interval:   interval,
		collectors: collectors,
		lastErr:    map[string]string{},
	}
}

func (s *Sampler) Snapshot() model.MetricsSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

// Start mengambil sampel pertama secara sinkron lalu menjalankan ticker sampai ctx dibatalkan.
func (s *Sampler) Start(ctx context.Context) {
	s.sample(ctx)
	go s.loop(ctx)
}

func (s *Sampler) loop(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sample(ctx)
		}
	}
}

func (s *Sampler) sample(ctx context.Context) {
	s.sampleMu.Lock()
	defer s.sampleMu.Unlock()

	var snap model.MetricsSnapshot
	var wg sync.WaitGroup
	run := func(name string, fn func(context.Context) error) {
		defer wg.Done()
		cctx, cancel := context.WithTimeout(ctx, collectorTimeout)
		defer cancel()
		err := fn(cctx)
		s.noteErr(name, err)
	}

	if s.collectors.CPU != nil {
		wg.Add(1)
		go run("cpu", func(c context.Context) error {
			m, err := s.collectors.CPU.Collect(c)
			if err == nil {
				snap.CPU = &m
			}
			return err
		})
	}
	if s.collectors.Memory != nil {
		wg.Add(1)
		go run("memory", func(c context.Context) error {
			m, err := s.collectors.Memory.Collect(c)
			if err == nil {
				snap.Memory = &m
			}
			return err
		})
	}
	if s.collectors.Disk != nil {
		wg.Add(1)
		go run("disk", func(c context.Context) error {
			m, err := s.collectors.Disk.Collect(c)
			if err == nil {
				snap.Disk = &m
			}
			return err
		})
	}
	if s.collectors.Network != nil {
		wg.Add(1)
		go run("network", func(c context.Context) error {
			m, err := s.collectors.Network.Collect(c)
			if err == nil {
				snap.Network = &m
			}
			return err
		})
	}
	if s.collectors.System != nil {
		wg.Add(1)
		go run("system", func(c context.Context) error {
			m, err := s.collectors.System.Collect(c)
			if err == nil {
				snap.System = &m
			}
			return err
		})
	}
	wg.Wait()
	snap.Timestamp = time.Now().UTC()

	s.mu.Lock()
	s.snapshot = snap
	s.mu.Unlock()
}

// noteErr mencatat error hanya saat status berubah supaya log tidak spam tiap interval.
func (s *Sampler) noteErr(name string, err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if err == nil {
		if s.lastErr[name] != "" {
			log.Printf("metrics: %s recovered", name)
			delete(s.lastErr, name)
		}
		return
	}
	msg := err.Error()
	if s.lastErr[name] != msg {
		log.Printf("metrics: %s: %v", name, err)
		s.lastErr[name] = msg
	}
}
