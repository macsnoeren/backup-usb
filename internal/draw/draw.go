// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Maurice Snoeren
//
// This file is part of USB Backup.
//
// USB Backup is free software: you can redistribute it and/or modify it under
// the terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later
// version.
//
// USB Backup is distributed in the hope that it will be useful, but WITHOUT ANY
// WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
// PARTICULAR PURPOSE. See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License along with
// USB Backup. If not, see <https://www.gnu.org/licenses/>.

// Package draw renders shapes to an image from signed distance functions:
// a point is inside a shape when its distance is at or below zero.
// Supersampling gives smooth edges at any size, so the program icon and
// the glyphs of the window are drawn for each size instead of scaled.
package draw

import (
	"image"
	"image/color"
	"math"
)

// RGB is a colour with float channels 0..255, so that mixing is exact.
type RGB struct{ R, G, B float64 }

// Bytes makes an RGB from 8-bit channels.
func Bytes(r, g, b uint8) RGB { return RGB{float64(r), float64(g), float64(b)} }

// Mix blends a towards b: t is 0 for a, 1 for b.
func Mix(a, b RGB, t float64) RGB {
	return RGB{a.R + (b.R-a.R)*t, a.G + (b.G-a.G)*t, a.B + (b.B-a.B)*t}
}

// RoundRect is the signed distance from (x, y) to a rectangle with
// corners (x0, y0) and (x1, y1), rounded with radius r.
func RoundRect(x, y, x0, y0, x1, y1, r float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	dx := math.Abs(x-cx) - (x1-x0)/2 + r
	dy := math.Abs(y-cy) - (y1-y0)/2 + r
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - r
}

// Circle is the signed distance to a circle.
func Circle(x, y, cx, cy, r float64) float64 { return math.Hypot(x-cx, y-cy) - r }

// Segment is the signed distance to a line of width w with round ends,
// from (ax, ay) to (bx, by).
func Segment(x, y, ax, ay, bx, by, w float64) float64 {
	t := ((x-ax)*(bx-ax) + (y-ay)*(by-ay)) / ((bx-ax)*(bx-ax) + (by-ay)*(by-ay))
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(x-ax-t*(bx-ax), y-ay-t*(by-ay)) - w/2
}

// Ring is the signed distance to a circle outline of width w.
func Ring(x, y, cx, cy, r, w float64) float64 {
	return math.Abs(Circle(x, y, cx, cy, r)) - w/2
}

// Shader gives the colour at a point in pixel coordinates; ok false means
// nothing is drawn there (transparent).
type Shader func(x, y float64) (c RGB, ok bool)

// Render draws a w by h image with ss by ss samples per pixel. Coverage
// becomes alpha, so edges are smooth; colours are not premultiplied.
func Render(w, h, ss int, at Shader) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			var sum RGB
			n := 0.0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/float64(ss)
					y := float64(py) + (float64(sy)+0.5)/float64(ss)
					if c, ok := at(x, y); ok {
						sum.R, sum.G, sum.B, n = sum.R+c.R, sum.G+c.G, sum.B+c.B, n+1
					}
				}
			}
			if n == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(sum.R / n)), G: uint8(math.Round(sum.G / n)), B: uint8(math.Round(sum.B / n)),
				A: uint8(math.Round(n / float64(ss*ss) * 255)),
			})
		}
	}
	return img
}

// Over composes src onto dst at (x, y) with src's alpha (source over),
// for images that are not premultiplied. dst must be opaque where src
// lands, which is how the window uses it.
func Over(dst *image.NRGBA, src *image.NRGBA, x, y int) {
	b := src.Bounds()
	for sy := b.Min.Y; sy < b.Max.Y; sy++ {
		for sx := b.Min.X; sx < b.Max.X; sx++ {
			s := src.NRGBAAt(sx, sy)
			if s.A == 0 {
				continue
			}
			dx, dy := x+sx-b.Min.X, y+sy-b.Min.Y
			if !(image.Point{X: dx, Y: dy}).In(dst.Bounds()) {
				continue
			}
			d := dst.NRGBAAt(dx, dy)
			a := float64(s.A) / 255
			blend := func(s, d uint8) uint8 { return uint8(math.Round(float64(s)*a + float64(d)*(1-a))) }
			dst.SetNRGBA(dx, dy, color.NRGBA{R: blend(s.R, d.R), G: blend(s.G, d.G), B: blend(s.B, d.B), A: 255})
		}
	}
}
