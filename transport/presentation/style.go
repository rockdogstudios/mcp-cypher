package presentation

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

//go:embed art/card.png
var defaultInvite []byte

//go:embed art/welcome.png
var defaultWelcome []byte

type palette struct{ paper, ink, deep, dark, accent color.RGBA }
type Style struct {
	invite  image.Image
	welcome []byte
	palette palette
}

var defaultImage = sync.OnceValues(func() (image.Image, error) { return png.Decode(bytes.NewReader(defaultInvite)) })
var defaultStyle = &Style{nil, defaultWelcome, palette{color.RGBA{0xf3, 0xe8, 0xd7, 255}, color.RGBA{0x1b, 0x21, 0x1a, 255}, color.RGBA{0x13, 0x19, 0x13, 255}, color.RGBA{0x2e, 0x28, 0x20, 255}, color.RGBA{0x3c, 0x30, 0x28, 255}}}

func Default() *Style            { return defaultStyle }
func (s *Style) Welcome() []byte { return bytes.Clone(s.welcome) }

type config struct {
	InviteArtwork  string `json:"invite_artwork"`
	WelcomeArtwork string `json:"welcome_artwork"`
	QRPalette      *struct {
		Paper  string `json:"paper"`
		Ink    string `json:"ink"`
		Accent string `json:"accent"`
	} `json:"qr_palette"`
}

func readFile(path string, maximum int) ([]byte, error) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > int64(maximum) {
		return nil, errors.New("invalid local artwork")
	}
	raw, e := io.ReadAll(io.LimitReader(f, int64(maximum)+1))
	if e != nil || len(raw) > maximum {
		return nil, errors.New("invalid local artwork")
	}
	return raw, nil
}
func artwork(dir, name string) (image.Image, []byte, error) {
	if filepath.Base(name) != name || !strings.HasSuffix(name, ".png") {
		return nil, nil, errors.New("use a local PNG filename")
	}
	raw, e := readFile(filepath.Join(dir, name), 5<<20)
	if e != nil {
		return nil, nil, e
	}
	dimensions, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || dimensions.Width != 975 || dimensions.Height != 2000 {
		return nil, nil, errors.New("artwork must be a 975x2000 PNG")
	}
	i, e := png.Decode(bytes.NewReader(raw))
	return i, raw, e
}
func shade(s string) (color.RGBA, error) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, errors.New("use #RRGGBB colors")
	}
	b, e := hex.DecodeString(s[1:])
	if e != nil {
		return color.RGBA{}, e
	}
	return color.RGBA{b[0], b[1], b[2], 255}, nil
}
func luminance(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*lin(c.R) + .7152*lin(c.G) + .0722*lin(c.B)
}

// Load reads a single installation-local JSON file. The reserved QR square and
// quiet zone are always repainted. External URLs, fonts and rendering APIs do
// not participate. Invalid style cannot replace the accepted safe default.
func Load(path string) (*Style, error) {
	if path == "" {
		return Default(), nil
	}
	raw, e := readFile(path, 16384)
	if e != nil {
		return nil, e
	}
	var c config
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e = d.Decode(&c); e != nil {
		return nil, e
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid style JSON")
	}
	s := *Default()
	dir := filepath.Dir(path)
	if c.InviteArtwork != "" {
		s.invite, _, e = artwork(dir, c.InviteArtwork)
		if e != nil {
			return nil, e
		}
	}
	if c.WelcomeArtwork != "" {
		_, s.welcome, e = artwork(dir, c.WelcomeArtwork)
		if e != nil {
			return nil, e
		}
	}
	if c.QRPalette != nil {
		paper, e := shade(c.QRPalette.Paper)
		if e != nil {
			return nil, e
		}
		ink, e := shade(c.QRPalette.Ink)
		if e != nil {
			return nil, e
		}
		accent, e := shade(c.QRPalette.Accent)
		if e != nil {
			return nil, e
		}
		light := luminance(paper)
		if light < .8 || (light+.05)/(luminance(ink)+.05) < 10 || (light+.05)/(luminance(accent)+.05) < 10 {
			return nil, errors.New("QR style requires a light paper and at least 10:1 contrast")
		}
		s.palette = palette{paper, ink, ink, accent, accent}
	}
	return &s, nil
}
