package metrics

import (
	"context"
	stdnet "net"
	"sort"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"

	"gomon/internal/model"
)

type networkCollector struct {
	counters   func(context.Context, bool) ([]gnet.IOCountersStat, error)
	interfaces func() ([]stdnet.Interface, error)
	rates      *RateTracker
	now        func() time.Time
}

func NewNetworkCollector() NetworkCollector {
	return &networkCollector{
		counters:   gnet.IOCountersWithContext,
		interfaces: stdnet.Interfaces,
		rates:      NewRateTracker(),
		now:        time.Now,
	}
}

func (c *networkCollector) Collect(ctx context.Context) (model.NetworkMetrics, error) {
	counters, err := c.counters(ctx, true)
	if err != nil {
		return model.NetworkMetrics{}, err
	}

	upByName := map[string]bool{}
	if c.interfaces != nil {
		if ifaces, err := c.interfaces(); err == nil {
			for _, iface := range ifaces {
				upByName[iface.Name] = iface.Flags&stdnet.FlagUp != 0
			}
		}
	}

	now := c.now()
	cur := make(map[string]CounterPair, len(counters))
	for _, ctr := range counters {
		cur[ctr.Name] = CounterPair{In: ctr.BytesRecv, Out: ctr.BytesSent}
	}
	rates := c.rates.Rates(now, cur)

	out := model.NetworkMetrics{Interfaces: make([]model.NetworkInterface, 0, len(counters))}
	for _, ctr := range counters {
		r := rates[ctr.Name]
		out.Interfaces = append(out.Interfaces, model.NetworkInterface{
			Name:            ctr.Name,
			Up:              upByName[ctr.Name],
			BytesRecv:       ctr.BytesRecv,
			BytesSent:       ctr.BytesSent,
			PacketsRecv:     ctr.PacketsRecv,
			PacketsSent:     ctr.PacketsSent,
			RecvBytesPerSec: r.In,
			SentBytesPerSec: r.Out,
		})
	}
	sort.Slice(out.Interfaces, func(i, j int) bool { return out.Interfaces[i].Name < out.Interfaces[j].Name })
	return out, nil
}
