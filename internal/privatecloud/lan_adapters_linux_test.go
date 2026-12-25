//go:build linux && !android

package privatecloud

import "testing"

func TestDefaultRoutes(t *testing.T) {
	got := defaultRoutes("Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\n" +
		"docker0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\n")
	if !got["eth0"] || got["docker0"] {
		t.Fatal(got)
	}
}
