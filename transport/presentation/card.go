// Package presentation renders local, branded calling cards and welcome artwork.
package presentation

import (
	"bytes"
	"errors"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode/decoder"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
)

const (
	invitationPrefix  = "CY1."
	maxInvitationCode = 2300
	maxReferenceURL   = 384
	qrLeft            = 25
	qrTop             = 515
	qrSize            = 925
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

func roundQRCorner(paper color.RGBA, card *image.RGBA, left, top, scale, radius int, right, bottom bool) {
	// A small quarter-circle cut stays strictly inside the module corner,
	// leaving the module center, data bits, timing and alignment intact.
	for y := 0; y < radius; y++ {
		for x := 0; x < radius; x++ {
			dx, dy := radius-x, radius-y
			if dx*dx+dy*dy <= radius*radius {
				continue
			}
			px, py := left+x, top+y
			if right {
				px = left + scale - 1 - x
			}
			if bottom {
				py = top + scale - 1 - y
			}
			card.Set(px, py, paper)
		}
	}
}

// A five-pixel reference grid lands on integral modules at 390px phone
// and 780px conversation widths. It is much larger than the dense CY1
// symbol, and avoids fractional-pixel finder distortion.
func CardModuleLayout(dim int, short bool) (scale, left, top int) {
	scale = qrSize / dim
	if short && scale >= 5 {
		scale = scale / 5 * 5
	}
	offset := (qrSize - dim*scale) / 2
	if short {
		offset = offset / 5 * 5
	}
	return scale, qrLeft + offset, qrTop + offset
}

func (style *Style) Render(code string) ([]byte, error) {
	legacy := strings.HasPrefix(code, invitationPrefix) && len(code) <= maxInvitationCode
	short := strings.HasPrefix(code, "https://") && len(code) <= maxReferenceURL
	if !legacy && !short {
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
	background := style.invite
	if background == nil {
		background, err = defaultImage()
		if err != nil {
			return nil, err
		}
	}
	card := image.NewRGBA(background.Bounds())
	draw.Draw(card, card.Bounds(), background, image.Point{}, draw.Src)
	draw.Draw(card, image.Rect(qrLeft, qrTop, qrLeft+qrSize, qrTop+qrSize), image.NewUniform(style.palette.paper), image.Point{}, draw.Src)
	dim := matrix.GetWidth()
	scale, left, top := CardModuleLayout(dim, short)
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
			ink := style.palette.ink
			if (sx+sy)/18%2 == 1 {
				ink = style.palette.dark
			}
			fx, fy, finder := finderLocation(sx, sy, symbol)
			protected := protectedQRModule(sx, sy, symbol, centers)
			if protected {
				ink = style.palette.deep
			}
			if finder {
				ink = style.palette.accent
				if fx >= 2 && fx <= 4 && fy >= 2 && fy <= 4 {
					ink = style.palette.deep
				}
			}
			l, t := left+x*scale, top+y*scale
			draw.Draw(card, image.Rect(l, t, l+scale, t+scale), image.NewUniform(ink), image.Point{}, draw.Src)
			// Short references have room for more rounded exposed data
			// modules. Keep their walnut finder rings square: clipping
			// finder corners reduced reliable resampled decoding.
			// Dense CY1 fallback retains its prior one-pixel treatment.
			finderRadius, dataRadius := 1, 1
			if short {
				finderRadius = 0
				dataRadius = max(1, scale/4)
			}
			if finder {
				if fx == 0 && fy == 0 {
					roundQRCorner(style.palette.paper, card, l, t, scale, finderRadius, false, false)
				}
				if fx == 6 && fy == 0 {
					roundQRCorner(style.palette.paper, card, l, t, scale, finderRadius, true, false)
				}
				if fx == 0 && fy == 6 {
					roundQRCorner(style.palette.paper, card, l, t, scale, finderRadius, false, true)
				}
				if fx == 6 && fy == 6 {
					roundQRCorner(style.palette.paper, card, l, t, scale, finderRadius, true, true)
				}
			} else if !protected {
				if x > margin && y > margin && !matrix.Get(x-1, y) && !matrix.Get(x, y-1) {
					roundQRCorner(style.palette.paper, card, l, t, scale, dataRadius, false, false)
				}
				if x < dim-margin-1 && y > margin && !matrix.Get(x+1, y) && !matrix.Get(x, y-1) {
					roundQRCorner(style.palette.paper, card, l, t, scale, dataRadius, true, false)
				}
				if x > margin && y < dim-margin-1 && !matrix.Get(x-1, y) && !matrix.Get(x, y+1) {
					roundQRCorner(style.palette.paper, card, l, t, scale, dataRadius, false, true)
				}
				if x < dim-margin-1 && y < dim-margin-1 && !matrix.Get(x+1, y) && !matrix.Get(x, y+1) {
					roundQRCorner(style.palette.paper, card, l, t, scale, dataRadius, true, true)
				}
			}

		}
	}
	var buffer bytes.Buffer
	err = png.Encode(&buffer, card)
	return buffer.Bytes(), err
}
