package transport

import (
	"bytes"
	"compress/zlib"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode/decoder"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	invitationPrefix  = "CY1."
	maxInvitationJSON = 80000
	maxInvitationCode = 2300
	maxImageBase64    = 900000 // Fits in the existing 1 MiB MCP request limit.
	maxImagePixels    = 4_500_000
	cardWidth         = 975
	cardHeight        = 2000
	qrLeft            = 25
	qrTop             = 515
	qrSize            = 925
)

// The fixed Record Room artwork is rendered once from card.svg. Only the
// signed offer varies; no remote fonts, host fonts, URLs, or image service are
// used to produce a card. The white square is reserved exclusively for QR.
//
//go:embed invitation-art/card.png
var invitationArtwork []byte

var cardBackground = sync.OnceValues(func() (image.Image, error) {
	return png.Decode(bytes.NewReader(invitationArtwork))
})

// Limit the memory/CPU-heavy image work in this single-installation gateway.
var invitationSlots = make(chan struct{}, 2)

func invitationCode(offer []byte) (string, error) {
	if len(offer) > maxInvitationJSON || !utf8.Valid(offer) || !json.Valid(offer) {
		return "", errors.New("invalid invitation packet")
	}
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err = writer.Write(offer); err != nil {
		writer.Close()
		return "", err
	}
	if err = writer.Close(); err != nil {
		return "", err
	}
	code := invitationPrefix + base64.RawURLEncoding.EncodeToString(compressed.Bytes())
	if len(code) > maxInvitationCode {
		return "", errors.New("invitation exceeds QR capacity")
	}
	return code, nil
}

func decodeInvitationCode(code string) ([]byte, error) {
	// The original signed JSON is the portable text-only fallback.
	if strings.HasPrefix(strings.TrimSpace(code), "{") {
		raw := []byte(code)
		if len(raw) <= maxInvitationJSON && utf8.Valid(raw) && json.Valid(raw) {
			return raw, nil
		}
		return nil, errors.New("invalid invitation JSON")
	}
	packet, ok := strings.CutPrefix(code, invitationPrefix)
	if !ok || len(code) > maxInvitationCode {
		return nil, errors.New("unsupported invitation code")
	}
	compressed, err := base64.RawURLEncoding.Strict().DecodeString(packet)
	if err != nil || base64.RawURLEncoding.EncodeToString(compressed) != packet {
		return nil, errors.New("invalid invitation encoding")
	}
	source := bytes.NewReader(compressed)
	reader, err := zlib.NewReader(source)
	if err != nil {
		return nil, errors.New("invalid compressed invitation")
	}
	raw, err := io.ReadAll(io.LimitReader(reader, maxInvitationJSON+1))
	closeErr := reader.Close()
	if err != nil || closeErr != nil || source.Len() != 0 || len(raw) > maxInvitationJSON ||
		!utf8.Valid(raw) || !json.Valid(raw) {
		return nil, errors.New("invalid invitation packet")
	}
	return raw, nil
}

// All dark modules retain their module centers and contrast. Walnut finder
// rings and subtle diagonal olive/walnut fields carry the approved palette;
// the original QR data, timing and alignment patterns are not embellished.
var (
	qrCream      = color.RGBA{0xf3, 0xe8, 0xd7, 0xff}
	qrOlive      = color.RGBA{0x1b, 0x21, 0x1a, 0xff}
	qrOliveDeep  = color.RGBA{0x13, 0x19, 0x13, 0xff}
	qrDarkWalnut = color.RGBA{0x2e, 0x28, 0x20, 0xff}
	qrWalnut     = color.RGBA{0x3c, 0x30, 0x28, 0xff}
)

func finderLocation(x, y, n int) (int, int, bool) {
	switch {
	case x < 7 && y < 7:
		return x, y, true
	case x >= n-7 && y < 7:
		return x - (n - 7), y, true
	case x < 7 && y >= n-7:
		return x, y - (n - 7), true
	default:
		return 0, 0, false
	}
}

// Keep timing, alignment and format/version fields at full square weight;
// the bevel is limited to data modules (a conservative exclusion).
func protectedQRModule(x, y, n int, centers []int) bool {
	if x == 6 || y == 6 || x == 8 || y == 8 ||
		(x < 9 && y < 9) || (x >= n-11 && y < 9) || (x < 9 && y >= n-11) {
		return true
	}
	for _, cx := range centers {
		if x < cx-2 || x > cx+2 {
			continue
		}
		for _, cy := range centers {
			if y >= cy-2 && y <= cy+2 {
				return true
			}
		}
	}
	return false
}

func renderInvitationCard(code string) ([]byte, error) {
	if !strings.HasPrefix(code, invitationPrefix) || len(code) > maxInvitationCode {
		return nil, errors.New("invitation exceeds QR capacity")
	}
	// One pixel per module including the library's four-module quiet zone.
	// Render our palette with identical integer-sized module positions.
	const margin = 4
	matrix, err := qrcode.NewQRCodeWriter().Encode(code, gozxing.BarcodeFormat_QR_CODE, 0, 0,
		map[gozxing.EncodeHintType]interface{}{
			gozxing.EncodeHintType_ERROR_CORRECTION: "M",
			gozxing.EncodeHintType_MARGIN:           margin,
		})
	if err != nil {
		return nil, err
	}
	background, err := cardBackground()
	if err != nil {
		return nil, err
	}
	card := image.NewRGBA(background.Bounds())
	draw.Draw(card, card.Bounds(), background, image.Point{}, draw.Src)
	draw.Draw(card, image.Rect(qrLeft, qrTop, qrLeft+qrSize, qrTop+qrSize), image.NewUniform(qrCream), image.Point{}, draw.Src)
	dim := matrix.GetWidth()
	scale := qrSize / dim
	left := qrLeft + (qrSize-dim*scale)/2
	top := qrTop + (qrSize-dim*scale)/2
	symbol := dim - 2*margin
	version, err := decoder.Version_GetProvisionalVersionForDimension(symbol)
	if err != nil {
		return nil, err
	}
	centers := version.GetAlignmentPatternCenters()
	for y := margin; y < dim-margin; y++ {
		for x := margin; x < dim-margin; x++ {
			if !matrix.Get(x, y) {
				continue
			}
			sx, sy := x-margin, y-margin
			ink := qrOlive
			if (sx+sy)/18%2 == 1 {
				ink = qrDarkWalnut
			}
			fx, fy, finder := finderLocation(sx, sy, symbol)
			protected := protectedQRModule(sx, sy, symbol, centers)
			if protected {
				ink = qrOliveDeep
			}
			if finder {
				ink = qrWalnut
				if fx >= 2 && fx <= 4 && fy >= 2 && fy <= 4 {
					ink = qrOliveDeep
				}
			}
			l, t := left+x*scale, top+y*scale
			draw.Draw(card, image.Rect(l, t, l+scale, t+scale), image.NewUniform(ink), image.Point{}, draw.Src)
			// Soften only the four extreme corners of each finder frame.
			// The center of every module, the ring widths and quiet zone
			// remain dark/light exactly as encoded.
			if finder {
				if fx == 0 && fy == 0 {
					card.Set(l, t, qrCream)
				}
				if fx == 6 && fy == 0 {
					card.Set(l+scale-1, t, qrCream)
				}
				if fx == 0 && fy == 6 {
					card.Set(l, t+scale-1, qrCream)
				}
				if fx == 6 && fy == 6 {
					card.Set(l+scale-1, t+scale-1, qrCream)
				}
			} else if !protected {
				// A one-pixel bevel on exposed data corners preserves the
				// square module center and connected strokes.
				if x > margin && y > margin && !matrix.Get(x-1, y) && !matrix.Get(x, y-1) {
					card.Set(l, t, qrCream)
				}
				if x < dim-margin-1 && y > margin && !matrix.Get(x+1, y) && !matrix.Get(x, y-1) {
					card.Set(l+scale-1, t, qrCream)
				}
				if x > margin && y < dim-margin-1 && !matrix.Get(x-1, y) && !matrix.Get(x, y+1) {
					card.Set(l, t+scale-1, qrCream)
				}
				if x < dim-margin-1 && y < dim-margin-1 && !matrix.Get(x+1, y) && !matrix.Get(x, y+1) {
					card.Set(l+scale-1, t+scale-1, qrCream)
				}
			}
		}
	}
	var buffer bytes.Buffer
	err = png.Encode(&buffer, card)
	return buffer.Bytes(), err
}

func decodeQR(img image.Image, pure bool) (string, error) {
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	if pure {
		hints[gozxing.DecodeHintType_PURE_BARCODE] = true
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, hints)
	if err != nil {
		return "", err
	}
	return result.GetText(), nil
}

// Nearest-neighbor resampling retains the contrast of small conversation
// images. It is used only as a bounded fallback for already-decoded images.
func resizeQR(img image.Image, width, height int) *image.Gray {
	bounds := img.Bounds()
	gray := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		sy := bounds.Min.Y + (2*y+1)*bounds.Dy()/(2*height)
		for x := 0; x < width; x++ {
			sx := bounds.Min.X + (2*x+1)*bounds.Dx()/(2*width)
			gray.Pix[gray.PixOffset(x, y)] = color.GrayModel.Convert(img.At(sx, sy)).(color.Gray).Y
		}
	}
	return gray
}

func cardPanel(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	panel := image.Rect((qrLeft*w+cardWidth-1)/cardWidth, (qrTop*h+cardHeight-1)/cardHeight, (qrLeft+qrSize)*w/cardWidth, (qrTop+qrSize)*h/cardHeight)
	cropped := image.NewGray(image.Rect(0, 0, panel.Dx(), panel.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, b.Min.Add(panel.Min), draw.Src)
	return cropped
}

func scanInvitationImage(encoded string) (string, error) {
	if len(encoded) == 0 || len(encoded) > maxImageBase64 {
		return "", errors.New("image size exceeds supported limit")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.StdEncoding.EncodeToString(raw) != encoded {
		return "", errors.New("invalid image encoding")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 ||
		config.Width > 4096 || config.Height > 4096 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return "", errors.New("unsupported or oversized image")
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", errors.New("invalid image")
	}
	// Full image scanning supports ordinary QR photographs and screenshots.
	if result, err := decodeQR(decoded, false); err == nil {
		return result, nil
	}
	width, height := config.Width, config.Height
	if width < 700 && height < 850 {
		if result, err := decodeQR(resizeQR(decoded, width*2, height*2), false); err == nil {
			return result, nil
		}
	}
	// A complete card rendered by a conversation client has a known aspect
	// ratio and an axis-aligned white QR panel. For downsampled cards, try
	// that panel alone so surrounding typography cannot confuse detection.
	difference := width*cardHeight - height*cardWidth
	if width >= 320 && width < 1500 && difference >= -1500 && difference <= 1500 {
		if result, err := decodeQR(cardPanel(decoded), true); err == nil {
			return result, nil
		}
		// Restore the card's aligned four-pixel desktop module grid for
		// fractional chat thumbnails (e.g. a 768px desktop conversation).
		normalized := resizeQR(decoded, 780, 1600)
		if result, err := decodeQR(cardPanel(normalized), true); err == nil {
			return result, nil
		}
		if result, err := decodeQR(normalized, false); err == nil {
			return result, nil
		}
	}

	return "", errors.New("no readable invitation QR; use original image or signed text")
}

func invitationFailure(message string) *mcp.CallToolResult {
	body, _ := json.Marshal(map[string]string{"error": message})
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}
}

// Use precisely the existing offer operation, with its original five-minute
// expiry and persistence. Image presentation never changes the signed offer.
func (g *Gateway) offerQR(ctx context.Context, args []byte) *mcp.CallToolResult {
	select {
	case invitationSlots <- struct{}{}:
		defer func() { <-invitationSlots }()
	default:
		return invitationFailure("invitation rendering busy; retry")
	}
	status, raw := g.dispatch(ctx, "owner/offer", args, nil)
	text := &mcp.TextContent{Text: string(raw)}
	result := &mcp.CallToolResult{IsError: status != 200, Content: []mcp.Content{text}}
	if status != 200 {
		return result
	}
	if code, err := invitationCode(raw); err == nil {
		if card, err := renderInvitationCard(code); err == nil {
			result.Content = []mcp.Content{&mcp.ImageContent{Data: card, MIMEType: "image/png"}, text}
		}
	}
	// An oversized offer remains usable as the unchanged signed JSON text.
	return result
}

func invitationInput(args []byte) (string, string, error) {
	// Exactly one string input; retain exact signed JSON bytes when decoding.
	decoder := json.NewDecoder(bytes.NewReader(args))
	t, err := decoder.Token()
	if err != nil || t != json.Delim('{') || !decoder.More() {
		return "", "", errors.New("one image_base64 or code is required")
	}
	t, err = decoder.Token()
	name, ok := t.(string)
	if err != nil || !ok || (name != "code" && name != "image_base64") {
		return "", "", errors.New("one image_base64 or code is required")
	}
	var value string
	if err = decoder.Decode(&value); err != nil || value == "" || decoder.More() {
		return "", "", errors.New("one nonempty string is required")
	}
	t, err = decoder.Token()
	if err != nil || t != json.Delim('}') || decoder.Decode(new(any)) != io.EOF {
		return "", "", errors.New("invalid invitation arguments")
	}
	return name, value, nil
}

// Scanning is only a local preview. The private backend verifies the original
// offer's certificate, proof and expiry and returns the exact offer for later
// explicit consent. It never contacts its issuer or creates a relationship.
func (g *Gateway) decodeInvitation(ctx context.Context, args []byte) *mcp.CallToolResult {
	select {
	case invitationSlots <- struct{}{}:
		defer func() { <-invitationSlots }()
	default:
		return invitationFailure("invitation scanning busy; retry")
	}
	name, value, err := invitationInput(args)
	if err != nil {
		return invitationFailure(err.Error())
	}
	if name == "image_base64" {
		value, err = scanInvitationImage(value)
		if err != nil {
			return invitationFailure(err.Error())
		}
	}
	raw, err := decodeInvitationCode(value)
	if err != nil {
		return invitationFailure(err.Error())
	}
	// Do not unmarshal and re-marshal the offer; the backend rejects duplicate
	// keys and verifies all original signed fields using the existing profile.
	packet := append([]byte(`{"offer":`), raw...)
	packet = append(packet, '}')
	status, body := g.dispatch(ctx, "owner/preview-offer", packet, nil)
	return &mcp.CallToolResult{IsError: status != 200, Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}
}
