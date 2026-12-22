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
	"github.com/macsnoeren/backup-usb/internal/gui/glyph"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// ButtonKind is how a button looks.
type ButtonKind int

// The kinds: the one action, the rest, and the small picture buttons.
const (
	Primary    ButtonKind = iota // filled with the accent colour
	Secondary                    // outlined
	IconButton                   // outlined, a glyph instead of text
)

// ButtonState is what the user is doing with a button.
type ButtonState struct{ Hover, Pressed, Focus, Disabled bool }

// ButtonLook are the colours to paint a button with.
type ButtonLook struct {
	Backdrop theme.Color // what the button stands on, for the corners
	Fill     theme.Color
	Border   theme.Color
	Text     theme.Color
	Ring     bool // draw the focus ring
}

// ButtonColors decides the look of a button of a kind in a state for a
// palette; onCard says it stands on the card, not on the window. In high
// contrast the system colours are used as they are: the window then
// leaves the painting to Windows anyway.
func ButtonColors(kind ButtonKind, st ButtonState, p theme.Palette, onCard bool) ButtonLook {
	look := ButtonLook{Backdrop: p.Background, Ring: st.Focus && !st.Disabled}
	if onCard {
		look.Backdrop = p.Card
	}
	if p.HighContrast {
		look.Fill, look.Border, look.Text = p.Background, p.Text, p.Text
		if kind == Primary {
			look.Fill, look.Text = p.Accent, p.OnAccent
		}
		return look
	}
	shift := 0.0 // towards the text colour: hover a little, pressed more
	switch {
	case st.Pressed:
		shift = 0.16
	case st.Hover:
		shift = 0.08
	}
	if kind == Primary {
		look.Fill, look.Border, look.Text = p.Accent, p.Accent, p.OnAccent
		if st.Disabled {
			look.Fill, look.Border, look.Text = p.Border, p.Border, p.TextSecondary
			return look
		}
		look.Fill = mixColor(p.Accent, p.OnAccent, shift)
		look.Border = look.Fill
		return look
	}
	look.Fill, look.Border, look.Text = p.Card, p.Border, p.Text
	if onCard {
		look.Fill = p.Background
	}
	if st.Disabled {
		look.Text = p.TextSecondary
		return look
	}
	look.Fill = mixColor(look.Fill, p.Text, shift)
	return look
}

// mixColor blends a towards b by t.
func mixColor(a, b theme.Color, t float64) theme.Color {
	m := draw.Mix(draw.Bytes(a.R, a.G, a.B), draw.Bytes(b.R, b.G, b.B), t)
	return theme.Color{R: uint8(m.R + 0.5), G: uint8(m.G + 0.5), B: uint8(m.B + 0.5)}
}

// buttonSpec is what the picture of a button depends on.
type buttonSpec struct {
	W, H, DPI int
	Look      ButtonLook
	Icon      bool       // draw Glyph in the middle
	Glyph     glyph.Kind // the glyph of an icon button
}

// buttonGlyphSize is the side of the glyph on an icon button, in points.
const buttonGlyphSize = 16

// buttonFace renders the whole picture of a button except a text label:
// the body and, for an icon button, the glyph in the text colour.
func buttonFace(s buttonSpec) *image.NRGBA {
	img := renderButton(s)
	if s.Icon {
		size := min(theme.Px(buttonGlyphSize, s.DPI), s.W, s.H)
		g := glyph.Draw(s.Glyph, size, s.Look.Text, 0)
		draw.Over(img, g, (s.W-size)/2, (s.H-size)/2)
	}
	return img
}

// renderButton draws the body of a button: the backdrop in the corners, a
// rounded rectangle with a border, and the focus ring just inside the
// edge. The text or glyph is drawn on top by the window.
func renderButton(s buttonSpec) *image.NRGBA {
	px := func(v int) float64 { return float64(theme.Px(v, s.DPI)) }
	w, h := float64(s.W), float64(s.H)
	to := func(c theme.Color) draw.RGB { return draw.Bytes(c.R, c.G, c.B) }
	backdrop, fill, border, text := to(s.Look.Backdrop), to(s.Look.Fill), to(s.Look.Border), to(s.Look.Text)
	radius, stroke := px(4), px(1)
	return draw.Render(s.W, s.H, 3, func(x, y float64) (draw.RGB, bool) {
		d := draw.RoundRect(x, y, 0, 0, w, h, radius)
		switch {
		case d > 0:
			return backdrop, true
		case d > -stroke:
			return border, true
		case s.Look.Ring && d > -3*stroke && d <= -2*stroke:
			return text, true
		default:
			return fill, true
		}
	})
}
