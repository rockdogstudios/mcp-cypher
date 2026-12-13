package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"cypher.contact/transport"
	"cypher.contact/transport/book"
	"cypher.contact/transport/own"
	"golang.org/x/sys/unix"
)

// setupManifest is supplied by the administering agent after explicit owner
// approval. It contains no secret bytes and never modifies existing services.
type setupManifest struct {
	StateDir      string                `json:"state_dir"`
	Listen        string                `json:"listen"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Owner         transport.OwnerPolicy `json:"owner"`
	Client        *own.Client           `json:"client,omitempty"`
	BootstrapFile string                `json:"bootstrap_file,omitempty"`
}

func privateDir(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("absolute private directory required")
	}
	i, e := os.Lstat(path)
	if e != nil {
		return e
	}
	st, ok := i.Sys().(*syscall.Stat_t)
	if !ok || !i.IsDir() || i.Mode().Perm()&0077 != 0 || st.Uid != uint32(os.Geteuid()) {
		return errors.New("private owned directory required")
	}
	return nil
}
func memoryFile(path, secret string) error {
	if !filepath.IsAbs(path) {
		return errors.New("absolute bootstrap file required")
	}
	dir := filepath.Dir(path)
	if e := privateDir(dir); e != nil {
		return e
	}
	var st syscall.Statfs_t
	if e := syscall.Statfs(dir, &st); e != nil || uint64(st.Type) != 0x01021994 {
		return errors.New("bootstrap output must use private tmpfs")
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	_, e = f.WriteString(secret)
	closeErr := f.Close()
	if e != nil {
		os.Remove(path)
		return e
	}
	if closeErr != nil {
		os.Remove(path)
	}
	return closeErr
}

// prepareSetup publishes only a new encrypted owner layout after every check
// succeeds. Host credential provisioning, ingress and actual browser/client
// consent stay with the agent and owner; it neither starts nor replaces services.
func prepareSetup(path, root string, credential book.Credential) (map[string]any, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 65536))
	d.DisallowUnknownFields()
	var m setupManifest
	if e = d.Decode(&m); e != nil {
		return nil, e
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid setup manifest")
	}
	if !filepath.IsAbs(m.StateDir) || m.StateDir != filepath.Clean(m.StateDir) {
		return nil, errors.New("absolute new state directory required")
	}
	if e = privateDir(filepath.Dir(m.StateDir)); e != nil {
		return nil, e
	}
	if _, e = os.Lstat(m.StateDir); e == nil || !os.IsNotExist(e) {
		return nil, errors.New("setup never replaces an existing state directory")
	}
	if _, port, e := net.SplitHostPort(m.Listen); e != nil || port == "" || port == "0" {
		return nil, errors.New("reviewed listener required")
	}
	u, e := url.Parse(m.Owner.Resource)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("canonical trusted HTTPS resource required")
	}
	cert, e := credential("tls.crt")
	if e != nil {
		return nil, e
	}
	key, e := credential("tls.key")
	if e != nil {
		return nil, e
	}
	defer clear(key)
	pair, e := tls.X509KeyPair(cert, key)
	if e != nil {
		return nil, e
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil || leaf.VerifyHostname(u.Hostname()) != nil || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return nil, errors.New("valid matching host TLS credential required")
	}
	// Fresh setup defaults to Brick House. Existing runtime modes remain explicit.
	if m.Owner.Mode == "" {
		m.Owner.Mode = transport.BrickHouseMode
	}
	if m.Owner.Mode == transport.BrickHouseMode {
		if m.Owner.Issuer == "" {
			m.Owner.Issuer = transport.BrickHouseIssuer
		}
		if m.Owner.Introspection == "" {
			m.Owner.Introspection = transport.BrickHouseIntrospection
		}
	}
	if m.Owner.Mode != transport.BrickHouseMode && (m.Owner.ClientID != "" || m.Owner.Introspection != "" || (m.Owner.Mode != "embedded-oauth" && m.Owner.Mode != "local-bearer")) {
		return nil, errors.New("unsupported Cypher owner authorization mode")
	}
	embedded := m.Owner.Mode == "embedded-oauth"
	if embedded && m.Owner.Issuer == "" {
		m.Owner.Issuer = "https://" + u.Host
	}
	if embedded {
		switch leaf.PublicKey.(type) {
		case *rsa.PublicKey, *ecdsa.PublicKey:
		default:
			return nil, errors.New("browser-compatible RSA/ECDSA TLS certificate required for passkey setup")
		}
		if m.Client == nil || m.BootstrapFile == "" {
			return nil, errors.New("approved agent registration and private tmpfs bootstrap destination required")
		}
		k, e := credential("owner-oauth-key")
		if e != nil || len(k) < 32 {
			clear(k)
			return nil, errors.New("protected owner-oauth-key required")
		}
		clear(k)
	} else {
		if m.Client != nil || m.BootstrapFile != "" {
			return nil, errors.New("local client registration and bootstrap are only for embedded auth")
		}
		grantName := "owner-token-grant"
		if m.Owner.Mode == transport.BrickHouseMode {
			grantName = transport.BrickHouseCredential
		}
		k, e := credential(grantName)
		if e != nil {
			return nil, e
		}
		g, e := transport.NewGateway(m.Owner, k, "/unused/private-backend.sock")
		clear(k)
		if e != nil {
			return nil, e
		}
		g.Close()
	}
	stage, e := os.MkdirTemp(filepath.Dir(m.StateDir), ".cypher-setup-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(stage)
	identity, e := book.Initialize(filepath.Join(stage, "owner.sqlite"), m.Owner.Resource, m.Name, m.Description, root, credential)
	if e != nil {
		return nil, e
	}
	owner, ok := identity["id"].(string)
	if !ok {
		return nil, errors.New("invalid initialized identity")
	}
	config := map[string]any{"Listen": m.Listen, "Database": filepath.Join(m.StateDir, "owner.sqlite"), "OwnerID": owner, "Owner": m.Owner}
	bootstrapWritten := false
	published := false
	defer func() {
		if bootstrapWritten && !published {
			os.Remove(m.BootstrapFile)
		}
	}()
	if embedded {
		if e = os.Mkdir(filepath.Join(stage, "auth"), 0700); e != nil {
			return nil, e
		}
		authFile := filepath.Join(stage, "auth", "owner-auth.sqlite")
		settings := transport.EmbeddedSettings(m.Owner, authFile)
		if _, e = own.Administer(context.Background(), settings, "register-client", m.Client); e != nil {
			return nil, e
		}
		secret, e := own.Administer(context.Background(), settings, "bootstrap", nil)
		if e != nil {
			return nil, e
		}
		if e = memoryFile(m.BootstrapFile, secret); e != nil {
			return nil, e
		}
		bootstrapWritten = true
		config["AuthDatabase"] = filepath.Join(m.StateDir, "auth", "owner-auth.sqlite")
	}
	raw, e := json.MarshalIndent(config, "", "  ")
	if e != nil {
		return nil, e
	}
	if e = os.WriteFile(filepath.Join(stage, "gateway.json"), append(raw, '\n'), 0600); e != nil {
		return nil, e
	}
	if e = unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, m.StateDir, unix.RENAME_NOREPLACE); e != nil {
		return nil, e
	}
	published = true
	return map[string]any{"identity": identity, "config": filepath.Join(m.StateDir, "gateway.json"), "state": "prepared", "owner_consent_required": embedded || m.Owner.Mode == transport.BrickHouseMode}, nil
}
