package privatecloud

import (
	"cmp"
	"errors"
	"net"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// LANAdapters lists connected Ethernet and Wi-Fi hardware. Virtual switches,
// VPN and tunnel adapters are not hardware and are left out.
func LANAdapters() ([]LANAdapter, error) {
	size := uint32(16 << 10)
	var buf []byte
	for range 4 {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS|windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST|windows.GAA_FLAG_SKIP_DNS_SERVER,
			0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if errors.Is(err, windows.ERROR_NO_DATA) {
			return nil, nil
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return nil, err
		}
		buf = nil
	}
	if buf == nil {
		return nil, errors.New("无法读取网卡列表")
	}
	type ranked struct {
		LANAdapter
		metric uint32
	}
	var found []ranked
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType != windows.IF_TYPE_ETHERNET_CSMACD && a.IfType != windows.IF_TYPE_IEEE80211 {
			continue
		}
		row := windows.MibIfRow2{InterfaceIndex: a.IfIndex}
		const hardware = 1
		if windows.GetIfEntry2Ex(windows.MibIfTableNormalWithoutStatistics, &row) != nil || row.InterfaceAndOperStatusFlags&hardware == 0 {
			continue
		}
		gateway := false
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			if ip := g.Address.IP(); ip != nil && !ip.Equal(net.IPv4zero) {
				gateway = true
			}
		}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			if ip, ok := lanCandidate(u.Address.IP()); ok {
				found = append(found, ranked{LANAdapter{Name: windows.UTF16PtrToString(a.FriendlyName), IP: ip, Gateway: gateway}, a.Ipv4Metric})
				break
			}
		}
	}
	slices.SortStableFunc(found, func(a, b ranked) int { return cmp.Compare(a.metric, b.metric) })
	out := make([]LANAdapter, len(found))
	for i, f := range found {
		out[i] = f.LANAdapter
	}
	return out, nil
}
