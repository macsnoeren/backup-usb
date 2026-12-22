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

// Package theme holds the colours, type scale and spacing of the window as
// plain values, so that the Windows code only paints what this package
// decides and every decision can be tested on Linux.
package theme

import "math"

// Color is an sRGB colour.
type Color struct{ R, G, B uint8 }

// RGB makes a Color from a 0xRRGGBB value, as colours are written in
// design documents.
func RGB(v uint32) Color { return Color{uint8(v >> 16 & 0xFF), uint8(v >> 8 & 0xFF), uint8(v & 0xFF)} }

// Colorref is the colour as Win32 wants it (COLORREF: 0x00BBGGRR).
func (c Color) Colorref() uint32 { return uint32(c.B)<<16 | uint32(c.G)<<8 | uint32(c.R) }

// luminance is the relative luminance of WCAG 2.
func (c Color) luminance() float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// Contrast is the WCAG 2 contrast ratio between two colours, 1 to 21.
// Text needs 4.5:1 against what it stands on; large text and graphics 3:1.
func Contrast(a, b Color) float64 {
	la, lb := a.luminance(), b.luminance()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// MinTextContrast and MinGraphicContrast are the WCAG AA limits.
const (
	MinTextContrast    = 4.5
	MinGraphicContrast = 3
)

// State is what the status card and the accent bar express.
type State int

// The states, from calm to alarming.
const (
	Neutral State = iota // waiting, nothing to report
	Busy                 // a backup, check or copy is running
	Success              // all is well
	Warning              // done, with something to look at
	Error                // failed
)

// States lists every State, for tests and glyph tables.
var States = []State{Neutral, Busy, Success, Warning, Error}

// Palette is one set of colours. Every text colour reads against
// Background and Card; OnAccent reads against Accent (primary buttons).
type Palette struct {
	Name          string
	Background    Color // the window
	Card          Color // panels on the window
	Border        Color // around a card or a secondary button
	Text          Color
	TextSecondary Color
	Accent        Color // primary button, progress, focus
	OnAccent      Color // text on Accent
	Success       Color
	Warning       Color
	Error         Color
	// HighContrast means the colours came from the system and the window
	// must not paint its own decorations (flat, standard controls).
	HighContrast bool
}

// Light is the palette for the light Windows theme.
func Light() Palette {
	return Palette{
		Name:          "light",
		Background:    RGB(0xF3F3F3),
		Card:          RGB(0xFFFFFF),
		Border:        RGB(0xE0E0E0),
		Text:          RGB(0x1B1B1B),
		TextSecondary: RGB(0x5D5D5D),
		Accent:        RGB(0x005FB8),
		OnAccent:      RGB(0xFFFFFF),
		Success:       RGB(0x0F7B0F),
		Warning:       RGB(0x9D5D00),
		Error:         RGB(0xC42B1C),
	}
}

// Dark is the palette for the dark Windows theme.
func Dark() Palette {
	return Palette{
		Name:          "dark",
		Background:    RGB(0x202020),
		Card:          RGB(0x2B2B2B),
		Border:        RGB(0x3D3D3D),
		Text:          RGB(0xFFFFFF),
		TextSecondary: RGB(0xC5C5C5),
		Accent:        RGB(0x60CDFF),
		OnAccent:      RGB(0x000000),
		Success:       RGB(0x6CCB5F),
		Warning:       RGB(0xFCE100),
		Error:         RGB(0xFF99A4),
	}
}

// SystemColors are the colours Windows reports (GetSysColor) in a high
// contrast theme.
type SystemColors struct {
	Window, WindowText, Highlight, HighlightText, GrayText, ButtonFace, ButtonText, WindowFrame Color
}

// HighContrast is the palette for a high contrast theme: only system
// colours, so the user's choices are respected, and no own decorations.
func HighContrast(sys SystemColors) Palette {
	return Palette{
		Name:          "high-contrast",
		Background:    sys.Window,
		Card:          sys.Window,
		Border:        sys.WindowFrame,
		Text:          sys.WindowText,
		TextSecondary: sys.GrayText,
		Accent:        sys.Highlight,
		OnAccent:      sys.HighlightText,
		Success:       sys.WindowText,
		Warning:       sys.WindowText,
		Error:         sys.WindowText,
		HighContrast:  true,
	}
}

// Detect chooses the palette for what Windows reports: a high contrast
// theme wins and uses only the system colours; otherwise light or dark,
// with the user's accent colour when it reads (a zero accent means none
// was reported).
func Detect(light, highContrast bool, accent Color, sys SystemColors) Palette {
	if highContrast {
		return HighContrast(sys)
	}
	p := Light()
	if !light {
		p = Dark()
	}
	if accent == (Color{}) {
		return p
	}
	return WithAccent(p, accent)
}

// IsDark reports whether the background is closer to black than to white,
// which is what the title bar follows.
func (p Palette) IsDark() bool {
	return Contrast(p.Background, RGB(0x000000)) < Contrast(p.Background, RGB(0xFFFFFF))
}

// WithAccent returns the palette with the user's accent colour, when text
// still reads on it and it shows against the background; otherwise the
// palette's own accent stays. OnAccent is white when white reads, as
// Windows paints its own accent buttons, else black.
func WithAccent(p Palette, accent Color) Palette {
	if p.HighContrast {
		return p
	}
	white, black := RGB(0xFFFFFF), RGB(0x000000)
	on := white
	if Contrast(white, accent) < MinTextContrast {
		on = black
	}
	if Contrast(on, accent) < MinTextContrast || Contrast(accent, p.Background) < MinGraphicContrast {
		return p
	}
	p.Accent, p.OnAccent = accent, on
	return p
}

// ForState is the colour that expresses a state: the accent bar of the
// card, the headline, the progress bar.
func (p Palette) ForState(s State) Color {
	switch s {
	case Success:
		return p.Success
	case Warning:
		return p.Warning
	case Error:
		return p.Error
	case Busy:
		return p.Accent
	default:
		return p.TextSecondary
	}
}

// Scale is the type scale and spacing, in points and in pixels at 96 DPI.
type Scale struct {
	Heading, Body, Caption, Button float64 // points
	Grid, Radius, Stroke           int     // pixels at 96 DPI
}

// Default is the scale of the design: heading 20 pt, text 10.5 pt,
// caption 9 pt, buttons 10.5 pt, an 8 px grid and 8 px corners.
var Default = Scale{Heading: 20, Body: 10.5, Caption: 9, Button: 10.5, Grid: 8, Radius: 8, Stroke: 1}

// Px scales a length given in pixels at 96 DPI to dpi, rounded; a length
// that is not zero never becomes zero.
func Px(v, dpi int) int {
	if v == 0 {
		return 0
	}
	out := (v*dpi + 48) / 96
	if out == 0 {
		return 1
	}
	return out
}

// PointsPx is the height in pixels of a font of pt points at dpi, as
// CreateFont wants it (negative heights are the caller's business).
func PointsPx(pt float64, dpi int) int {
	return int(math.Round(pt * float64(dpi) / 72))
}

// Grid returns n grid units at dpi.
func (s Scale) GridPx(n, dpi int) int { return Px(n*s.Grid, dpi) }
