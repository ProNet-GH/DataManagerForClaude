// Draws the program icon (the same picture as program/screens/icon.svg) and saves it as pictures/program-icon.ico.
// Run once from the source folder: go run ./tools/draw-icon
// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

const big = 1024 // drawn large, then made smaller, for smooth edges

func main() {
	src := draw()
	var pngs [][]byte
	sizes := []int{16, 24, 32, 48, 64, 256}
	for _, s := range sizes {
		var b bytes.Buffer
		png.Encode(&b, shrink(src, s))
		pngs = append(pngs, b.Bytes())
	}
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		w := byte(s)
		if s == 256 {
			w = 0
		}
		out.Write([]byte{w, w, 0, 0})
		binary.Write(&out, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&out, binary.LittleEndian, []uint32{uint32(len(pngs[i])), uint32(offset)})
		offset += len(pngs[i])
	}
	for _, p := range pngs {
		out.Write(p)
	}
	os.MkdirAll("pictures", 0o755)
	if err := os.WriteFile("pictures/program-icon.ico", out.Bytes(), 0o644); err != nil {
		panic(err)
	}
}

// The picture on a 64 x 64 grid, like the SVG: an orange rounded square with a white stack of three discs (the data).
func draw() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, big, big))
	k := float64(big) / 64
	orange, white := color.RGBA{0xf9, 0x73, 0x16, 255}, color.RGBA{255, 255, 255, 255}
	for y := 0; y < big; y++ {
		for x := 0; x < big; x++ {
			if inRoundRect(float64(x)/k, float64(y)/k, 2, 2, 62, 62, 14) {
				img.Set(x, y, orange)
			}
		}
	}
	r := 1.9 * k
	stroke := func(px, py float64) { disc(img, px*k, py*k, r, white) }
	for i := 0; i <= 2000; i++ {
		a := 2 * math.Pi * float64(i) / 2000
		stroke(32+12*math.Cos(a), 21+5*math.Sin(a)) // top of the stack
		if math.Sin(a) > 0 {
			stroke(32+12*math.Cos(a), 32+5*math.Sin(a)) // middle
			stroke(32+12*math.Cos(a), 43+5*math.Sin(a)) // bottom
		}
	}
	for i := 0; i <= 600; i++ {
		y := 21 + 22*float64(i)/600
		stroke(20, y)
		stroke(44, y)
	}
	return img
}

func inRoundRect(x, y, x0, y0, x1, y1, rad float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	cx := math.Max(x0+rad, math.Min(x, x1-rad))
	cy := math.Max(y0+rad, math.Min(y, y1-rad))
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= rad*rad
}

func disc(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	for y := int(cy - r); y <= int(cy+r); y++ {
		for x := int(cx - r); x <= int(cx+r); x++ {
			if (float64(x)-cx)*(float64(x)-cx)+(float64(y)-cy)*(float64(y)-cy) <= r*r && image.Pt(x, y).In(img.Rect) {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

// shrink averages each block of pixels (with see-through edges kept right).
func shrink(src *image.RGBA, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	f := big / size
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a float64
			for yy := 0; yy < f; yy++ {
				for xx := 0; xx < f; xx++ {
					p := src.RGBAAt(x*f+xx, y*f+yy)
					r += float64(p.R)
					g += float64(p.G)
					b += float64(p.B)
					a += float64(p.A)
				}
			}
			if a == 0 {
				continue
			}
			n := float64(f * f)
			dst.SetNRGBA(x, y, color.NRGBA{uint8(r * 255 / a), uint8(g * 255 / a), uint8(b * 255 / a), uint8(a / n)})
		}
	}
	return dst
}
