package transport

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"

	"cypher.contact/transport/internal/peerwire"
)

func TestTLSRequestsCertificateOnlyFromCypherPeers(t *testing.T) {
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	cert := fixture.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	fixture.Close()

	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = TLSConfig(cert)
	server.StartTLS()
	defer server.Close()

	for _, tc := range []struct {
		name      string
		protocols []string
		requested bool
	}{
		{name: "browser", protocols: []string{"h2", "http/1.1"}},
		{name: "HTTP/1.1 client", protocols: []string{"http/1.1"}},
		{name: "client without ALPN"},
		{name: "Cypher peer", protocols: []string{peerwire.ClientCertALPN, "http/1.1"}, requested: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requested := false
			conn, err := tls.Dial("tcp", server.Listener.Addr().String(), &tls.Config{
				RootCAs: roots, NextProtos: tc.protocols,
				GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
					requested = true
					return &tls.Certificate{}, nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if requested != tc.requested {
				t.Fatalf("received certificate request = %t, want %t", requested, tc.requested)
			}
			if len(tc.protocols) > 0 && conn.ConnectionState().NegotiatedProtocol != "http/1.1" {
				t.Fatal("expected HTTP/1.1 wire protocol")
			}
		})
	}
}
