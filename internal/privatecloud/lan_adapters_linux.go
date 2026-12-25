//go:build linux && !android

package privatecloud

import (
	"cmp"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// LANAdapters lists connected adapters backed by a device. Bridges, container,
// VPN and tunnel interfaces have none and are left out.
func LANAdapters() ([]LANAdapter, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	routes, _ := os.ReadFile("/proc/net/route")
	gateways := defaultRoutes(string(routes))
	var out []LANAdapter
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		if _, err := os.Stat(filepath.Join("/sys/class/net", i.Name, "device")); err != nil {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := lanCandidate(n.IP); ok {
					out = append(out, LANAdapter{Name: i.Name, IP: ip, Gateway: gateways[i.Name]})
					break
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b LANAdapter) int { return cmp.Compare(b2i(b.Gateway), b2i(a.Gateway)) })
	return out, nil
}

func defaultRoutes(table string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(table, "\n") {
		if f := strings.Fields(line); len(f) > 7 && f[1] == "00000000" && f[7] == "00000000" {
			out[f[0]] = true
		}
	}
	return out
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}
