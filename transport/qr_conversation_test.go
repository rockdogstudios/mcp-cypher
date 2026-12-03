package transport

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"math/rand"
	"os/exec"
	"strings"
	"testing"
)

func TestInvitationConversationWidths(t *testing.T) {
	renderer, err := exec.LookPath("rsvg-convert")
	if err != nil {
		t.Skip("optional conversation rasterizer unavailable")
	}
	// Reproducible inert representative density. No signed offer or credentials.
	random := rand.New(rand.NewSource(28))
	for _, n := range []int{1100, 1220, 1500, 1700} {
		data := make([]byte, n)
		if _, err := random.Read(data); err != nil {
			t.Fatal(err)
		}
		code := invitationPrefix + base64.RawURLEncoding.EncodeToString(data)
		checkConversationWidths(t, renderer, code)
	}
	for _, path := range []string{"/cypher", "/personal/mcp", "/" + strings.Repeat("x", 120), "/cypher", "/cypher", "/cypher", "/cypher", "/cypher"} {
		data := make([]byte, 32)
		if _, err := random.Read(data); err != nil {
			t.Fatal(err)
		}
		code := "https://cypher.example" + path + "/v1/invite#" + base64.RawURLEncoding.EncodeToString(data)
		checkConversationWidths(t, renderer, code)
	}
}

func checkConversationWidths(t *testing.T, renderer, code string) {
	card, err := renderInvitationCard(code)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{768, 780, 390} {
		h := (w*cardHeight + cardWidth/2) / cardWidth
		svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 975 2000"><image width="975" height="2000" href="data:image/png;base64,%s"/></svg>`, w, h, base64.StdEncoding.EncodeToString(card))
		cmd := exec.Command(renderer, "--format=png")
		cmd.Stdin = bytes.NewBufferString(svg)
		res, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := scanInvitationImage(base64.StdEncoding.EncodeToString(res))
		if err != nil || decoded != code {
			t.Errorf("inert card %d characters at %dx%d: %v", len(code), w, h, err)
		}
	}
}
