package metrics

import (
	"math"
	"testing"
	"time"
)

func almostEqual(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCPUPercent(t *testing.T) {
	prev := CPUTimes{User: 100, Idle: 100}
	cur := CPUTimes{User: 150, Idle: 150}
	got := CPUPercent(prev, cur)
	if got == nil || !almostEqual(*got, 50) {
		t.Fatalf("usage = %v, want 50", got)
	}

	if CPUPercent(prev, prev) != nil {
		t.Fatal("delta 0 harus nil")
	}
	if CPUPercent(prev, CPUTimes{User: 10, Idle: 10}) != nil {
		t.Fatal("counter reset harus nil")
	}
}

func TestCPUPercentClamps(t *testing.T) {
	got := CPUPercent(CPUTimes{User: 0, Idle: 100}, CPUTimes{User: 100, Idle: 100})
	if got == nil || !almostEqual(*got, 100) {
		t.Fatalf("usage = %v, want 100", got)
	}
}

func TestCPUPercentPerCore(t *testing.T) {
	prev := []CPUTimes{{User: 10, Idle: 90}, {User: 50, Idle: 50}}
	cur := []CPUTimes{{User: 30, Idle: 170}, {User: 100, Idle: 100}}
	got := CPUPercentPerCore(prev, cur)
	if len(got) != 2 || got[0] == nil || got[1] == nil {
		t.Fatalf("per core = %v", got)
	}
	if !almostEqual(*got[0], 20) || !almostEqual(*got[1], 50) {
		t.Fatalf("per core = %v, %v", *got[0], *got[1])
	}

	mismatch := CPUPercentPerCore(prev[:1], cur)
	if len(mismatch) != 2 || mismatch[0] != nil || mismatch[1] != nil {
		t.Fatalf("mismatch = %v, want all nil", mismatch)
	}
}

func TestCounterRate(t *testing.T) {
	got := CounterRate(100, 300, 2*time.Second)
	if got == nil || !almostEqual(*got, 100) {
		t.Fatalf("rate = %v, want 100", got)
	}
	if CounterRate(100, 300, 0) != nil {
		t.Fatal("elapsed 0 harus nil")
	}
	if CounterRate(300, 100, time.Second) != nil {
		t.Fatal("counter reset harus nil")
	}
	same := CounterRate(100, 100, time.Second)
	if same == nil || *same != 0 {
		t.Fatalf("same = %v, want 0", same)
	}
}

func TestRateTracker(t *testing.T) {
	tr := NewRateTracker()
	t0 := time.Unix(1000, 0)

	first := tr.Rates(t0, map[string]CounterPair{"eth0": {In: 100, Out: 200}})
	if first["eth0"].In != nil || first["eth0"].Out != nil {
		t.Fatal("sampel pertama harus nil")
	}

	second := tr.Rates(t0.Add(2*time.Second), map[string]CounterPair{
		"eth0": {In: 300, Out: 500},
		"eth1": {In: 10, Out: 10},
	})
	if second["eth0"].In == nil || !almostEqual(*second["eth0"].In, 100) {
		t.Fatalf("eth0 in = %v", second["eth0"].In)
	}
	if second["eth0"].Out == nil || !almostEqual(*second["eth0"].Out, 150) {
		t.Fatalf("eth0 out = %v", second["eth0"].Out)
	}
	if second["eth1"].In != nil || second["eth1"].Out != nil {
		t.Fatal("interface baru harus nil")
	}

	third := tr.Rates(t0.Add(3*time.Second), map[string]CounterPair{"eth0": {In: 50, Out: 600}})
	if third["eth0"].In != nil {
		t.Fatalf("reset in = %v, want nil", third["eth0"].In)
	}
	if third["eth0"].Out == nil || !almostEqual(*third["eth0"].Out, 100) {
		t.Fatalf("eth0 out = %v, want 100", third["eth0"].Out)
	}
}

func TestBusyPercent(t *testing.T) {
	got := BusyPercent(TimePair{Read: 100, Write: 50}, TimePair{Read: 400, Write: 250}, 2*time.Second)
	if got == nil || !almostEqual(*got, 25) {
		t.Fatalf("busy = %v, want 25", got)
	}
	if BusyPercent(TimePair{Read: 100}, TimePair{Read: 400}, 0) != nil {
		t.Fatal("elapsed 0 harus nil")
	}
	if BusyPercent(TimePair{Read: 100, Write: 50}, TimePair{Read: 50, Write: 60}, time.Second) != nil {
		t.Fatal("reset read harus nil")
	}
	over := BusyPercent(TimePair{}, TimePair{Read: 3000}, time.Second)
	if over == nil || !almostEqual(*over, 100) {
		t.Fatalf("busy harus di-clamp 100, dapat %v", over)
	}
	zero := BusyPercent(TimePair{Read: 100}, TimePair{Read: 100}, time.Second)
	if zero == nil || *zero != 0 {
		t.Fatalf("delta 0 = %v, want 0", zero)
	}
}

func TestActivityTracker(t *testing.T) {
	tr := NewActivityTracker()
	t0 := time.Unix(1000, 0)
	first := tr.BusyPercents(t0, map[string]TimePair{"C:": {Read: 100, Write: 50}})
	if first["C:"] != nil {
		t.Fatalf("sampel pertama harus nil: %v", *first["C:"])
	}
	second := tr.BusyPercents(t0.Add(2*time.Second), map[string]TimePair{
		"C:": {Read: 400, Write: 250},
		"D:": {Read: 1, Write: 1},
	})
	if second["C:"] == nil || !almostEqual(*second["C:"], 25) {
		t.Fatalf("C: busy = %v, want 25", second["C:"])
	}
	if second["D:"] != nil {
		t.Fatalf("device baru harus nil: %v", second["D:"])
	}
	third := tr.BusyPercents(t0.Add(3*time.Second), map[string]TimePair{"C:": {Read: 10, Write: 300}})
	if third["C:"] != nil {
		t.Fatalf("counter reset harus nil: %v", *third["C:"])
	}
}
