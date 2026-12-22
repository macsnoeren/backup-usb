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

// Package glyph draws the pictograms of the status screen: a USB plug, a
// check mark, a warning, a cross, a clock and a spinner. They are drawn
// from shapes on a 64 unit grid at any size, in one colour, with smooth
// edges (internal/draw), so they fit every DPI and theme.
package glyph

import (
	"image"
	"math"

	"github.com/macsnoeren/backup-usb/internal/draw"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// Kind is one pictogram.
type Kind int

// The pictograms.
const (
	Plug    Kind = iota // a USB stick: a disk is expected or present
	Check               // all is well
	Warning             // done, with something to look at
	Cross               // failed
	Clock               // waiting, not now
	Spinner             // working; Frames frames
	Gear                // the settings button
	Help                // the manual button
)

// Kinds lists every Kind.
var Kinds = []Kind{Plug, Check, Warning, Cross, Clock, Spinner, Gear, Help}

// Frames is the number of frames of the spinner.
const Frames = 8

// Names are the file names of the kinds, for golden files and tests.
var Names = map[Kind]string{Plug: "plug", Check: "check", Warning: "warning", Cross: "cross", Clock: "clock", Spinner: "spinner", Gear: "gear", Help: "help"}

// samples per pixel in each direction.
const supersample = 4

// Draw renders a kind at size by size pixels in colour c. frame selects
// the spinner frame (0 to Frames-1); other kinds ignore it.
func Draw(k Kind, size int, c theme.Color, frame int) *image.NRGBA {
	col := draw.Bytes(c.R, c.G, c.B)
	shape := shapes[k]
	if shape == nil {
		shape = shapes[Plug]
	}
	frame = ((frame % Frames) + Frames) % Frames
	scale := 64 / float64(size)
	return draw.Render(size, size, supersample, func(x, y float64) (draw.RGB, bool) {
		return col, shape(x*scale, y*scale, frame) <= 0
	})
}

// A shape is the signed distance on the 64 unit grid; inside is <= 0.
type shape func(x, y float64, frame int) float64

var shapes = map[Kind]shape{
	Plug: func(x, y float64, _ int) float64 {
		// The connector with two contacts, then the body.
		d := draw.RoundRect(x, y, 23, 5, 41, 23, 2)
		holes := math.Min(draw.RoundRect(x, y, 27, 9, 31, 15, 1), draw.RoundRect(x, y, 33, 9, 37, 15, 1))
		d = math.Max(d, -holes)
		return math.Min(d, draw.RoundRect(x, y, 17, 21, 47, 59, 7))
	},
	Check: func(x, y float64, _ int) float64 {
		return math.Min(draw.Segment(x, y, 14, 34, 27, 47, 8), draw.Segment(x, y, 27, 47, 51, 19, 8))
	},
	Warning: func(x, y float64, _ int) float64 {
		d := draw.Ring(x, y, 32, 32, 24, 6)
		d = math.Min(d, draw.Segment(x, y, 32, 19, 32, 34, 6))
		return math.Min(d, draw.Circle(x, y, 32, 43, 3.5))
	},
	Cross: func(x, y float64, _ int) float64 {
		return math.Min(draw.Segment(x, y, 18, 18, 46, 46, 8), draw.Segment(x, y, 46, 18, 18, 46, 8))
	},
	Clock: func(x, y float64, _ int) float64 {
		d := draw.Ring(x, y, 32, 32, 24, 6)
		d = math.Min(d, draw.Segment(x, y, 32, 32, 32, 17, 5))
		return math.Min(d, draw.Segment(x, y, 32, 32, 42, 38, 5))
	},
	Gear: func(x, y float64, _ int) float64 {
		// A ring with eight teeth.
		d := draw.Ring(x, y, 32, 32, 16, 9)
		for i := 0; i < 8; i++ {
			a := math.Pi / 4 * float64(i)
			// A tooth is a thick short segment pointing outwards.
			d = math.Min(d, draw.Segment(x, y, 32+17*math.Cos(a), 32+17*math.Sin(a), 32+24*math.Cos(a), 32+24*math.Sin(a), 8))
		}
		return d
	},
	Help: func(x, y float64, _ int) float64 {
		// A question mark: an arc from the left over the top to the
		// right, a stem down to the middle, and a dot.
		d := math.Inf(1)
		const cx, cy, r = 32.0, 24.0, 11.0
		for a := -200.0; a <= 60; a += 5 { // degrees, clockwise from the right
			t := a * math.Pi / 180
			d = math.Min(d, draw.Circle(x, y, cx+r*math.Cos(t), cy+r*math.Sin(t), 3))
		}
		d = math.Min(d, draw.Segment(x, y, cx+r*math.Cos(60*math.Pi/180), cy+r*math.Sin(60*math.Pi/180), 32, 42, 6))
		return math.Min(d, draw.Circle(x, y, 32, 51, 3.5))
	},
	Spinner: func(x, y float64, frame int) float64 {
		// Eight dots on a ring; the dot at the frame is the largest and
		// the ones behind it shrink, so the spinner seems to turn.
		d := math.Inf(1)
		for i := 0; i < Frames; i++ {
			a := 2 * math.Pi * float64(i) / Frames
			age := ((frame-i)%Frames + Frames) % Frames
			r := 5 - 3.5*float64(age)/float64(Frames-1)
			d = math.Min(d, draw.Circle(x, y, 32+22*math.Sin(a), 32-22*math.Cos(a), r))
		}
		return d
	},
}
