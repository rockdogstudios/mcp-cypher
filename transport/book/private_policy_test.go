package book

import "testing"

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
