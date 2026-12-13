// Disposable independent one-contact Cypher v1 implementation for interoperability tests.
// Owner control is stdin/stdout. Only peer operations are exposed on ephemeral HTTPS.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

type obj = map[string]any

var b64 = base64.RawURLEncoding.Strict()
var denied = errors.New("operation denied")

const invitationLifetime int64 = 3600
const legacyInvitationLifetime int64 = 300

func text(m obj, k string) string  { s, _ := m[k].(string); return s }
func number(m obj, k string) int64 { n, _ := m[k].(float64); return int64(n) }
func instant(i int64) float64      { return float64(i) }
func wire(kind string) obj         { return obj{"version": 1.0, "type": kind} }
func digest(data []byte) string    { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func identifier() string {
	p := make([]byte, 32)
	if _, e := rand.Read(p); e != nil {
		panic(e)
	}
	return b64.EncodeToString(p)
}
func clone(v obj) obj {
	r := obj{}
	for k, x := range v {
		r[k] = x
	}
	return r
}
func encoded(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}

type state struct {
	Self, Peer, Registration, LatestRotation, SentRotation, Pending, Profile obj
	OfferDigest, LastClaimDigest, RID, Phase, TokenHash, Note                string
	CreatedAt, Deadline, Revision                                            int64
	Inbox, Changes                                                           map[string]obj
}

func (s *state) offerCreatedAt() int64 {
	if s.CreatedAt == 0 {
		// Old disposable peer state had only a five-minute deadline.
		return s.Deadline - legacyInvitationLifetime
	}
	return s.CreatedAt
}

type peer struct {
	mu   sync.Mutex
	dir  string
	root *x509.CertPool
	s    state
}

func (p *peer) save() error {
	path := filepath.Join(p.dir, "state.json")
	if err := os.WriteFile(path+".new", encoded(p.s), 0600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
func (p *peer) keys(version int64) (ed25519.PrivateKey, []byte, error) {
	prefix := filepath.Join(p.dir, fmt.Sprintf("peer-%d", version))
	pair, err := tls.LoadX509KeyPair(prefix+".pem", prefix+".key")
	if err != nil {
		return nil, nil, err
	}
	k, ok := pair.PrivateKey.(ed25519.PrivateKey)
	if !ok {
		return nil, nil, denied
	}
	return k, pair.Certificate[0], nil
}
func validateLeaf(identity obj, cert string) (ed25519.PublicKey, []byte, error) {
	der, err := b64.DecodeString(cert)
	if err != nil {
		return nil, nil, denied
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, denied
	}
	pub, ok := leaf.PublicKey.(ed25519.PublicKey)
	u, err := url.Parse(text(identity, "endpoint"))
	now := time.Now()
	if !ok || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		leaf.IsCA || !leaf.BasicConstraintsValid || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) ||
		!bytes.Equal(leaf.RawIssuer, leaf.RawSubject) || text(identity, "public_key") != b64.EncodeToString(pub) ||
		leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil {
		return nil, nil, denied
	}
	for _, usage := range leaf.ExtKeyUsage {
		if usage == x509.ExtKeyUsageClientAuth {
			return pub, der, nil
		}
	}
	return nil, nil, denied
}
func claims(i obj, der []byte, rid, aud string) obj {
	return obj{"iss": i["id"], "aud": aud, "identity": i, "relationship_id": rid, "certificate_sha256": digest(der)}
}
func sign(key ed25519.PrivateKey, typ string, c obj) string {
	head := b64.EncodeToString(encoded(obj{"alg": "EdDSA", "typ": typ}))
	input := head + "." + b64.EncodeToString(encoded(c))
	return input + "." + b64.EncodeToString(ed25519.Sign(key, []byte(input)))
}
func verify(pub ed25519.PublicKey, typ, token string, c obj) bool {
	part := strings.Split(token, ".")
	if len(part) != 3 || len(pub) != ed25519.PublicKeySize {
		return false
	}
	head, e := b64.DecodeString(part[0])
	body, f := b64.DecodeString(part[1])
	sig, g := b64.DecodeString(part[2])
	h, herr := strictObject(head)
	actual, cerr := strictObject(body)
	return e == nil && f == nil && g == nil && ed25519.Verify(pub, []byte(part[0]+"."+part[1]), sig) &&
		herr == nil && reflect.DeepEqual(h, obj{"alg": "EdDSA", "typ": typ}) &&
		cerr == nil && reflect.DeepEqual(actual, c)
}
func (p *peer) invitation() (obj, error) {
	s := &p.s
	if s.Phase != "" {
		return nil, denied
	}
	key, der, e := p.keys(number(s.Self, "key_version"))
	if e != nil {
		return nil, e
	}
	now := time.Now().Unix()
	rid, token := identifier(), identifier()
	i := wire("invitation")
	i["id"], i["issuer"], i["token"], i["created_at"], i["expires_at"] = rid, s.Self, token, instant(now), instant(now+invitationLifetime)
	c := claims(s.Self, der, rid, text(s.Self, "id"))
	c["created_at"], c["expires_at"], c["token_sha256"] = i["created_at"], i["expires_at"], digest([]byte(token))
	o := wire("enrollment_offer")
	o["invitation"], o["certificate"], o["proof"] = i, b64.EncodeToString(der), sign(key, "cypher-offer-v1", c)
	s.Phase, s.RID, s.CreatedAt, s.Deadline, s.TokenHash = "offered", rid, now, now+invitationLifetime, text(c, "token_sha256")
	return o, p.save()
}
func (p *peer) takeOffer(o obj) (obj, error) {
	if !defs["enrollment_offer"].accepts(o) {
		return nil, denied
	}
	s := &p.s
	i, _ := o["invitation"].(obj)
	who, _ := i["issuer"].(obj)
	pub, der, e := validateLeaf(who, text(o, "certificate"))
	if e != nil {
		return nil, e
	}
	rid, token := text(i, "id"), text(i, "token")
	now := time.Now().Unix()
	retry := s.Phase == "requested" && s.OfferDigest == digest(encoded(o))
	lifetime := number(i, "expires_at") - number(i, "created_at")
	if (s.Phase != "" && !retry) || text(who, "id") == text(s.Self, "id") || (lifetime != invitationLifetime && lifetime != legacyInvitationLifetime) ||
		now < number(i, "created_at") || now >= number(i, "expires_at") {
		return nil, denied
	}
	c := claims(who, der, rid, text(who, "id"))
	c["created_at"], c["expires_at"], c["token_sha256"] = i["created_at"], i["expires_at"], digest([]byte(token))
	if !verify(pub, "cypher-offer-v1", text(o, "proof"), c) {
		return nil, denied
	}
	key, own, e := p.keys(number(s.Self, "key_version"))
	if e != nil {
		return nil, e
	}
	proof := claims(s.Self, own, rid, text(who, "id"))
	proof["token_sha256"] = c["token_sha256"]
	claim := wire("enrollment_claim")
	claim["identity"], claim["relationship_id"], claim["token"], claim["certificate"], claim["proof"] = s.Self, rid, token, b64.EncodeToString(own), sign(key, "cypher-claim-v1", proof)
	s.Peer, s.RID, s.Phase, s.OfferDigest = who, rid, "requested", digest(encoded(o))
	return claim, p.save()
}
func (p *peer) handle(route string, m obj, leaf *x509.Certificate) (obj, error) {
	kind, ok := map[string]string{"messages": "message", "registrations": "relationship", "claims": "enrollment_claim", "profiles": "profile_change", "rotations": "key_rotation"}[route]
	if !ok || !defs[kind].accepts(m) {
		return nil, denied
	}
	s := &p.s
	rid := text(m, "relationship_id")
	if route == "claims" {
		who, _ := m["identity"].(obj)
		pub, der, e := validateLeaf(who, text(m, "certificate"))
		if e != nil {
			return nil, e
		}
		tokenHash := digest([]byte(text(m, "token")))
		c := claims(who, der, rid, text(s.Self, "id"))
		c["token_sha256"] = tokenHash
		now := time.Now().Unix()
		if (s.Phase != "offered" && s.Phase != "claimed") || rid != s.RID || now < s.offerCreatedAt() || now >= s.Deadline || tokenHash != s.TokenHash ||
			text(who, "id") == text(s.Self, "id") || !verify(pub, "cypher-claim-v1", text(m, "proof"), c) {
			return nil, denied
		}
		h := digest(encoded(m))
		if s.Phase == "claimed" && h != s.LastClaimDigest {
			return nil, denied
		}
		s.Peer, s.Phase, s.LastClaimDigest = who, "claimed", h
		return obj{"relationship_id": rid, "state": "claimed"}, p.save()
	}
	if route == "rotations" {
		after, _ := m["identity"].(obj)
		pub, der, e := validateLeaf(after, text(m, "certificate"))
		if e != nil {
			return nil, e
		}
		if s.Phase != "active" || rid != s.RID || text(after, "id") != text(s.Peer, "id") || text(after, "endpoint") != text(s.Peer, "endpoint") {
			return nil, denied
		}
		reply := obj{"relationship_id": rid, "key_version": after["key_version"]}
		if reflect.DeepEqual(s.LatestRotation, m) {
			return reply, nil
		}
		prev, e := b64.DecodeString(text(m, "previous_key"))
		c := claims(after, der, rid, text(s.Self, "id"))
		c["previous_key"], c["previous_version"] = m["previous_key"], m["previous_version"]
		if e != nil || m["previous_key"] != s.Peer["public_key"] || m["previous_version"] != s.Peer["key_version"] || number(after, "key_version") != number(s.Peer, "key_version")+1 ||
			after["public_key"] == s.Peer["public_key"] || !verify(prev, "cypher-rotate-old-v1", text(m, "previous_proof"), c) || !verify(pub, "cypher-rotate-new-v1", text(m, "next_proof"), c) {
			return nil, denied
		}
		s.Peer, s.LatestRotation = after, m
		return reply, p.save()
	}
	if leaf == nil {
		return nil, denied
	}
	if _, _, e := validateLeaf(s.Peer, b64.EncodeToString(leaf.Raw)); e != nil {
		return nil, e
	}
	if route == "registrations" {
		if text(m, "id") != s.RID || text(m, "type") != "relationship" || s.Phase == "blocked" {
			return nil, denied
		}
		reg := clone(m)
		reg["phase"] = "register"
		if s.Registration != nil && !reflect.DeepEqual(reg, s.Registration) {
			return nil, denied
		}
		switch text(m, "phase") {
		case "register":
			if (s.Phase != "requested" && s.Phase != "active") || m["issuer_id"] != s.Peer["id"] || m["claimant_id"] != s.Self["id"] {
				return nil, denied
			}
			s.Registration, s.Phase = reg, "active"
			ack := clone(m)
			ack["phase"] = "registered"
			return ack, p.save()
		case "registered":
			if (s.Phase != "approved" && s.Phase != "active") || s.Registration == nil || m["issuer_id"] != s.Self["id"] || m["claimant_id"] != s.Peer["id"] {
				return nil, denied
			}
			s.Phase = "active"
			return obj{"relationship_id": s.RID, "state": "active"}, p.save()
		}
		return nil, denied
	}
	if s.Phase != "active" || rid != s.RID {
		return nil, denied
	}
	switch route {
	case "messages":
		if text(m, "type") != "message" || m["sender_id"] != s.Peer["id"] || m["recipient_id"] != s.Self["id"] {
			return nil, denied
		}
		id := text(m, "id")
		if prior := s.Inbox[id]; prior != nil && !reflect.DeepEqual(prior, m) {
			return nil, denied
		}
		s.Inbox[id] = m
		ack := wire("ack")
		ack["message_id"], ack["relationship_id"], ack["sender_id"], ack["recipient_id"], ack["status"] = id, rid, s.Self["id"], s.Peer["id"], "received"
		return ack, p.save()
	case "profiles":
		if text(m, "type") != "profile_change" || (s.Registration["issuer_id"] == s.Self["id"] && m["actor_id"] != s.Peer["id"]) {
			return nil, denied
		}
		return p.profile(m)
	}
	return nil, denied
}
func (p *peer) profile(m obj) (obj, error) {
	s := &p.s
	id := text(m, "id")
	if prior := s.Changes[id]; prior != nil {
		if reflect.DeepEqual(m, prior) {
			return m, nil
		}
		return nil, denied
	}
	if number(m, "base_revision") != s.Revision || (m["actor_id"] != s.Self["id"] && m["actor_id"] != s.Peer["id"]) {
		return nil, denied
	}
	s.Profile, s.Changes[id] = m, m
	s.Revision++
	return m, p.save()
}
func (p *peer) post(route string, m obj, clientIdentity bool) (obj, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: p.root}
	if clientIdentity {
		prefix := filepath.Join(p.dir, fmt.Sprintf("peer-%d", number(p.s.Self, "key_version")))
		pair, e := tls.LoadX509KeyPair(prefix+".pem", prefix+".key")
		if e != nil {
			return nil, e
		}
		cfg.NextProtos = []string{"cypher-peer/1", "http/1.1"}
		cfg.Certificates = []tls.Certificate{pair}
	}
	tr := &http.Transport{TLSClientConfig: cfg}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Post(text(p.s.Peer, "endpoint")+"/v1/"+route, "application/json", bytes.NewReader(encoded(m)))
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("peer returned %d", res.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return nil, denied
	}
	return strictObject(raw)
}
func (p *peer) owner(op string, m obj) (obj, error) {
	s := &p.s
	switch op {
	case "identity":
		return s.Self, nil
	case "offer":
		return p.invitation()
	case "claim":
		claim, e := p.takeOffer(m)
		if e != nil {
			return nil, e
		}
		return p.post("claims", claim, false)
	case "approve":
		if s.Phase != "claimed" && s.Phase != "approved" {
			return nil, denied
		}
		if s.Phase == "claimed" {
			if now := time.Now().Unix(); now < s.offerCreatedAt() || now >= s.Deadline || !reflect.DeepEqual(m, s.Peer) {
				return nil, denied
			}
			reg := wire("relationship")
			reg["id"], reg["issuer_id"], reg["claimant_id"], reg["phase"], reg["name"], reg["description"] = s.RID, s.Self["id"], s.Peer["id"], "register", s.Self["name"], s.Self["description"]
			s.Registration, s.Phase = reg, "approved"
			if e := p.save(); e != nil {
				return nil, e
			}
		}
		return p.post("registrations", s.Registration, true)
	case "return-registration":
		ack := clone(s.Registration)
		ack["phase"] = "registered"
		return p.post("registrations", ack, true)
	case "send", "retry":
		if s.Phase != "active" {
			return nil, denied
		}
		if op == "send" {
			if s.Pending != nil {
				return nil, denied
			}
			msg := wire("message")
			msg["id"], msg["relationship_id"], msg["sender_id"], msg["recipient_id"], msg["body"], msg["created_at"] = identifier(), s.RID, s.Self["id"], s.Peer["id"], m["body"], instant(time.Now().Unix())
			s.Pending = msg
			if e := p.save(); e != nil {
				return nil, e
			}
		}
		if s.Pending == nil {
			return nil, denied
		}
		ack, e := p.post("messages", s.Pending, true)
		if e != nil {
			return nil, e
		}
		expected := wire("ack")
		expected["relationship_id"], expected["message_id"], expected["sender_id"], expected["recipient_id"], expected["status"] = s.RID, s.Pending["id"], s.Peer["id"], s.Self["id"], "received"
		if !reflect.DeepEqual(ack, expected) {
			return nil, denied
		}
		s.Pending = nil
		return ack, p.save()
	case "profile":
		if s.Phase != "active" {
			return nil, denied
		}
		change := wire("profile_change")
		change["id"], change["relationship_id"], change["actor_id"], change["base_revision"], change["name"], change["description"] = identifier(), s.RID, s.Self["id"], instant(s.Revision), m["name"], m["description"]
		if s.Registration["issuer_id"] == s.Self["id"] {
			if _, e := p.profile(change); e != nil {
				return nil, e
			}
		}
		accepted, e := p.post("profiles", change, true)
		if e != nil || !reflect.DeepEqual(accepted, change) {
			return nil, denied
		}
		return p.profile(accepted)
	case "rotate":
		if s.Phase != "active" {
			return nil, denied
		}
		version := number(s.Self, "key_version")
		old, _, e := p.keys(version)
		if e != nil {
			return nil, e
		}
		next, der, e := p.keys(version + 1)
		if e != nil {
			return nil, e
		}
		after := clone(s.Self)
		after["key_version"], after["public_key"] = instant(version+1), b64.EncodeToString(next.Public().(ed25519.PublicKey))
		c := claims(after, der, s.RID, text(s.Peer, "id"))
		c["previous_key"], c["previous_version"] = s.Self["public_key"], s.Self["key_version"]
		notice := wire("key_rotation")
		notice["relationship_id"], notice["identity"], notice["certificate"], notice["previous_key"], notice["previous_version"] = s.RID, after, b64.EncodeToString(der), s.Self["public_key"], s.Self["key_version"]
		notice["previous_proof"], notice["next_proof"] = sign(old, "cypher-rotate-old-v1", c), sign(next, "cypher-rotate-new-v1", c)
		s.Self, s.SentRotation = after, notice
		if e = p.save(); e != nil {
			return nil, e
		}
		return p.post("rotations", notice, false)
	case "note":
		s.Note = text(m, "text")
		return obj{"state": "saved"}, p.save()
	case "block":
		s.Phase = "blocked"
		return obj{"state": "blocked"}, p.save()
	}
	return nil, denied
}

func main() {
	if err := loadSchema(os.Args[3]); err != nil {
		panic(err)
	}
	dir := os.Args[1]
	addr := os.Args[2]
	cert, e := tls.LoadX509KeyPair(filepath.Join(dir, "service.pem"), filepath.Join(dir, "service.key"))
	if e != nil {
		panic(e)
	}
	trust, e := os.ReadFile(filepath.Join(dir, "trusted-service.pem"))
	if e != nil {
		panic(e)
	}
	root := x509.NewCertPool()
	if !root.AppendCertsFromPEM(trust) {
		panic("bad roots")
	}
	listener, e := net.Listen("tcp", addr)
	if e != nil {
		panic(e)
	}
	addr = listener.Addr().String()
	p := &peer{dir: dir, root: root}
	data, e := os.ReadFile(filepath.Join(dir, "state.json"))
	if e == nil {
		if e = json.Unmarshal(data, &p.s); e != nil {
			panic(e)
		}
		if text(p.s.Self, "endpoint") != "https://"+addr+"/cypher" {
			panic("endpoint changed")
		}
	} else if os.IsNotExist(e) {
		key, _, e := p.keys(1)
		if e != nil {
			panic(e)
		}
		self := wire("identity")
		self["id"], self["name"], self["description"], self["endpoint"], self["public_key"], self["key_version"] = identifier(), "Robin", "Radio producer", "https://"+addr+"/cypher", b64.EncodeToString(key.Public().(ed25519.PublicKey)), 1.0
		p.s = state{Self: self, Inbox: map[string]obj{}, Changes: map[string]obj{}, Revision: 1}
		if e := p.save(); e != nil {
			panic(e)
		}
	} else {
		panic(e)
	}
	svc := http.Server{ReadHeaderTimeout: 3 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequestClientCert, SessionTicketsDisabled: true},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			m, parseErr := strictObject(raw)
			if r.Method != "POST" || !strings.HasPrefix(r.URL.Path, "/cypher/v1/") || readErr != nil || parseErr != nil {
				http.Error(w, "invalid", 400)
				return
			}
			var leaf *x509.Certificate
			if len(r.TLS.PeerCertificates) == 1 {
				leaf = r.TLS.PeerCertificates[0]
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			out, e := p.handle(strings.TrimPrefix(r.URL.Path, "/cypher/v1/"), m, leaf)
			if e != nil {
				http.Error(w, "denied", 403)
				return
			}
			json.NewEncoder(w).Encode(out)
		})}
	go svc.ServeTLS(listener, "", "")
	out := json.NewEncoder(os.Stdout)
	out.Encode(p.s.Self)
	dec := json.NewDecoder(os.Stdin)
	for {
		var cmd struct {
			Op   string
			Data obj
		}
		if dec.Decode(&cmd) != nil {
			break
		}
		p.mu.Lock()
		v, e := p.owner(cmd.Op, cmd.Data)
		p.mu.Unlock()
		if e != nil {
			out.Encode(obj{"error": e.Error()})
		} else {
			out.Encode(v)
		}
	}
	svc.Close()
}
