package transport

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"math/rand"
	"testing"
)

func TestInvitationCardDeterminism(t *testing.T) {
	// Dense but inert synthetic content; never an identity or live offer.
	random := rand.New(rand.NewSource(21))
	data := make([]byte, 1220)
	if _, err := random.Read(data); err != nil {
		t.Fatal(err)
	}
	code := invitationPrefix + base64.RawURLEncoding.EncodeToString(data)
	card, err := renderInvitationCard(code)
	if err != nil {
		t.Fatal(err)
	}
	card2, err := renderInvitationCard(code)
	if err != nil || !bytes.Equal(card, card2) {
		t.Fatal("card rendering was not deterministic")
	}
	img, err := png.DecodeConfig(bytes.NewReader(card))
	if err != nil || img.Width != 975 || img.Height != 1150 {
		t.Fatal("unexpected card dimensions")
	}
	decoded, err := scanInvitationImage(base64.StdEncoding.EncodeToString(card))
	if err != nil || decoded != code {
		t.Fatal("card did not decode to original inert payload", err)
	}
}

func TestInvitationDisplayRoundTrip(t *testing.T) {
	// Exact bytes and duplicate-member handling stay with the strict backend.
	offer := []byte(`{"version":1,"type":"enrollment_offer","invitation":{"id":"synthetic"}}`)
	code, err := invitationCode(offer)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeInvitationCode(code)
	if err != nil || !bytes.Equal(decoded, offer) {
		t.Fatal("display encoding changed the offer", err)
	}
	fromText, err := decodeInvitationCode(string(offer))
	if err != nil || !bytes.Equal(fromText, offer) {
		t.Fatal("portable fallback changed the offer", err)
	}
	if _, _, err := invitationInput([]byte(`{"code":"one","image_base64":"two"}`)); err == nil {
		t.Fatal("two input forms must be rejected")
	}
	if _, _, err := invitationInput([]byte(`{}`)); err == nil {
		t.Fatal("missing invitation accepted")
	}
	args, _ := json.Marshal(map[string]string{"code": code})
	if name, value, err := invitationInput(args); err != nil || name != "code" || value != code {
		t.Fatal("portable code input failed", err)
	}
}
