package tray

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"runtime"
)

//go:embed logo_tray.png
var logoTrayPNG []byte

// makeTrayIcon uses the transparent-background floating cat silhouette and draws
// a subtle status indicator dot in the bottom-right corner.
func makeTrayIcon(dotFill color.RGBA) []byte {
	srcImg, err := png.Decode(bytes.NewReader(logoTrayPNG))
	if err != nil {
		return logoTrayPNG
	}
	b := srcImg.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), srcImg, b.Min, draw.Src)

	// Draw status indicator dot in bottom-right corner
	cx := float64(w) - float64(w)*0.20
	cy := float64(h) - float64(h)*0.20
	outerR := float64(w) * 0.19
	innerR := float64(w) * 0.13
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy)
			if d <= innerR {
				dst.SetNRGBA(x, y, color.NRGBA{dotFill.R, dotFill.G, dotFill.B, 255})
			} else if d <= outerR {
				dst.SetNRGBA(x, y, color.NRGBA{11, 15, 25, 220})
			}
		}
	}

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, dst)
	pngBytes := pngBuf.Bytes()

	if runtime.GOOS != "windows" {
		return pngBytes
	}

	var ico bytes.Buffer
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	ico.WriteByte(byte(w))
	ico.WriteByte(byte(h))
	ico.WriteByte(0)
	ico.WriteByte(0)
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(32))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(pngBytes)))
	_ = binary.Write(&ico, binary.LittleEndian, uint32(6+16))
	ico.Write(pngBytes)
	return ico.Bytes()
}

var (
	iconGreen  = makeTrayIcon(color.RGBA{16, 185, 129, 255})
	iconYellow = makeTrayIcon(color.RGBA{245, 158, 11, 255})
	iconGray   = makeTrayIcon(color.RGBA{148, 163, 184, 255})
)
