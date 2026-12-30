package app

import "testing"

func TestDashboardURL(t *testing.T) {
	cases := map[[2]string]string{
		{"127.0.0.1", "8090"}: "http://127.0.0.1:8090",
		{"0.0.0.0", "8090"}:   "http://127.0.0.1:8090",
		{"", "9000"}:          "http://127.0.0.1:9000",
		{"::1", "8090"}:       "http://[::1]:8090",
		{"192.168.1.5", "80"}: "http://192.168.1.5:80",
	}
	for in, want := range cases {
		if got := dashboardURL(in[0], in[1]); got != want {
			t.Fatalf("dashboardURL(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
