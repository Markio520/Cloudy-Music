package serverui

import (
	"slices"
	"strings"
	"testing"
)

func TestFirewallRulesStayOnPrivateNetworks(t *testing.T) {
	const daemon = `C:\Program Files\Cloudy\cloudyd.exe`
	on := firewallCommands(daemon, true)
	if len(on) != 3 || !strings.HasPrefix(on[0], "delete rule name=all ") {
		t.Fatal(on)
	}
	for _, c := range on[1:] {
		if !strings.Contains(c, "profile=private ") || !strings.Contains(c, "remoteip=localsubnet") || !strings.Contains(c, `program="`+daemon+`"`) {
			t.Fatal(c)
		}
	}
	off := firewallCommands(daemon, false)
	if len(off) != 1 || !strings.HasPrefix(off[0], `delete rule name="`+firewallRule+`"`) {
		t.Fatal(off)
	}
	if ApplyFirewall("add") == nil {
		t.Fatal("accepted an unknown change")
	}
}

func TestLANSettingsReachTheDaemon(t *testing.T) {
	args, err := settings{Port: "19763", LAN: true, LANInterface: "以太网 2"}.arguments(`C:\data`, "")
	if err != nil || !slices.Contains(args, "-lan") || !slices.Contains(args, "以太网 2") {
		t.Fatal(args, err)
	}
	args, err = settings{Port: "19763"}.arguments(`C:\data`, "")
	if err != nil || slices.Contains(args, "-lan") {
		t.Fatal("LAN access must be off by default", args, err)
	}
	for link, local := range map[string]bool{"http://127.0.0.1:19763#x": true, "https://192.168.1.5:19763/pin/x#y": false, "https://music.example.com#y": false} {
		if localLink(link) != local {
			t.Error(link)
		}
	}
}
