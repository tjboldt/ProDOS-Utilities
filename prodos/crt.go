// Copyright Terence J. Boldt (c)2027
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

// This file provides conversion of Apple II hi-res images to
// pictures that look like a colour composite CRT monitor

package prodos

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
)

const (
	// size of the exported picture, 4:3 like the monitor
	crtWidth  = 1600
	crtHeight = 1200

	// the video signal has two dots for each hi-res pixel, plus a border
	// which must be a multiple of 4 to keep the colour phase
	crtBorder = 12
	crtDots   = 560 + 2*crtBorder
	crtLines  = 192

	crtCurveX     = 0.022  // curvature of the glass
	crtCurveY     = 0.034  //
	crtOverscan   = 1.035  // leaves a dark margin around the picture
	crtCorner     = 0.09   // radius of the rounded corners
	crtSoftness   = 0.9    // sideways blur of the beam in dots
	crtTriad      = 3.0    // width of a red, green and blue phosphor group in pixels
	crtStripes    = 0.28   // strength of the phosphor stripes
	crtGlow       = 0.10   // light scattered in the glass
	crtVignette   = 0.08   // darkening towards the corners
	crtUnlit      = 0.0035 // unlit phosphor is dark grey, not black
	crtSaturation = 0.75   // keeps the most saturated colours in range

	// scattered light is taken from a copy reduced by this factor
	crtGlowScale  = 8
	crtGlowWidth  = crtDots / crtGlowScale
	crtGlowHeight = crtLines / crtGlowScale
)

// linear light, red, green and blue
type crtLight [3]float64

// ConvertHiResToCRTImage converts Apple II hi-res image data to a picture of
// a colour composite monitor, including NTSC colour, scan lines, phosphor
// stripes, glow and curved glass
func ConvertHiResToCRTImage(hiresData []byte) (*image.NRGBA, error) {
	if len(hiresData) > 8192 {
		return nil, fmt.Errorf("hi-res image data must be at most 8192 bytes, got %d", len(hiresData))
	}
	padded := make([]byte, 8192)
	copy(padded, hiresData)

	picture := decodeNTSC(hiResToDots(padded))
	soft := softenLines(picture)
	small := reduceForGlow(picture)

	img := image.NewNRGBA(image.Rect(0, 0, crtWidth, crtHeight))

	var wait sync.WaitGroup
	workers := runtime.GOMAXPROCS(0)
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for y := worker; y < crtHeight; y += workers {
				for x := 0; x < crtWidth; x++ {
					light := crtPixel(x, y, soft, small)
					i := img.PixOffset(x, y)
					for c := range light {
						img.Pix[i+c] = linearToSRGB(light[c])
					}
					img.Pix[i+3] = 255
				}
			}
		}()
	}
	wait.Wait()

	return img, nil
}

// hiResToDots creates the video signal, which is on or off for each dot
func hiResToDots(hiresData []byte) []bool {
	dots := make([]bool, crtDots*crtLines)
	for y := 0; y < crtLines; y++ {
		line := dots[y*crtDots : (y+1)*crtDots]
		for column := 0; column < 40; column++ {
			value := hiresData[offsets[y]+column]
			start := crtBorder + column*14
			// the high bit delays the byte by one dot and the gap repeats the
			// previous dot, which shifts purple and green to blue and orange
			if value&0x80 != 0 {
				line[start] = line[start-1]
				start++
			}
			for bit := 0; bit < 7; bit++ {
				on := value&pixel[bit] != 0
				line[start+bit*2] = on
				line[start+bit*2+1] = on
			}
		}
		// the last byte may have been delayed past the end of the line, which
		// needs no handling because it lands in the border
	}
	return dots
}

// decodeNTSC converts the dots to colour the way a composite monitor does.
// There are four dots in each cycle of the colour signal.
func decodeNTSC(dots []bool) []crtLight {
	// both filters cancel the colour signal so that solid colours are smooth
	luma := [7]float64{0, 0.5, 1, 1, 1, 0.5, 0}
	chroma := [7]float64{1, 2, 3, 4, 3, 2, 1}
	hueU := [4]float64{0, 1, 0, -1}
	hueV := [4]float64{1, 0, -1, 0}

	picture := make([]crtLight, len(dots))
	for line := 0; line < crtLines; line++ {
		for x := 0; x < crtDots; x++ {
			var y, u, v float64
			for k := range luma {
				dot := x + k - 3
				if dot < 0 || dot >= crtDots || !dots[line*crtDots+dot] {
					continue
				}
				y += luma[k] / 4
				u += chroma[k] / 8 * hueU[dot%4] * crtSaturation
				v += chroma[k] / 8 * hueV[dot%4] * crtSaturation
			}
			picture[line*crtDots+x] = crtLight{
				srgbToLinear(y + 1.140*v),
				srgbToLinear(y - 0.395*u - 0.581*v),
				srgbToLinear(y + 2.032*u),
			}
		}
	}
	return picture
}

// softenLines blurs each line sideways, as the beam is wider than a dot
func softenLines(picture []crtLight) []crtLight {
	soft := make([]crtLight, len(picture))
	for line := 0; line < crtLines; line++ {
		for x := 0; x < crtDots; x++ {
			var sum crtLight
			total := 0.0
			for o := -3; o <= 3; o++ {
				weight := math.Exp(-float64(o*o) / (2 * crtSoftness * crtSoftness))
				from := picture[line*crtDots+min(max(x+o, 0), crtDots-1)]
				for c := range sum {
					sum[c] += weight * from[c]
				}
				total += weight
			}
			for c := range sum {
				soft[line*crtDots+x][c] = sum[c] / total
			}
		}
	}
	return soft
}

// reduceForGlow averages blocks of the picture
func reduceForGlow(picture []crtLight) []crtLight {
	small := make([]crtLight, crtGlowWidth*crtGlowHeight)
	for i, light := range picture {
		x, y := i%crtDots/crtGlowScale, i/crtDots/crtGlowScale
		for c := range light {
			small[y*crtGlowWidth+x][c] += light[c] / (crtGlowScale * crtGlowScale)
		}
	}
	return small
}

// crtPixel calculates the light from one pixel of the exported picture
func crtPixel(x int, y int, soft []crtLight, small []crtLight) crtLight {
	// position on the glass from -1 to 1, then bent by the curve of the glass
	flatX := (float64(x)+0.5)/crtWidth*2 - 1
	flatY := (float64(y)+0.5)/crtHeight*2 - 1
	glassX := flatX * (1 + crtCurveX*flatY*flatY)
	glassY := flatY * (1 + crtCurveY*flatX*flatX)

	// the rounded edge of the tube face
	const aspect = float64(crtWidth) / crtHeight
	cornerX := max(math.Abs(glassX)*aspect-(aspect-crtCorner), 0)
	cornerY := max(math.Abs(glassY)-(1-crtCorner), 0)
	outside := math.Hypot(cornerX, cornerY) - crtCorner
	face := 1 - smoothStep(-3.0/crtHeight, 1.0/crtHeight, outside)
	if face == 0 {
		return crtLight{}
	}

	// position in the picture from 0 to 1
	atX := glassX*crtOverscan*0.5 + 0.5
	atY := glassY*crtOverscan*0.5 + 0.5

	// light from the nearest scan lines
	var light crtLight
	line := int(math.Floor(atY * crtLines))
	for l := line - 1; l <= line+1; l++ {
		addBeam(&light, soft, atX*crtDots, atY*crtLines, l)
	}

	scattered := glowAt(small, atX, atY)
	vignette := 1 - crtVignette*(glassX*glassX+glassY*glassY)
	for c := range light {
		// vertical red, green and blue phosphor stripes, averaging to 1
		phase := (float64(x)+0.5)/crtTriad - float64(c)/3
		light[c] *= 1 + crtStripes*math.Cos(2*math.Pi*phase)
		light[c] = ((light[c]+crtGlow*scattered[c])*vignette + crtUnlit) * face
	}
	return light
}

// addBeam adds the light from one scan line, which is a beam that gets wider
// as it gets brighter but keeps the same overall brightness
func addBeam(light *crtLight, soft []crtLight, x float64, y float64, line int) {
	if line < 0 || line >= crtLines || x < 0 || x > crtDots {
		return
	}
	left := math.Floor(x - 0.5)
	part := x - 0.5 - left
	a := soft[line*crtDots+max(int(left), 0)]
	b := soft[line*crtDots+min(int(left)+1, crtDots-1)]

	// stops the lines forming patterns with the pixels of the picture
	const blur = 0.5*crtLines/crtHeight + 0.1*crtSoftness
	distance := y - (float64(line) + 0.5)
	for c := range light {
		value := a[c]*(1-part) + b[c]*part
		if value <= 0 {
			continue
		}
		width := 0.22 + (0.31-0.22)*math.Sqrt(value)
		variance := width*width + blur*blur
		light[c] += value * math.Exp(-distance*distance/(2*variance)) / math.Sqrt(2*math.Pi*variance)
	}
}

// glowAt calculates the light scattered in the glass around a position
func glowAt(small []crtLight, atX float64, atY float64) crtLight {
	var sum crtLight
	total := 0.0
	for oy := -2; oy <= 2; oy++ {
		for ox := -2; ox <= 2; ox++ {
			weight := glowWeights[oy+2][ox+2]
			total += weight
			// dots are about 2.3 times as tall as they are wide
			x := atX + float64(ox)*7/crtDots
			y := atY + float64(oy)*3/crtLines
			if x < 0 || x > 1 || y < 0 || y > 1 {
				continue
			}
			x = x*crtGlowWidth - 0.5
			y = y*crtGlowHeight - 0.5
			left, top := math.Floor(x), math.Floor(y)
			partX, partY := x-left, y-top
			x0, x1 := max(int(left), 0), min(int(left)+1, crtGlowWidth-1)
			y0, y1 := max(int(top), 0), min(int(top)+1, crtGlowHeight-1)
			for c := range sum {
				upper := small[y0*crtGlowWidth+x0][c]*(1-partX) + small[y0*crtGlowWidth+x1][c]*partX
				lower := small[y1*crtGlowWidth+x0][c]*(1-partX) + small[y1*crtGlowWidth+x1][c]*partX
				sum[c] += weight * (upper*(1-partY) + lower*partY)
			}
		}
	}
	for c := range sum {
		sum[c] /= total
	}
	return sum
}

var glowWeights = func() (weights [5][5]float64) {
	for y := range weights {
		for x := range weights[y] {
			weights[y][x] = math.Exp(-float64((x-2)*(x-2)+(y-2)*(y-2)) * 0.4)
		}
	}
	return weights
}()

func smoothStep(from float64, to float64, value float64) float64 {
	t := min(max((value-from)/(to-from), 0), 1)
	return t * t * (3 - 2*t)
}

func srgbToLinear(value float64) float64 {
	value = min(max(value, 0), 1)
	if value <= 0.04045 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}

func linearToSRGB(value float64) uint8 {
	value = min(max(value, 0), 1)
	if value <= 0.0031308 {
		value *= 12.92
	} else {
		value = 1.055*math.Pow(value, 1/2.4) - 0.055
	}
	return uint8(math.Round(value * 255))
}
