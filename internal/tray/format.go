package tray

import (
	"fmt"
	"strings"

	"gomon/internal/model"
)

func StatusLine(d model.Dashboard) string {
	return fmt.Sprintf("%d up · %d down · %d total", d.Up, d.Down, d.Total)
}

func MetricsLine(m model.MetricsSnapshot) string {
	return fmt.Sprintf("CPU %s · RAM %s · SSD %s", cpuPercent(m.CPU), memoryPercent(m.Memory), diskActivityPercent(m.Disk))
}

// TaskbarText adalah teks overlay di taskbar: CPU 24% | RAM 68% | SSD 42%.
func TaskbarText(m model.MetricsSnapshot) string {
	return fmt.Sprintf("CPU %s | RAM %s | SSD %s", cpuPercent(m.CPU), memoryPercent(m.Memory), diskActivityPercent(m.Disk))
}

func Tooltip(d model.Dashboard, m model.MetricsSnapshot) string {
	return "Gomon — " + StatusLine(d) + "\n" + MetricsLine(m)
}

func cpuPercent(c *model.CPUMetrics) string {
	if c == nil || c.UsagePercent == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", *c.UsagePercent)
}

func memoryPercent(m *model.MemoryMetrics) string {
	if m == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", m.UsagePercent)
}

func diskActivityPercent(d *model.DiskMetrics) string {
	if d == nil || len(d.IO) == 0 {
		return "–"
	}
	io := d.IO[0]
	for _, x := range d.IO {
		if strings.EqualFold(x.Device, "C:") {
			io = x
			break
		}
	}
	if io.BusyPercent == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", *io.BusyPercent)
}

func OpenIncidentIDs(incidents []model.Incident) map[int64]bool {
	open := make(map[int64]bool)
	for _, inc := range incidents {
		if inc.ResolvedAt == nil {
			open[inc.ID] = true
		}
	}
	return open
}

func NewOpenIncidents(seen map[int64]bool, incidents []model.Incident) []model.Incident {
	var fresh []model.Incident
	for _, inc := range incidents {
		if inc.ResolvedAt == nil && !seen[inc.ID] {
			fresh = append(fresh, inc)
		}
	}
	return fresh
}

func IncidentName(d model.Dashboard, inc model.Incident) string {
	if inc.MonitorName != "" {
		return inc.MonitorName
	}
	for _, m := range d.Monitors {
		if m.ID == inc.MonitorID {
			return m.Name
		}
	}
	return fmt.Sprintf("#%d", inc.MonitorID)
}
