// Command cypher-gateway serves one installation directly over TLS.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"cypher.contact/transport"
)

func run() error {
	filename := flag.String("config", "", "private host configuration file (non-secret settings)")
	flag.Parse()
	f, err := os.Open(*filename)
	if err != nil {
		return err
	}
	defer f.Close()
	var config struct {
		Listen, Socket string
		Owner          transport.OwnerPolicy
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&config); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || config.Listen == "" {
		return errors.New("invalid host configuration")
	}
	directory := os.Getenv("CREDENTIALS_DIRECTORY")
	cert, err := transport.Credential(directory, "tls.crt")
	if err != nil {
		return err
	}
	key, err := transport.Credential(directory, "tls.key")
	if err != nil {
		return err
	}
	identity, err := tls.X509KeyPair(cert, key)
	clear(key)
	if err != nil {
		return err
	}
	resource, err := url.Parse(config.Owner.Resource)
	if err != nil {
		return errors.New("invalid owner resource")
	}
	leaf, err := x509.ParseCertificate(identity.Certificate[0])
	if err != nil || leaf.VerifyHostname(resource.Hostname()) != nil || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) ||
		(len(leaf.ExtKeyUsage) > 0 && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny)) {
		return errors.New("TLS credential must be valid for the canonical service hostname")
	}
	grantName := "oauth-client-secret"
	if config.Owner.Mode == "local-bearer" {
		grantName = "owner-token-grant"
	}
	secret, err := transport.Credential(directory, grantName)
	if err != nil {
		return err
	}
	handler, err := transport.NewGateway(config.Owner, secret, config.Socket, &tls.Config{MinVersion: tls.VersionTLS12})
	clear(secret)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", config.Listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second,
		TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){},
		WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384, TLSConfig: transport.TLSConfig(identity)}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	drained := make(chan error, 1)
	go func() {
		<-ctx.Done()
		drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		drained <- server.Shutdown(drain)
	}()
	err = server.ServeTLS(listener, "", "")
	if errors.Is(err, http.ErrServerClosed) {
		return <-drained
	}
	return err
}
func main() {
	if err := run(); err != nil {
		slog.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}
