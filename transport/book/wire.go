package book

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"time"

	"cypher.contact/transport/internal/peerwire"

	"github.com/golang-jwt/jwt/v5"
)

var b64 = base64.RawURLEncoding.Strict()

func unb64(v string, max int) []byte {
	check(len(v) > 0 && len(v) <= max)
	raw, e := b64.DecodeString(v)
	check(e == nil && b64.EncodeToString(raw) == v)
	return raw
}
func base(v []byte) string { return b64.EncodeToString(v) }
func canonical(s string) *url.URL {
	u, e := url.Parse(s)
	check(e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.RawPath == "" && len(s) <= 2048)
	check(u.Path == "" || path.Clean(u.Path) == u.Path)
	return u
}
func verifyLeaf(identity object, der []byte, now int64) ed25519.PublicKey {
	canonical(text(identity, "endpoint"))
	leaf, e := x509.ParseCertificate(der)
	check(e == nil)
	key, ok := leaf.PublicKey.(ed25519.PublicKey)
	check(ok && base(key) == text(identity, "public_key") && leaf.BasicConstraintsValid && !leaf.IsCA && len(leaf.UnhandledCriticalExtensions) == 0 && bytes.Equal(leaf.RawIssuer, leaf.RawSubject) && leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) == nil && now >= leaf.NotBefore.Unix() && now < leaf.NotAfter.Unix())
	usage := false
	for _, u := range leaf.ExtKeyUsage {
		if u == x509.ExtKeyUsageClientAuth {
			usage = true
		}
	}
	check(usage)
	return key
}
func (b *Book) readKey(version int64) (ed25519.PrivateKey, []byte) {
	prefix := fmt.Sprintf("identity-%d", version)
	raw, e := b.credentials(prefix + ".key")
	if e != nil {
		deny()
	}
	defer clear(raw)
	der, e := b.credentials(prefix + ".der")
	if e != nil {
		deny()
	}
	block, rest := pem.Decode(raw)
	check(block != nil && block.Type == "PRIVATE KEY" && len(bytes.TrimSpace(rest)) == 0)
	k, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	check(e == nil)
	key, ok := k.(ed25519.PrivateKey)
	check(ok)
	return key, der
}
func (b *Book) currentKey(i object) (ed25519.PrivateKey, []byte) {
	k, der := b.readKey(number(i, "key_version"))
	pub := verifyLeaf(i, der, unix())
	check(hmac.Equal(k.Public().(ed25519.PublicKey), pub))
	return k, der
}
func claims(identity object, der []byte, rid, audience string) object {
	return object{"iss": identity["id"], "aud": audience, "identity": identity, "relationship_id": rid, "certificate_sha256": hexhash(der)}
}
func sign(key ed25519.PrivateKey, c object, purpose string) string {
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims(c))
	token.Header["typ"] = purpose
	raw, e := token.SignedString(key)
	must(e)
	return raw
}
func proof(raw string, key ed25519.PublicKey, expected object, purpose string) {
	check(len(raw) <= 32768)
	parts := strings.Split(raw, ".")
	check(len(parts) == 3)
	header := decode(unb64(parts[0], 1024))
	check(same(header, object{"typ": purpose, "alg": "EdDSA"}))
	actual := decode(unb64(parts[1], 24576))
	check(same(actual, expected))
	tok, e := jwt.Parse(raw, func(t *jwt.Token) (any, error) { return key, nil }, jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithJSONNumber(), jwt.WithAudience(text(expected, "aud")), jwt.WithIssuer(text(expected, "iss")))
	check(e == nil && tok.Valid)
}
func (b *Book) signedOffer(i object, k ed25519.PrivateKey, der []byte, invite object) object {
	c := claims(i, der, text(invite, "id"), text(i, "id"))
	c["created_at"], c["expires_at"], c["token_sha256"] = invite["created_at"], invite["expires_at"], hexhash([]byte(text(invite, "token")))
	p := packet("enrollment_offer")
	p["invitation"], p["certificate"], p["proof"] = invite, base(der), sign(k, c, "cypher-offer-v1")
	return p
}
func (b *Book) verifyOffer(p object, now int64) (object, []byte) {
	b.validate(p, "enrollment_offer")
	i := nested(p, "invitation")
	issuer := nested(i, "issuer")
	der := unb64(text(p, "certificate"), 16384)
	key := verifyLeaf(issuer, der, now)
	c := claims(issuer, der, text(i, "id"), text(issuer, "id"))
	c["created_at"], c["expires_at"], c["token_sha256"] = i["created_at"], i["expires_at"], hexhash([]byte(text(i, "token")))
	proof(text(p, "proof"), key, c, "cypher-offer-v1")
	created, expires := number(i, "created_at"), number(i, "expires_at")
	lifetime := expires - created
	check(created >= 0 && expires > created && (lifetime == invitationLifetime || lifetime == legacyInvitationLifetime) && created <= now && now < expires)
	return i, der
}

// Transport resolves the enrolled endpoint once, checks every resolved address,
// verifies the original hostname, and never follows redirects or forwards bearer tokens.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("100::/64"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range special {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Parse the host-admin allowlist at startup, before any owner accepts an
// introduction. A malformed map cannot defer failure until peer registration.
func parsePrivatePeers(raw string) (map[string]map[netip.Addr]bool, error) {
	result := map[string]map[netip.Addr]bool{}
	if raw == "" {
		return result, nil
	}
	invalid := fmt.Errorf("CYPHER_PRIVATE_PEERS must map exact HTTPS endpoints to arrays of IP literals")
	var values map[string][]string
	if len(raw) > 65536 || json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return nil, invalid
	}
	for endpoint, ips := range values {
		u, e := url.Parse(endpoint)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || len(ips) == 0 || (u.Path != "" && path.Clean(u.Path) != u.Path) {
			return nil, invalid
		}
		allowed := map[netip.Addr]bool{}
		for _, value := range ips {
			ip, e := netip.ParseAddr(value)
			if e != nil {
				return nil, invalid
			}
			allowed[ip.Unmap()] = true
		}
		result[endpoint] = allowed
	}
	return result, nil
}
func (b *Book) post(ctx context.Context, endpoint, route string, p object, withKey bool) object {
	u := canonical(endpoint)
	approved := b.privatePeers[endpoint]

	tlsConf := &tls.Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, ServerName: u.Hostname()}
	if withKey {
		i := b.identity(b.db)
		key, der := b.currentKey(i)
		tlsConf.NextProtos = []string{peerwire.ClientCertALPN, "http/1.1"}
		tlsConf.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}
		defer clear(key)
	}
	dialer := net.Dialer{Timeout: 4 * time.Second}
	tr := &http.Transport{TLSClientConfig: tlsConf, DisableKeepAlives: true, TLSHandshakeTimeout: 4 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, e := net.SplitHostPort(addr)
			if e != nil {
				return nil, e
			}
			ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if e != nil || len(ips) == 0 {
				return nil, fmt.Errorf("peer unavailable")
			}
			for _, ip := range ips {
				if !publicIP(ip) && !approved[ip.Unmap()] {
					return nil, fmt.Errorf("peer outside allowed addresses")
				}
			}
			var last error
			for _, ip := range ips {
				c, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if e == nil {
					return c, nil
				}
				last = e
			}
			return nil, last
		}}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(endpoint, "/")+"/v1/"+route, bytes.NewReader(encode(p)))
	check(e == nil)
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		unavailable()
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		reject()
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(body) > 1<<20 {
		unavailable()
	}
	return decode(body)
}
func (b *Book) previewReference(ctx context.Context, code string, now int64) object {
	check(len(code) <= 384 && strings.HasPrefix(code, "https://"))
	u, e := url.Parse(code)
	check(e == nil && strings.HasSuffix(u.Path, "/v1/invite") && u.RawQuery == "" && u.User == nil)
	token := u.Fragment
	check(len(unb64(token, 43)) == 32 && u.RawFragment == "")
	u.Fragment = ""
	u.Path = strings.TrimSuffix(u.Path, "/v1/invite")
	check(u.RawPath == "")
	endpoint := u.String()
	canonical(endpoint)
	check(endpoint != b.resource)
	p := b.post(ctx, endpoint, "invite", object{"token": token}, false)
	i, _ := b.verifyOffer(p, now)
	check(strings.TrimRight(text(nested(i, "issuer"), "endpoint"), "/") == endpoint && hmac.Equal([]byte(text(i, "token")), []byte(token)))
	return object{"state": "review_required", "offer": p}
}
