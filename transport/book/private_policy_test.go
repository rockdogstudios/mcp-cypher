package book

import (
	"net/netip"
	"testing"
)

func TestPrivatePeerPolicy(t *testing.T) {
	valid := `{"https://peer.example/cypher":["10.20.0.8"]}`
	if _, err := parsePrivatePeers(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"https://peer.example/cypher":"10.20.0.8"}`, `{"https://peer.example/cypher":["not-an-ip"]}`, `{"https://peer.example/cypher":[]}`, "null"} {
		if _, err := parsePrivatePeers(bad); err == nil {
			t.Fatal("invalid admin configuration was accepted")
		}
	}
}

func TestPublicIPFilter(t *testing.T) {
	for _, denied := range []string{
		"127.0.0.1", "10.0.0.1", "100.64.0.1", "169.254.169.254", "192.168.1.1", "198.51.100.1",
		"::1", "fe80::1", "fc00::1", "100::1", "2001:db8::1", "2002:0a00:0001::1", "64:ff9b::1", "64:ff9b:1::1",
	} {
		if publicIP(netip.MustParseAddr(denied)) {
			t.Fatalf("non-public address %s was allowed", denied)
		}
	}
	for _, allowed := range []string{"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"} {
		if !publicIP(netip.MustParseAddr(allowed)) {
			t.Fatalf("public address %s was denied", allowed)
		}
	}
}
