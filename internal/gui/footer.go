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

package gui

import (
	"image"

	"github.com/macsnoeren/backup-usb/internal/draw"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// footerSpec is everything the picture of a footer card depends on. The
// texts are drawn on top by the window.
type footerSpec struct {
	W, H, DPI int
	Palette   theme.Palette
	Tone      theme.State // of the badge
	FreePct   int         // -1: no bar
	Missing   bool        // dashed look: a muted border, no bar
}

// lowSpace is the free percentage under which the bar warns.
const lowSpace = 10

// renderFooterCard draws a card: a rounded panel with a border, the
// badge pill in the colour of the tone and the free-space bar.
func renderFooterCard(s footerSpec) *image.NRGBA {
	px := func(v int) float64 { return float64(theme.Px(v, s.DPI)) }
	to := func(c theme.Color) draw.RGB { return draw.Bytes(c.R, c.G, c.B) }
	p := s.Palette
	w, h := float64(s.W), float64(s.H)
	bg, card, border, track := to(p.Background), to(p.Card), to(p.Border), to(p.Border)
	badge := to(p.ForState(s.Tone))
	fill := to(p.Accent)
	if s.FreePct >= 0 && s.FreePct < lowSpace {
		fill = to(p.Warning)
	}
	if s.Missing {
		card = bg
	}
	radius, stroke := px(theme.Default.Radius), px(theme.Default.Stroke)
	if p.HighContrast {
		radius = 0
	}
	parts := footerParts(s.W, s.H, s.DPI)
	b, bar := parts.Badge, parts.Bar
	barFill := bar
	barFill.W = 0
	if s.FreePct >= 0 && !s.Missing {
		barFill.W = bar.W * min(s.FreePct, 100) / 100
	}
	rr := func(x, y float64, r Rect, radius float64) float64 {
		return draw.RoundRect(x, y, float64(r.X), float64(r.Y), float64(r.Right()), float64(r.Bottom()), radius)
	}
	return draw.Render(s.W, s.H, 3, func(x, y float64) (draw.RGB, bool) {
		d := draw.RoundRect(x, y, 0, 0, w, h, radius)
		switch {
		case d > 0:
			return bg, true
		case d > -stroke:
			return border, true
		case rr(x, y, b, float64(b.H)/2) <= 0:
			return badge, true
		case !s.Missing && s.FreePct >= 0 && barFill.W > 0 && rr(x, y, barFill, float64(bar.H)/2) <= 0:
			return fill, true
		case !s.Missing && s.FreePct >= 0 && rr(x, y, bar, float64(bar.H)/2) <= 0:
			return track, true
		default:
			return card, true
		}
	})
}

// badgeText is the text colour on a badge of a tone: white where it
// reads, black otherwise, and the palette's own choice in high contrast.
func badgeText(p theme.Palette, tone theme.State) theme.Color {
	if p.HighContrast {
		return p.OnAccent
	}
	on := p.ForState(tone)
	white, black := theme.RGB(0xFFFFFF), theme.RGB(0x000000)
	if theme.Contrast(white, on) >= theme.MinTextContrast {
		return white
	}
	return black
}
