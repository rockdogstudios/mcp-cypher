// Command cypher-gateway serves one installation directly over TLS.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"cypher.contact/transport"
	"cypher.contact/transport/book"
	"cypher.contact/transport/own"
	"cypher.contact/transport/presentation"
)

func run() error {
	filename := flag.String("config", "", "private host configuration file (non-secret settings)")
	admin := flag.String("auth-admin", "", "offline embedded authority action: bootstrap, recover or register-client")
	welcome := flag.Bool("welcome", false, "emit local welcome PNG; no identity or credentials are included")
	welcomeStyle := flag.String("style", "", "optional local style JSON for welcome")
	setup := flag.String("setup", "", "prepare one fresh approved owner from a nonsecret manifest; does not start services")
	storageAdmin := flag.String("storage-admin", "", "offline storage action: initialize, backup, restore, migrate, rotate or move-endpoint")
	dbPath := flag.String("database", "", "new encrypted owner database for initialize")
	endpointURL := flag.String("endpoint", "", "canonical owner resource for initialize")
	name := flag.String("name", "", "public identity display name")
	description := flag.String("description", "", "short public identity description")
	clientFile := flag.String("auth-client-file", "", "private approved client JSON for register-client")
	var options book.AdminOptions
	flag.StringVar(&options.Owner, "owner", "", "stable correspondence owner ID")
	flag.StringVar(&options.Source, "source", "", "fenced source database")
	flag.StringVar(&options.Output, "output", "", "new checkpoint file")
	flag.StringVar(&options.Checkpoint, "checkpoint", "", "checkpoint to restore")
	flag.StringVar(&options.Digest, "trusted-sha256", "", "independently retained checkpoint digest")
	flag.StringVar(&options.Into, "into", "", "private restore parent directory")
	flag.Parse()
	if *welcome {
		if *admin != "" || *storageAdmin != "" {
			return errors.New("welcome is presentation only")
		}
		style, e := presentation.Load(*welcomeStyle)
		if e != nil {
			return e
		}
		_, e = os.Stdout.Write(style.Welcome())
		return e
	}
	syscall.Umask(0077)
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	root := filepath.Dir(filepath.Dir(executable))
	credential := func(name string) ([]byte, error) {
		return transport.Credential(os.Getenv("CREDENTIALS_DIRECTORY"), name)
	}
	if *setup != "" {
		if *storageAdmin != "" || *admin != "" || *filename != "" {
			return errors.New("setup cannot be combined with another action")
		}
		result, e := prepareSetup(*setup, root, credential)
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	if *storageAdmin != "" {
		if *filename != "" || *admin != "" {
			return errors.New("unsupported standalone storage action")
		}
		if *storageAdmin != "initialize" {
			options.Database, options.Endpoint = *dbPath, *endpointURL
			result, e := book.Administer(*storageAdmin, root, credential, options)
			if e == nil {
				fmt.Fprintln(os.Stdout, result)
			}
			return e
		}
		identity, e := book.Initialize(*dbPath, *endpointURL, *name, *description, root, credential)
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(identity)
	}
	f, err := os.Open(*filename)
	if err != nil {
		return err
	}
	defer f.Close()
	var config struct {
		Listen, Socket    string
		Database, OwnerID string
		Presentation      string
		AuthDatabase      string
		Owner             transport.OwnerPolicy
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&config); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || config.Listen == "" {
		return errors.New("invalid host configuration")
	}
	if *admin != "" {
		if config.Owner.Mode != "embedded-oauth" || config.Owner.ClientID != "" || config.Owner.Introspection != "" {
			return errors.New("embedded-oauth owner mode required")
		}
		var client *own.Client
		if *admin == "register-client" {
			input, err := os.Open(*clientFile)
			if err != nil {
				return err
			}
			defer input.Close()
			client = new(own.Client)
			dec := json.NewDecoder(io.LimitReader(input, 65536))
			dec.DisallowUnknownFields()
			if err = dec.Decode(client); err != nil {
				return err
			}
			if dec.Decode(new(any)) != io.EOF {
				return errors.New("invalid approved client JSON")
			}
		} else if *clientFile != "" {
			return errors.New("client file applies only to register-client")
		}
		result, err := own.Administer(context.Background(), transport.EmbeddedSettings(config.Owner, config.AuthDatabase), *admin, client)
		if err != nil {
			return err
		}
		if result != "" {
			fmt.Fprintln(os.Stdout, result)
		}
		return nil
	}
	if *clientFile != "" {
		return errors.New("client file applies only to offline auth administration")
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
	var grantName string
	switch config.Owner.Mode {
	case "embedded-oauth":
		grantName = "owner-oauth-key"
	case transport.BrickHouseMode:
		grantName = transport.BrickHouseCredential
	case "local-bearer":
		grantName = "owner-token-grant"
	default:
		return errors.New("explicit Cypher owner authorization mode required")
	}
	if config.Owner.Mode != transport.BrickHouseMode && (config.Owner.ClientID != "" || config.Owner.Introspection != "") {
		return errors.New("external owner authorization is unsupported")
	}
	secret, err := transport.Credential(directory, grantName)
	if err != nil && config.Owner.Mode != "embedded-oauth" {
		return err
	}
	if config.Owner.Mode == transport.BrickHouseMode && config.AuthDatabase != "" {
		return errors.New("Brick House mode does not use an embedded auth database")
	}
	var handler *transport.Gateway
	if config.Database == "" || config.OwnerID == "" || config.Socket != "" {
		return errors.New("native mode requires Database/OwnerID and no legacy Socket")
	}
	if config.AuthDatabase != "" && filepath.Clean(config.AuthDatabase) == filepath.Clean(config.Database) {
		return errors.New("owner auth and correspondence require separate databases")
	}
	native, err := book.Open(config.Database, config.OwnerID, config.Owner.Resource, root, os.Getenv("CYPHER_RESOURCE_DIR"), credential)
	if err != nil {
		return err
	}
	defer native.Close()
	config.Socket = "/unused/private-backend.sock" // legacy library adapter never reached in native runtime

	if config.Owner.Mode == "embedded-oauth" {
		handler, err = transport.NewEmbeddedGateway(context.Background(), config.Owner, secret, config.Socket, config.AuthDatabase)
	} else {
		handler, err = transport.NewGateway(config.Owner, secret, config.Socket)
	}
	clear(secret)
	if err != nil {
		return err
	}
	defer handler.Close()
	if config.Presentation != "" {
		style, styleErr := presentation.Load(config.Presentation)
		if styleErr != nil {
			slog.Warn("invalid local presentation style; using default")
		} else {
			handler.UsePresentation(style)
		}
	}
	handler.AttachNativeBook(native.Dispatch)
	handler.AttachNativeEvents(native.EventChanges)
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
