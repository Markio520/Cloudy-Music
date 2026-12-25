//go:build !windows && !linux

package privatecloud

import (
	"net"
	"strings"
)

// LANAdapters lists the built-in "en" adapters; other names are virtual.
func LANAdapters() ([]LANAdapter, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []LANAdapter
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || !strings.HasPrefix(i.Name, "en") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := lanCandidate(n.IP); ok {
					out = append(out, LANAdapter{Name: i.Name, IP: ip, Gateway: true})
					break
				}
			}
		}
	}
	return out, nil
}
