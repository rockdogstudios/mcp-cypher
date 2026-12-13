package presentation

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStyleLoadAndContrastValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	// Empty path returns safe default.
	if s, err := Load(""); err != nil || s != Default() {
		t.Fatalf("default style failed: %v", err)
	}

	// Valid high-contrast local style succeeds and renders a QR.
	valid := write("valid.json", `{"qr_palette":{"paper":"#f8f4ea","ink":"#111611","accent":"#241b16"}}`)
	s, err := Load(valid)
	if err != nil {
		t.Fatalf("valid style rejected: %v", err)
	}
	if png, err := s.Render("https://peer.example/cypher/v1/invite#aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil || len(png) == 0 {
		t.Fatalf("render failed: %v", err)
	}

	// Low-contrast palette, dark paper, unknown fields, and traversal filenames must fail closed.
	for name, body := range map[string]string{
		"low-contrast.json": `{"qr_palette":{"paper":"#f8f4ea","ink":"#888888","accent":"#111611"}}`,
		"dark-paper.json":   `{"qr_palette":{"paper":"#222222","ink":"#ffffff","accent":"#ffffff"}}`,
		"unknown.json":      `{"extra":true}`,
		"traversal.json":    `{"invite_artwork":"../card.png"}`,
		"non-png.json":      `{"welcome_artwork":"welcome.svg"}`,
	} {
		if _, err := Load(write(name, body)); err == nil {
			t.Fatalf("invalid style %s was accepted", name)
		}
	}
}
