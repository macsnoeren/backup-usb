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
	"image/color"

	"github.com/macsnoeren/backup-usb/internal/draw"
	"github.com/macsnoeren/backup-usb/internal/gui/glyph"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// glyphFor is the pictogram of a state.
func glyphFor(s State) glyph.Kind {
	switch s {
	case StateChecking, StateBusy, StateVerifying, StateCopying:
		return glyph.Spinner
	case StateDone:
		return glyph.Check
	case StateDoneWarning:
		return glyph.Warning
	case StateFailed:
		return glyph.Cross
	case StateSkipped, StateOtherBackup, StateNeedsUpdate:
		return glyph.Clock
	default: // no disk, the wrong disk, an unknown disk
		return glyph.Plug
	}
}

// toneOf is the theme state of a view: its colour, or Busy while it runs.
func toneOf(v View) theme.State {
	switch v.Color {
	case Green:
		return theme.Success
	case Orange:
		return theme.Warning
	case Red:
		return theme.Error
	}
	if v.State.Running() || v.State == StateChecking {
		return theme.Busy
	}
	return theme.Neutral
}

// cardSpec is everything the picture of the status card depends on, so
// it can be cached and tested.
type cardSpec struct {
	W, H, DPI int
	Palette   theme.Palette
	Tone      theme.State
	Glyph     glyph.Kind
	Frame     int
}

// renderCard draws the card: a rounded panel with a border, an accent bar
// in the colour of the tone and the glyph, on the window background. The
// texts are controls on top of it and are not part of the picture.
func renderCard(s cardSpec) *image.NRGBA {
	px := func(v int) float64 { return float64(theme.Px(v, s.DPI)) }
	w, h := float64(s.W), float64(s.H)
	bg := draw.Bytes(s.Palette.Background.R, s.Palette.Background.G, s.Palette.Background.B)
	card := draw.Bytes(s.Palette.Card.R, s.Palette.Card.G, s.Palette.Card.B)
	border := draw.Bytes(s.Palette.Border.R, s.Palette.Border.G, s.Palette.Border.B)
	accent := s.Palette.ForState(s.Tone)
	bar := draw.Bytes(accent.R, accent.G, accent.B)
	radius, stroke := px(theme.Default.Radius), px(theme.Default.Stroke)
	if s.Palette.HighContrast {
		radius = 0
	}
	barRect := cardBar(s.W, s.H, s.DPI)
	img := draw.Render(s.W, s.H, 3, func(x, y float64) (draw.RGB, bool) {
		d := draw.RoundRect(x, y, 0, 0, w, h, radius)
		switch {
		case d > 0:
			return bg, true
		case d > -stroke:
			return border, true
		case draw.RoundRect(x, y, float64(barRect.X), float64(barRect.Y), float64(barRect.Right()), float64(barRect.Bottom()), float64(barRect.W)/2) <= 0:
			return bar, true
		default:
			return card, true
		}
	})
	g := cardGlyph(s.W, s.H, s.DPI)
	draw.Over(img, glyph.Draw(s.Glyph, g.W, accent, s.Frame), g.X, g.Y)
	return img
}

// cardBar is the accent bar inside a card of w by h: a thin rounded strip
// along the left edge.
func cardBar(w, h, dpi int) Rect {
	m, bw := theme.Px(12, dpi), theme.Px(6, dpi)
	_ = w
	return Rect{m, m, bw, h - 2*m}
}

// cardGlyph is the square the glyph fills inside a card of w by h.
func cardGlyph(w, h, dpi int) Rect {
	size := theme.Px(64, dpi)
	bar := cardBar(w, h, dpi)
	return Rect{bar.Right() + theme.Px(18, dpi), (h - size) / 2, size, size}
}

// opaque reports whether every pixel of the image is opaque, which the
// window needs to blit it without blending.
func opaque(img *image.NRGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 255 {
			return false
		}
	}
	return true
}

// nrgba is a convenience for tests.
func nrgba(c theme.Color) color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255} }
