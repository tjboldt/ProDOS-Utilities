// Copyright Terence J. Boldt (c)2027
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

// This file provides tests for conversion of Apple II hi-res
// images to pictures of a CRT monitor

package prodos

import (
	"bytes"
	"image"
	"testing"
)

// averageColour returns the average colour near the middle of the picture, over
// enough pixels to even out the scan lines and phosphor stripes
func averageColour(img *image.NRGBA) (red int, green int, blue int) {
	const size = 120
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := img.NRGBAAt(crtWidth/2+x, crtHeight/2+y)
			red += int(c.R)
			green += int(c.G)
			blue += int(c.B)
		}
	}
	return red / (size * size), green / (size * size), blue / (size * size)
}

func hiResFilledWith(even byte, odd byte) []byte {
	return bytes.Repeat([]byte{even, odd}, 4096)
}

func TestConvertHiResToCRTImageSize(t *testing.T) {
	if _, err := ConvertHiResToCRTImage(make([]byte, 8193)); err == nil {
		t.Error("expected error for oversized data")
	}
	// saved pictures often leave out the last 8 unused bytes
	for _, size := range []int{0, 8184, 8192} {
		img, err := ConvertHiResToCRTImage(make([]byte, size))
		if err != nil {
			t.Fatalf("unexpected error for %d bytes: %s", size, err)
		}
		if img.Bounds().Dx() != 1600 || img.Bounds().Dy() != 1200 {
			t.Errorf("expected 1600x1200, got %v", img.Bounds())
		}
	}
}

func TestConvertHiResToCRTImageColours(t *testing.T) {
	const low, high = 60, 180
	var tests = []struct {
		name  string
		even  byte
		odd   byte
		check func(r, g, b int) bool
	}{
		{"Black", 0x00, 0x00, func(r, g, b int) bool { return r < low && g < low && b < low }},
		{"White", 0x7F, 0x7F, func(r, g, b int) bool { return r > high && g > high && b > high }},
		{"Purple", 0x55, 0x2A, func(r, g, b int) bool { return r > high && b > high && g < 120 }},
		{"Green", 0x2A, 0x55, func(r, g, b int) bool { return g > high && r < 120 && b < 120 }},
		{"Blue", 0xD5, 0xAA, func(r, g, b int) bool { return b > high && b > g && g > r }},
		{"Orange", 0xAA, 0xD5, func(r, g, b int) bool { return r > high && r > g && g > b }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := ConvertHiResToCRTImage(hiResFilledWith(tt.even, tt.odd))
			if err != nil {
				t.Fatal(err)
			}
			if r, g, b := averageColour(img); !tt.check(r, g, b) {
				t.Errorf("unexpected average colour r=%d g=%d b=%d", r, g, b)
			}
		})
	}
}

func TestConvertHiResToCRTImageScreen(t *testing.T) {
	// orange shows scan lines without reaching full brightness
	img, err := ConvertHiResToCRTImage(hiResFilledWith(0xAA, 0xD5))
	if err != nil {
		t.Fatal(err)
	}
	if c := img.NRGBAAt(0, 0); c.R != 0 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Errorf("corner outside the tube should be opaque black, got %v", c)
	}
	darkest, brightest := uint8(255), uint8(0)
	for y := crtHeight/2 - 10; y < crtHeight/2+10; y++ {
		green := img.NRGBAAt(crtWidth/2, y).G
		darkest, brightest = min(darkest, green), max(brightest, green)
	}
	if brightest-darkest < 10 {
		t.Errorf("no visible scan lines, brightness from %d to %d", darkest, brightest)
	}
}
