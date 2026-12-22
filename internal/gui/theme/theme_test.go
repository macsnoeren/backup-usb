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

package theme

import (
	"math"
	"testing"
)

func sys() SystemColors {
	return SystemColors{
		Window: RGB(0x000000), WindowText: RGB(0xFFFFFF), Highlight: RGB(0x1AEBFF), HighlightText: RGB(0x000000),
		GrayText: RGB(0x3FF23F), ButtonFace: RGB(0x000000), ButtonText: RGB(0xFFFFFF), WindowFrame: RGB(0xFFFFFF),
	}
}

func palettes() []Palette { return []Palette{Light(), Dark(), HighContrast(sys())} }

// Text must read on the window and on a card, button text on the accent,
// and the state colours as text on the window (the headline).
func TestContrast(t *testing.T) {
	for _, p := range palettes() {
		for name, pair := range map[string][2]Color{
			"text/background":            {p.Text, p.Background},
			"text/card":                  {p.Text, p.Card},
			"secondary/background":       {p.TextSecondary, p.Background},
			"secondary/card":             {p.TextSecondary, p.Card},
			"on accent/accent":           {p.OnAccent, p.Accent},
			"success/background":         {p.Success, p.Background},
			"warning/background":         {p.Warning, p.Background},
			"error/background":           {p.Error, p.Background},
			"success/card":               {p.Success, p.Card},
			"warning/card":               {p.Warning, p.Card},
			"error/card":                 {p.Error, p.Card},
			"neutral state/background":   {p.ForState(Neutral), p.Background},
			"busy state text/background": {p.ForState(Busy), p.Background},
		} {
			if c := Contrast(pair[0], pair[1]); c < MinTextContrast {
				t.Errorf("%s: %s contrast %.2f < %.1f", p.Name, name, c, MinTextContrast)
			}
		}
		for name, pair := range map[string][2]Color{
			"accent/background": {p.Accent, p.Background},
			"border/background": {p.Border, p.Background},
		} {
			want := float64(MinGraphicContrast)
			if name == "border/background" {
				want = 1.1 // a border only needs to be visible
			}
			if c := Contrast(pair[0], pair[1]); c < want {
				t.Errorf("%s: %s contrast %.2f < %.1f", p.Name, name, c, want)
			}
		}
	}
}

func TestContrastFormula(t *testing.T) {
	white, black := RGB(0xFFFFFF), RGB(0x000000)
	if c := Contrast(white, black); math.Abs(c-21) > 0.01 {
		t.Fatalf("white/black = %.3f", c)
	}
	if c := Contrast(black, white); math.Abs(c-21) > 0.01 {
		t.Fatalf("order matters: %.3f", c)
	}
	if c := Contrast(white, white); c != 1 {
		t.Fatalf("same colour = %.3f", c)
	}
	// A known pair: #767676 on white is the classic 4.54:1.
	if c := Contrast(RGB(0x767676), white); math.Abs(c-4.54) > 0.01 {
		t.Fatalf("#767676/white = %.3f", c)
	}
}

func TestColorref(t *testing.T) {
	c := RGB(0x11AAFF)
	if c != (Color{0x11, 0xAA, 0xFF}) {
		t.Fatalf("RGB: %+v", c)
	}
	if got := c.Colorref(); got != 0x00FFAA11 {
		t.Fatalf("Colorref = %#x", got)
	}
}

func TestEveryStateHasAColour(t *testing.T) {
	if len(States) != int(Error)+1 {
		t.Fatalf("States lists %d of %d", len(States), int(Error)+1)
	}
	for _, p := range palettes() {
		seen := map[Color]State{}
		for _, s := range States {
			c := p.ForState(s)
			if c == (Color{}) && !p.HighContrast {
				t.Errorf("%s: state %d has no colour", p.Name, s)
			}
			if prev, dup := seen[c]; dup && !p.HighContrast && s != Neutral && prev != Neutral {
				t.Errorf("%s: states %d and %d share %+v", p.Name, prev, s, c)
			}
			seen[c] = s
		}
		if p.ForState(State(99)) != p.TextSecondary {
			t.Errorf("%s: unknown state is not neutral", p.Name)
		}
	}
}

// High contrast uses only the colours the system gave and paints nothing
// of its own.
func TestHighContrastUsesSystemColours(t *testing.T) {
	s := sys()
	p := HighContrast(s)
	if !p.HighContrast {
		t.Fatal("flag not set")
	}
	allowed := map[Color]bool{s.Window: true, s.WindowText: true, s.Highlight: true, s.HighlightText: true, s.GrayText: true, s.ButtonFace: true, s.ButtonText: true, s.WindowFrame: true}
	for name, c := range map[string]Color{
		"background": p.Background, "card": p.Card, "border": p.Border, "text": p.Text, "secondary": p.TextSecondary,
		"accent": p.Accent, "on accent": p.OnAccent, "success": p.Success, "warning": p.Warning, "error": p.Error,
	} {
		if !allowed[c] {
			t.Errorf("%s: %+v is not a system colour", name, c)
		}
	}
	if WithAccent(p, RGB(0x005FB8)) != p {
		t.Error("accent changed in high contrast")
	}
	if Light().HighContrast || Dark().HighContrast {
		t.Error("light or dark marked high contrast")
	}
}

func TestWithAccent(t *testing.T) {
	tests := []struct {
		name   string
		base   Palette
		accent Color
		taken  bool
		on     Color
	}{
		{"windows blue on light", Light(), RGB(0x0078D4), true, RGB(0xFFFFFF)},
		{"dark red on light", Light(), RGB(0x8B0000), true, RGB(0xFFFFFF)},
		{"yellow on light: unreadable, kept", Light(), RGB(0xFFF100), false, Color{}},
		{"near background on light: invisible, kept", Light(), RGB(0xEEEEEE), false, Color{}},
		{"light blue on dark", Dark(), RGB(0x4CC2FF), true, RGB(0x000000)},
		{"dark navy on dark: invisible, kept", Dark(), RGB(0x101840), false, Color{}},
		{"white on dark", Dark(), RGB(0xFFFFFF), true, RGB(0x000000)},
	}
	for _, tt := range tests {
		got := WithAccent(tt.base, tt.accent)
		if tt.taken {
			if got.Accent != tt.accent || got.OnAccent != tt.on {
				t.Errorf("%s: accent %+v on %+v", tt.name, got.Accent, got.OnAccent)
			}
			if c := Contrast(got.OnAccent, got.Accent); c < MinTextContrast {
				t.Errorf("%s: text on accent %.2f", tt.name, c)
			}
		} else if got != tt.base {
			t.Errorf("%s: accent taken: %+v", tt.name, got.Accent)
		}
	}
}

func TestPxScalesLinearly(t *testing.T) {
	for _, tt := range []struct{ v, dpi, want int }{
		{8, 96, 8}, {8, 120, 10}, {8, 144, 12}, {8, 192, 16}, {0, 192, 0}, {1, 96, 1}, {1, 144, 2}, {1, 120, 1}, {100, 96, 100}, {100, 144, 150}, {3, 25, 1}, {1, 10, 1},
	} {
		if got := Px(tt.v, tt.dpi); got != tt.want {
			t.Errorf("Px(%d, %d) = %d, want %d", tt.v, tt.dpi, got, tt.want)
		}
	}
	// Doubling the DPI doubles every length exactly.
	for v := 1; v < 200; v++ {
		if Px(v, 192) != 2*Px(v, 96) {
			t.Errorf("Px(%d) not linear: %d vs %d", v, Px(v, 192), Px(v, 96))
		}
	}
	if Default.GridPx(2, 144) != 24 || Default.GridPx(1, 96) != 8 {
		t.Errorf("GridPx: %d %d", Default.GridPx(2, 144), Default.GridPx(1, 96))
	}
}

func TestPointsPx(t *testing.T) {
	for _, tt := range []struct {
		pt   float64
		dpi  int
		want int
	}{
		{Default.Heading, 96, 27}, {Default.Body, 96, 14}, {Default.Caption, 96, 12}, {Default.Button, 96, 14},
		{Default.Heading, 144, 40}, {Default.Body, 192, 28}, {9, 120, 15},
	} {
		if got := PointsPx(tt.pt, tt.dpi); got != tt.want {
			t.Errorf("PointsPx(%.1f, %d) = %d, want %d", tt.pt, tt.dpi, got, tt.want)
		}
	}
	if Default.Heading <= Default.Body || Default.Body <= Default.Caption || Default.Grid != 8 || Default.Radius != 8 {
		t.Errorf("scale out of order: %+v", Default)
	}
}

func TestDetect(t *testing.T) {
	s := sys()
	blue := RGB(0x0078D4)
	tests := []struct {
		name          string
		light, hc     bool
		accent        Color
		wantName      string
		wantAccent    Color
		wantDark, hcf bool
	}{
		{"light, no accent", true, false, Color{}, "light", Light().Accent, false, false},
		{"light with accent", true, false, blue, "light", blue, false, false},
		{"dark, no accent", false, false, Color{}, "dark", Dark().Accent, true, false},
		{"dark with accent", false, false, RGB(0x4CC2FF), "dark", RGB(0x4CC2FF), true, false},
		{"dark, unreadable accent kept out", false, false, RGB(0x101840), "dark", Dark().Accent, true, false},
		{"high contrast wins over light", true, true, blue, "high-contrast", s.Highlight, true, true},
		{"high contrast wins over dark", false, true, Color{}, "high-contrast", s.Highlight, true, true},
	}
	for _, tt := range tests {
		got := Detect(tt.light, tt.hc, tt.accent, s)
		if got.Name != tt.wantName || got.Accent != tt.wantAccent || got.IsDark() != tt.wantDark || got.HighContrast != tt.hcf {
			t.Errorf("%s: %s accent %+v dark %v hc %v", tt.name, got.Name, got.Accent, got.IsDark(), got.HighContrast)
		}
	}
	if Light().IsDark() || !Dark().IsDark() {
		t.Error("IsDark on the fixed palettes")
	}
	white := SystemColors{Window: RGB(0xFFFFFF), WindowText: RGB(0x000000), Highlight: RGB(0x000080), HighlightText: RGB(0xFFFFFF), GrayText: RGB(0x606060), ButtonFace: RGB(0xFFFFFF), ButtonText: RGB(0x000000), WindowFrame: RGB(0x000000)}
	if HighContrast(white).IsDark() {
		t.Error("white high contrast is dark")
	}
}
