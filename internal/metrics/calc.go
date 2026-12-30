package metrics

import (
	"sync"
	"time"
)

// CPUTimes adalah counter kumulatif CPU dalam satuan detik (bukan persen).
type CPUTimes struct {
	User    float64
	System  float64
	Nice    float64
	Idle    float64
	Iowait  float64
	Irq     float64
	Softirq float64
	Steal   float64
}

func (t CPUTimes) Total() float64 {
	return t.User + t.System + t.Nice + t.Idle + t.Iowait + t.Irq + t.Softirq + t.Steal
}

func (t CPUTimes) Busy() float64 {
	return t.Total() - t.Idle - t.Iowait
}

// CPUPercent menghitung utilisasi dari selisih dua sampel counter.
// Nil bila belum ada selisih waktu yang valid (sampel pertama atau counter reset).
func CPUPercent(prev, cur CPUTimes) *float64 {
	dt := cur.Total() - prev.Total()
	if dt <= 0 {
		return nil
	}
	busy := cur.Busy() - prev.Busy()
	if busy < 0 {
		busy = 0
	}
	p := busy / dt * 100
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return &p
}

// CPUPercentPerCore menghitung utilisasi tiap core; nil untuk core tanpa pasangan sampel.
func CPUPercentPerCore(prev, cur []CPUTimes) []*float64 {
	out := make([]*float64, len(cur))
	if len(prev) != len(cur) {
		return out
	}
	for i := range cur {
		out[i] = CPUPercent(prev[i], cur[i])
	}
	return out
}

// CounterRate menghitung laju byte per detik dari dua counter kumulatif.
// Nil bila elapsed tidak valid atau counter reset (cur < prev).
func CounterRate(prev, cur uint64, elapsed time.Duration) *float64 {
	if elapsed <= 0 || cur < prev {
		return nil
	}
	rate := float64(cur-prev) / elapsed.Seconds()
	return &rate
}

type CounterPair struct {
	In  uint64
	Out uint64
}

// TimePair adalah akumulasi waktu I/O (ReadTime/WriteTime) dalam satuan yang
// sama dengan elapsed yang dipakai saat menghitung persentase.
type TimePair struct {
	Read  uint64
	Write uint64
}

// BusyPercent menghitung persentase waktu disk sibuk dari selisih waktu I/O.
// Nil bila elapsed tidak valid atau counter reset.
func BusyPercent(prev, cur TimePair, elapsed time.Duration) *float64 {
	if elapsed <= 0 || cur.Read < prev.Read || cur.Write < prev.Write {
		return nil
	}
	elapsedMs := float64(elapsed) / float64(time.Millisecond)
	if elapsedMs <= 0 {
		return nil
	}
	busyMs := float64((cur.Read - prev.Read) + (cur.Write - prev.Write))
	p := busyMs / elapsedMs * 100
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return &p
}

// ActivityTracker menyimpan waktu I/O sampel sebelumnya untuk menghitung busy percent.
type ActivityTracker struct {
	mu     sync.Mutex
	prev   map[string]TimePair
	prevAt time.Time
}

func NewActivityTracker() *ActivityTracker {
	return &ActivityTracker{prev: map[string]TimePair{}}
}

func (t *ActivityTracker) BusyPercents(now time.Time, cur map[string]TimePair) map[string]*float64 {
	t.mu.Lock()
	defer t.mu.Unlock()

	elapsed := now.Sub(t.prevAt)
	first := t.prevAt.IsZero() || elapsed <= 0
	out := make(map[string]*float64, len(cur))
	for name, c := range cur {
		if first {
			out[name] = nil
			continue
		}
		p, ok := t.prev[name]
		if !ok {
			out[name] = nil
			continue
		}
		out[name] = BusyPercent(p, c, elapsed)
	}

	next := make(map[string]TimePair, len(cur))
	for name, c := range cur {
		next[name] = c
	}
	t.prev = next
	t.prevAt = now
	return out
}

type RatePair struct {
	In  *float64
	Out *float64
}

// RateTracker menyimpan counter sampel sebelumnya untuk menghitung throughput.
type RateTracker struct {
	mu     sync.Mutex
	prev   map[string]CounterPair
	prevAt time.Time
}

func NewRateTracker() *RateTracker {
	return &RateTracker{prev: map[string]CounterPair{}}
}

// Rates mengembalikan laju per nama device/interface. Sampel pertama dan device baru
// menghasilkan nil; device yang hilang otomatis dibuang dari state.
func (t *RateTracker) Rates(now time.Time, cur map[string]CounterPair) map[string]RatePair {
	t.mu.Lock()
	defer t.mu.Unlock()

	elapsed := now.Sub(t.prevAt)
	first := t.prevAt.IsZero() || elapsed <= 0
	out := make(map[string]RatePair, len(cur))
	for name, c := range cur {
		if first {
			out[name] = RatePair{}
			continue
		}
		p, ok := t.prev[name]
		if !ok {
			out[name] = RatePair{}
			continue
		}
		out[name] = RatePair{
			In:  CounterRate(p.In, c.In, elapsed),
			Out: CounterRate(p.Out, c.Out, elapsed),
		}
	}

	next := make(map[string]CounterPair, len(cur))
	for name, c := range cur {
		next[name] = c
	}
	t.prev = next
	t.prevAt = now
	return out
}
