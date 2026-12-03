package transport

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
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
	if err != nil || img.Width != cardWidth || img.Height != cardHeight {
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

func TestInvitationCardQuietZoneAndModuleCenters(t *testing.T) {
	random := rand.New(rand.NewSource(47))
	data := make([]byte, 1700)
	if _, err := random.Read(data); err != nil {
		t.Fatal(err)
	}
	dense := invitationPrefix + base64.RawURLEncoding.EncodeToString(data)
	short := "https://cypher.example/cypher/v1/invite#" + base64.RawURLEncoding.EncodeToString(data[:32])
	for _, code := range []string{dense, short} {
		checkInvitationGeometry(t, code)
	}
}

func checkInvitationGeometry(t *testing.T, code string) {
	card, err := renderInvitationCard(code)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(card))
	if err != nil {
		t.Fatal(err)
	}
	const margin = 4
	matrix, err := qrcode.NewQRCodeWriter().Encode(code, gozxing.BarcodeFormat_QR_CODE, 0, 0, map[gozxing.EncodeHintType]interface{}{
		gozxing.EncodeHintType_ERROR_CORRECTION: "M", gozxing.EncodeHintType_MARGIN: margin,
	})
	if err != nil {
		t.Fatal(err)
	}
	dim := matrix.GetWidth()
	scale, left, top := cardModuleLayout(dim, strings.HasPrefix(code, "https://"))
	isDark := func(c color.RGBA) bool { return c == qrOlive || c == qrOliveDeep || c == qrDarkWalnut || c == qrWalnut }
	pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) }
	for y := 0; y < dim; y++ {
		for x := 0; x < dim; x++ {
			p := pixel(left+x*scale+scale/2, top+y*scale+scale/2)
			if matrix.Get(x, y) && !isDark(p) || !matrix.Get(x, y) && p != qrCream {
				t.Fatalf("encoded module center changed at %d,%d", x, y)
			}
		}
	}
	// The entire four-module quiet zone and extra padding remain uniform cream.
	for y := qrTop; y < qrTop+qrSize; y++ {
		for x := qrLeft; x < qrLeft+qrSize; x++ {
			if x < left+margin*scale || x >= left+(dim-margin)*scale || y < top+margin*scale || y >= top+(dim-margin)*scale {
				if pixel(x, y) != qrCream {
					t.Fatal("quiet zone is not uniform")
				}
			}
		}
	}
	// The darkest/lightest palette pairs retain strong luminance contrast.
	luma := func(c color.RGBA) float64 {
		linear := func(v uint8) float64 {
			a := float64(v) / 255
			if a <= 0.04045 {
				return a / 12.92
			}
			return math.Pow((a+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	for _, ink := range []color.RGBA{qrOlive, qrOliveDeep, qrDarkWalnut, qrWalnut} {
		if (luma(qrCream)+0.05)/(luma(ink)+0.05) < 10 {
			t.Fatal("QR color contrast fell below the reference target")
		}
	}
}
