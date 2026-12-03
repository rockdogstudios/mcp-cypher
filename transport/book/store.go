// Package book is the native, independently rebuilt Cypher correspondence engine.
// It owns no authorization server, network directory or external storage.
package book

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	sqlite "github.com/mattn/go-sqlite3"
	schema "github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/cases"
)

type object = map[string]any
type Credential func(string) ([]byte, error)
type failure struct{ code int }

func reject()      { panic(failure{400}) }
func deny()        { panic(failure{403}) }
func unavailable() { panic(failure{503}) }
func check(ok bool) {
	if !ok {
		reject()
	}
}
func must(err error) {
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			reject()
		}
		unavailable()
	}
}
func text(o object, k string) string {
	switch v := o[k].(type) {
	case string:
		return v
	case []byte:
		return string(v)
	}
	return ""
}
func number(o object, k string) int64 {
	switch v := o[k].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		if v == float64(int64(v)) {
			return int64(v)
		}
	case json.Number:
		n, e := v.Int64()
		if e == nil {
			return n
		}
	}
	return -1
}
func nested(o object, k string) object { v, ok := o[k].(map[string]any); check(ok); return v }
func blob(o object, k string) []byte {
	v, ok := o[k].([]byte)
	if ok {
		return v
	}
	return []byte(text(o, k))
}
func packet(kind string) object { return object{"version": 1, "type": kind} }
func copyObject(o object) object {
	x := object{}
	for k, v := range o {
		x[k] = v
	}
	return x
}
func encode(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	must(e.Encode(v))
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
func parse(raw []byte) (object, error) {
	if !json.Valid(raw) {
		return nil, errors.New("invalid JSON")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value func(int) (any, error)
	value = func(depth int) (any, error) {
		if depth > 64 {
			return nil, errors.New("JSON depth")
		}
		t, e := d.Token()
		if e != nil {
			return nil, e
		}
		switch t {
		case json.Delim('{'):
			o := object{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return nil, e
				}
				name, ok := k.(string)
				if !ok {
					return nil, errors.New("invalid key")
				}
				if _, ok = o[name]; ok {
					return nil, errors.New("duplicate key")
				}
				v, e := value(depth + 1)
				if e != nil {
					return nil, e
				}
				o[name] = v
			}
			_, e = d.Token()
			return o, e
		case json.Delim('['):
			a := []any{}
			for d.More() {
				v, e := value(depth + 1)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			_, e = d.Token()
			return a, e
		default:
			return t, nil
		}
	}
	v, e := value(0)
	if e != nil {
		return nil, e
	}
	o, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("object required")
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, errors.New("trailing input")
	}
	return o, nil
}
func decode(raw []byte) object {
	o, e := parse(raw)
	if e != nil {
		reject()
	}
	return o
}
func same(a, b any) bool { return bytes.Equal(encode(a), encode(b)) }
func randomID(n int) string {
	b := make([]byte, n)
	_, e := rand.Read(b)
	must(e)
	return base64.RawURLEncoding.EncodeToString(b)
}
func hash(b []byte) []byte    { h := sha256.Sum256(b); return h[:] }
func hexhash(b []byte) string { return hex.EncodeToString(hash(b)) }
func unix() int64             { return time.Now().Unix() }

type query interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
}

func exec(q query, s string, a ...any) int64 {
	r, e := q.Exec(s, a...)
	must(e)
	n, e := r.RowsAffected()
	must(e)
	return n
}
func rows(q query, s string, a ...any) []object {
	r, e := q.Query(s, a...)
	must(e)
	defer r.Close()
	columns, e := r.Columns()
	must(e)
	out := []object{}
	for r.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		must(r.Scan(ptrs...))
		o := object{}
		for i, k := range columns {
			o[k] = values[i]
		}
		out = append(out, o)
	}
	must(r.Err())
	return out
}
func one(q query, s string, a ...any) object {
	r := rows(q, s, a...)
	if len(r) == 0 {
		return nil
	}
	return r[0]
}
func required(q query, s string, a ...any) object { r := one(q, s, a...); check(r != nil); return r }

type Book struct {
	db                          *sql.DB
	lock                        *os.File
	owner                       string
	resource                    string
	credentials                 Credential
	wire, references, migration *schema.Schema
	resourceDir                 string
	capacity                    chan struct{}
	privatePeers                map[string]map[netip.Addr]bool
	eventMu                     sync.Mutex
	eventChanged                chan struct{}
}

func (b *Book) Close() {
	if b.db != nil {
		b.db.Close()
	}
	if b.lock != nil {
		b.lock.Close()
	}
}
func (b *Book) tx(fn func(*sql.Tx) object) object {
	t, e := b.db.BeginTx(context.Background(), nil)
	must(e)
	defer t.Rollback()
	out := fn(t)
	must(t.Commit())
	b.notifyEventChanges()
	return out
}
func (b *Book) identity(q query) object {
	i := required(q, "SELECT id,name,description,endpoint,public_key,key_version FROM identity WHERE id=?", b.owner)
	i["version"] = 1
	i["type"] = "identity"
	return i
}
func (b *Book) validate(o object, kind string) {
	check(text(o, "type") == kind)
	s := b.wire
	if strings.HasPrefix(kind, "reference_") {
		s = b.references
	} else if kind == "endpoint_migration" {
		s = b.migration
	}
	if s.Validate(o) != nil {
		reject()
	}
}
func compile(root, filename string) (*schema.Schema, error) {
	path := filepath.Join(root, "protocol", "v1", filename)
	raw, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var v any
	if e = json.Unmarshal(raw, &v); e != nil {
		return nil, e
	}
	c := schema.NewCompiler()
	c.DefaultDraft(schema.Draft2020)
	c.AssertFormat()
	if e = c.AddResource(path, v); e != nil {
		return nil, e
	}
	return c.Compile(path)
}
func privatePath(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("absolute private path required")
	}
	for _, p := range []string{filepath.Dir(path), path} {
		i, e := os.Lstat(p)
		if e != nil {
			return e
		}
		st, ok := i.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != uint32(os.Geteuid()) || i.Mode().Perm()&0077 != 0 {
			return errors.New("private owned path required")
		}
		if p == path {
			if !i.Mode().IsRegular() || st.Nlink != 1 {
				return errors.New("private regular database required")
			}
		} else if !i.IsDir() {
			return errors.New("private directory required")
		}
	}
	return nil
}
func database(path string, key []byte, create bool) (*sql.DB, *os.File, error) {
	if len(key) != 32 {
		return nil, nil, errors.New("owner-storage-key must contain 32 bytes")
	}
	if e := privatePath(path); e != nil {
		return nil, nil, e
	}
	f, e := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, nil, errors.New("owner database already in use")
	}
	info, e := f.Stat()
	if e != nil {
		f.Close()
		return nil, nil, e
	}
	if create && info.Size() != 0 || !create && info.Size() < 16 {
		f.Close()
		return nil, nil, errors.New("invalid database state")
	}
	if !create {
		head := make([]byte, 16)
		if _, e = f.ReadAt(head, 0); e != nil || string(head) == "SQLite format 3\x00" {
			f.Close()
			return nil, nil, errors.New("encrypted owner database required")
		}
	}
	keyHex := hex.EncodeToString(key)
	driver := "cypher-native-" + randomID(12)
	sql.Register(driver, &sqlite.SQLiteDriver{
		BeforePragmas: func(c *sqlite.SQLiteConn) error {
			// Key before the driver's first database-page operation.
			if _, e := c.Exec("PRAGMA key=\"x'"+keyHex+"'\"", nil); e != nil {
				return e
			}
			_, e := c.Exec("PRAGMA cipher_log_level=NONE", nil)
			return e
		},
		ConnectHook: func(c *sqlite.SQLiteConn) error {
			for _, s := range []string{"PRAGMA cipher_memory_security=ON", "PRAGMA temp_store=MEMORY", "PRAGMA mmap_size=0", "PRAGMA synchronous=FULL", "PRAGMA foreign_keys=ON"} {
				if _, e := c.Exec(s, nil); e != nil {
					return e
				}
			}
			return c.RegisterFunc("fold", func(s string) string { return cases.Fold().String(s) }, true)
		}})

	u := url.URL{Scheme: "file", Path: path}
	d, e := sql.Open(driver, u.String()+"?mode=rw&_txlock=immediate&_busy_timeout=5000")
	if e != nil {
		f.Close()
		return nil, nil, e
	}
	d.SetMaxOpenConns(4)
	d.SetMaxIdleConns(2)
	var version string
	var temp int
	if e = d.QueryRow("PRAGMA cipher_version").Scan(&version); e != nil || version != "4.20.0 community" {
		d.Close()
		f.Close()
		return nil, nil, errors.New("reviewed SQLCipher engine required")
	}
	if e = d.QueryRow("PRAGMA temp_store").Scan(&temp); e != nil || temp != 2 {
		d.Close()
		f.Close()
		return nil, nil, errors.New("memory-only temp storage required")
	}
	var count int
	if e = d.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&count); e != nil {
		d.Close()
		f.Close()
		return nil, nil, errors.New("encrypted database unavailable")
	}
	return d, f, nil
}

func Open(path, owner, resource, root, resourceDir string, credential Credential) (*Book, error) {
	peers, e := parsePrivatePeers(os.Getenv("CYPHER_PRIVATE_PEERS"))
	if e != nil {
		return nil, e
	}
	key, e := credential("owner-storage-key")
	if e != nil {
		return nil, e
	}
	db, lock, e := database(path, key, false)
	clear(key)
	if e != nil {
		return nil, e
	}
	b := &Book{db: db, lock: lock, owner: owner, resource: resource, credentials: credential, resourceDir: resourceDir, capacity: make(chan struct{}, 16), privatePeers: peers}
	success := false
	defer func() {
		if !success {
			b.Close()
		}
	}()
	if b.wire, e = compile(root, "wire.schema.json"); e != nil {
		return nil, e
	}
	if b.references, e = compile(root, "references-v1.schema.json"); e != nil {
		return nil, e
	}
	if b.migration, e = compile(root, "endpoint-migration-v1.schema.json"); e != nil {
		return nil, e
	}
	var n int
	if e = db.QueryRow("SELECT count(*) FROM identity").Scan(&n); e != nil || n != 1 {
		return nil, errors.New("exactly one local identity required")
	}
	if e = db.QueryRow("SELECT count(*) FROM identity WHERE id=? AND endpoint=?", owner, resource).Scan(&n); e != nil || n != 1 {
		return nil, errors.New("owner/resource does not match existing identity")
	}
	if e = migrateInvitationLifetime(db, root); e != nil {
		return nil, e
	}
	if e = migrateEvents(db, root); e != nil {
		return nil, e
	}
	success = true
	return b, nil
}

// Initialize creates only a new encrypted installation. Existing paths never change.
func Initialize(path, resource, name, description, root string, credential Credential) (result object, err error) {
	defer func() {
		if recover() != nil {
			result = nil
			err = errors.New("initialization failed")
		}
	}()
	if !filepath.IsAbs(path) {
		return nil, errors.New("absolute path required")
	}
	parent, e := os.Lstat(filepath.Dir(path))
	if e != nil || !parent.IsDir() || parent.Mode().Perm()&0077 != 0 || parent.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, errors.New("private owned state directory required")
	}
	if _, e := os.Lstat(path); e == nil || !os.IsNotExist(e) {
		return nil, errors.New("destination must not exist")
	}
	dir, e := os.MkdirTemp(filepath.Dir(path), ".cypher-init-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(dir)
	stage := filepath.Join(dir, "owner.sqlite")
	f, e := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	f.Close()
	key, e := credential("owner-storage-key")
	if e != nil {
		return nil, e
	}
	db, lock, e := database(stage, key, true)
	clear(key)
	if e != nil {
		return nil, e
	}
	defer db.Close()
	defer lock.Close()
	db.SetMaxOpenConns(1)
	wire, e := compile(root, "wire.schema.json")
	if e != nil {
		return nil, e
	}
	b := &Book{db: db, wire: wire, credentials: credential, owner: randomID(24), resource: resource}
	signing, der := b.readKey(1)
	identity := object{"version": 1, "type": "identity", "id": b.owner, "name": name, "description": description, "endpoint": resource, "public_key": base64.RawURLEncoding.EncodeToString(signing.Public().(ed25519.PublicKey)), "key_version": 1}
	// Signing key and certificate are verified before any identity is written.
	b.validate(identity, "identity")
	check(strings.TrimSpace(name) != "" && strings.TrimSpace(description) != "")
	verifyLeaf(identity, der, unix())
	for _, file := range []string{"reference-v1.sql", "key-lifecycle-v1.sql", "inbox-v1.sql", "black-book-v1.sql", "invitation-ref-v1.sql", "endpoint-migration-v1.sql"} {
		raw, e := os.ReadFile(filepath.Join(root, "schema", file))
		if e != nil {
			return nil, e
		}
		if file == "reference-v1.sql" {
			_, e = db.Exec(string(raw))
			if e != nil {
				return nil, e
			}
			_, e = db.Exec("INSERT INTO identity VALUES(?,?,?,?,?,?)", b.owner, name, description, resource, identity["public_key"], 1)
			if e != nil {
				return nil, e
			}
			continue
		}
		if file == "black-book-v1.sql" {
			_, e = db.Exec("PRAGMA foreign_keys=OFF")
			if e != nil {
				return nil, e
			}
		}
		if _, e = db.Exec(string(raw)); e != nil {
			return nil, e
		}
		if file == "black-book-v1.sql" {
			_, e = db.Exec("PRAGMA foreign_keys=ON")
			if e != nil {
				return nil, e
			}
		}
	}
	if e = migrateEvents(db, root); e != nil {
		return nil, e
	}
	db.Close()
	lock.Close()
	if e = os.Link(stage, path); e != nil {
		return nil, e
	}
	return identity, nil
}
