package netproxy

import "testing"

func TestFor(t *testing.T) {
	defer Set("", nil)
	if For("cloud.example.com") != nil {
		t.Fatal("a proxy without setting one")
	}
	if err := Set("10.0.0.2:8080", []string{"*.home.example", "nas.example", "192.168.*", " "}); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{
		"cloud.example.com": true, "home.example.com": true, "othernas.example": true, "8.8.8.8": true,
		"a.home.example": false, "nas.example": false, "NAS.example": false, "192.168.1.9": false,
		"localhost": false, "127.0.0.1": false, "::1": false,
	} {
		if got := For(host) != nil; got != want {
			t.Errorf("proxy for %s: %v", host, got)
		}
	}
	for _, bad := range []string{"10.0.0.2", ":8080", "10.0.0.2:"} {
		if Set(bad, nil) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := Set("", nil); err != nil || For("cloud.example.com") != nil {
		t.Fatal("still a proxy after clearing it")
	}
}
