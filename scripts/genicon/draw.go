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

package main

import (
	"image"
	"math"

	"github.com/macsnoeren/backup-usb/internal/draw"
)

// The icon is drawn from shapes on a 256x256 grid: a USB stick on a blue
// tile with a green "checked" badge. Every size is drawn on its own (with
// supersampling, internal/draw) instead of scaled, so it stays sharp.

type rgb = draw.RGB

var (
	tileTop    = rgb{R: 0x3B, G: 0x8E, B: 0xF0}
	tileBottom = rgb{R: 0x17, G: 0x45, B: 0x9E}
	white      = rgb{R: 0xFF, G: 0xFF, B: 0xFF}
	stickShade = rgb{R: 0xDC, G: 0xE8, B: 0xF8}
	metal      = rgb{R: 0xB9, G: 0xC9, B: 0xDE}
	hole       = rgb{R: 0x2A, G: 0x5F, B: 0xB8}
	green      = rgb{R: 0x22, G: 0xA0, B: 0x5B}
)

var (
	roundRect = draw.RoundRect
	circle    = draw.Circle
	segment   = draw.Segment
	mix       = draw.Mix
)

// at is the color at a point; ok is false outside the tile. Small icons get
// fewer details and a larger badge.
func at(x, y float64, small bool) (c rgb, ok bool) {
	if roundRect(x, y, 6, 6, 250, 250, 54) > 0 {
		return rgb{}, false
	}
	c = mix(tileTop, tileBottom, (x*0.25+y*0.75)/256)

	// The stick: connector, then body.
	if roundRect(x, y, 78, 34, 148, 110, 8) <= 0 {
		c = metal
		if !small && (roundRect(x, y, 91, 52, 106, 74, 3) <= 0 || roundRect(x, y, 120, 52, 135, 74, 3) <= 0) {
			c = hole
		}
	}
	if roundRect(x, y, 56, 92, 170, 226, 22) <= 0 {
		c = white
		if x > 138 {
			c = mix(white, stickShade, math.Min(1, (x-138)/20))
		}
	}

	// The badge, with a gap in the color of the tile around it.
	bx, by, br, gap, line := 180.0, 182.0, 54.0, 11.0, 18.0
	if small {
		bx, by, br, gap, line = 174, 176, 68, 14, 28
	}
	if circle(x, y, bx, by, br+gap) <= 0 {
		c = mix(tileTop, tileBottom, (x*0.25+y*0.75)/256)
	}
	if circle(x, y, bx, by, br) <= 0 {
		c = green
	}
	k := br / 54
	if segment(x, y, bx-25*k, by+2*k, bx-7*k, by+20*k, line) <= 0 || segment(x, y, bx-7*k, by+20*k, bx+25*k, by-17*k, line) <= 0 {
		c = white
	}
	return c, true
}

// draw renders the icon at size pixels: 8 by 8 samples per pixel on the
// 256 grid.
func draw256(size int) *image.NRGBA {
	small := size <= 24
	return draw.Render(size, size, 8, func(x, y float64) (rgb, bool) {
		return at(x*256/float64(size), y*256/float64(size), small)
	})
}
