package transport

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
)

// The private client is an opt-in embedded owner surface over the existing
// registry. It never mints agent tokens or creates another business API.
//
//go:embed book/dist/*
var bookAssets embed.FS

const bookPath = "/oauth/book"

func (g *Gateway) serveBook(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Permissions-Policy", "camera=(self), microphone=()")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if g.owner.embedded == nil {
		http.Error(w, "owner authority unavailable", 503)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "invalid endpoint", 400)
		return
	}
	csrf, expires, ok := g.owner.embedded.BookSession(r)
	if !ok {
		if r.Method == http.MethodGet && r.URL.Path == bookPath {
			http.Redirect(w, r, "/oauth/owner", http.StatusSeeOther)
		} else {
			http.Error(w, "owner sign-in required", 401)
		}
		return
	}
	if r.Method == http.MethodGet {
		name := strings.TrimPrefix(r.URL.Path, bookPath+"/")
		switch r.URL.Path {
		case bookPath, bookPath + "/":
			name = "index.html"
		case bookPath + "/session":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"csrf": csrf, "expires_at": expires})
			return
		}
		// Only exact compiled asset names are exposed; no file-directory serving.
		if name != "index.html" && name != "app.js" && name != "style.css" && name != "index.css" {
			http.NotFound(w, r)
			return
		}
		b, err := bookAssets.ReadFile("book/dist/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		ct := mime.TypeByExtension(name[strings.LastIndexByte(name, '.'):])
		if ct == "" {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Write(b)
		return
	}
	op, route := strings.CutPrefix(r.URL.Path, bookPath+"/operations/")
	if r.Method != http.MethodPost || !route || r.Header.Get("Origin") != "https://"+g.host || subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-Cypher-CSRF"))) != 1 {
		http.Error(w, "verified same-origin owner action required", 403)
		return
	}
	if _, ok := ownerTools[op]; !ok {
		http.NotFound(w, r)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		http.Error(w, "JSON required", 415)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "invalid request size", 413)
		return
	}
	status, reply := g.dispatch(r.Context(), "owner/"+op, body, nil)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(reply)
}
