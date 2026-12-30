//go:build !windows

package tray

import (
	"context"
	"time"
)

// RunOverlay tidak tersedia di luar Windows.
func RunOverlay(context.Context, MetricsProvider, time.Duration) {}
