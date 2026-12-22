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
	"testing"

	"github.com/macsnoeren/backup-usb/internal/gui/glyph"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

func TestButtonFace(t *testing.T) {
	p := theme.Light()
	look := ButtonColors(IconButton, ButtonState{}, p, false)
	spec := buttonSpec{W: 36, H: 24, DPI: 96, Look: look, Icon: true, Glyph: glyph.Gear}
	img := buttonFace(spec)
	if !opaque(img) {
		t.Fatal("not opaque")
	}
	// The gear ring, 3 px right of the middle, is the text colour; the plain face is the fill.
	if c := img.NRGBAAt(21, 12); c != nrgba(look.Text) {
		t.Errorf("ring %+v, want %+v", c, look.Text)
	}
	plain := buttonFace(buttonSpec{W: 36, H: 24, DPI: 96, Look: look})
	if c := plain.NRGBAAt(18, 12); c != nrgba(look.Fill) {
		t.Errorf("plain middle %+v, want %+v", c, look.Fill)
	}
	// A glyph never grows past the button.
	tiny := buttonFace(buttonSpec{W: 8, H: 8, DPI: 192, Look: look, Icon: true, Glyph: glyph.Help})
	if tiny.Bounds().Dx() != 8 || !opaque(tiny) {
		t.Errorf("tiny: %v", tiny.Bounds())
	}
}

func TestButtonColors(t *testing.T) {
	light, dark := theme.Light(), theme.Dark()
	hc := theme.HighContrast(theme.SystemColors{Window: theme.RGB(0), WindowText: theme.RGB(0xFFFFFF), Highlight: theme.RGB(0x1AEBFF), HighlightText: theme.RGB(0), GrayText: theme.RGB(0x3FF23F), ButtonFace: theme.RGB(0), ButtonText: theme.RGB(0xFFFFFF), WindowFrame: theme.RGB(0xFFFFFF)})
	none := ButtonState{}
	for _, p := range []theme.Palette{light, dark} {
		pri := ButtonColors(Primary, none, p, true)
		if pri.Fill != p.Accent || pri.Text != p.OnAccent || pri.Backdrop != p.Card {
			t.Errorf("%s primary: %+v", p.Name, pri)
		}
		sec := ButtonColors(Secondary, none, p, false)
		if sec.Fill != p.Card || sec.Border != p.Border || sec.Text != p.Text || sec.Backdrop != p.Background {
			t.Errorf("%s secondary: %+v", p.Name, sec)
		}
		if ic := ButtonColors(IconButton, none, p, false); ic != sec {
			t.Errorf("%s icon differs from secondary: %+v", p.Name, ic)
		}
		// Text keeps reading in every state.
		for _, kind := range []ButtonKind{Primary, Secondary, IconButton} {
			for _, st := range []ButtonState{none, {Hover: true}, {Pressed: true}, {Focus: true}, {Disabled: true}, {Hover: true, Focus: true}} {
				l := ButtonColors(kind, st, p, false)
				if c := theme.Contrast(l.Text, l.Fill); c < theme.MinTextContrast {
					t.Errorf("%s kind %d %+v: text contrast %.2f", p.Name, kind, st, c)
				}
				if l.Ring != (st.Focus && !st.Disabled) {
					t.Errorf("%s kind %d %+v: ring %v", p.Name, kind, st, l.Ring)
				}
			}
			normal, hover, pressed := ButtonColors(kind, none, p, false), ButtonColors(kind, ButtonState{Hover: true}, p, false), ButtonColors(kind, ButtonState{Pressed: true}, p, false)
			if normal.Fill == hover.Fill || hover.Fill == pressed.Fill || normal.Fill == pressed.Fill {
				t.Errorf("%s kind %d: hover and pressed do not show", p.Name, kind)
			}
			dis := ButtonColors(kind, ButtonState{Disabled: true}, p, false)
			if dis.Text != p.TextSecondary {
				t.Errorf("%s kind %d disabled: %+v", p.Name, kind, dis)
			}
			if ButtonColors(kind, ButtonState{Disabled: true, Hover: true}, p, false) != dis {
				t.Errorf("%s kind %d: hover changes a disabled button", p.Name, kind)
			}
		}
	}
	// High contrast: only system colours, hover changes nothing.
	for _, kind := range []ButtonKind{Primary, Secondary, IconButton} {
		a, b := ButtonColors(kind, none, hc, false), ButtonColors(kind, ButtonState{Hover: true, Pressed: true}, hc, false)
		if a != b {
			t.Errorf("high contrast kind %d: hover changes the look", kind)
		}
		for _, c := range []theme.Color{a.Fill, a.Border, a.Text, a.Backdrop} {
			if c != hc.Background && c != hc.Text && c != hc.Accent && c != hc.OnAccent {
				t.Errorf("high contrast kind %d: %+v is not a system colour", kind, c)
			}
		}
	}
	if m := mixColor(theme.RGB(0x000000), theme.RGB(0xFFFFFF), 0.5); m != (theme.Color{R: 128, G: 128, B: 128}) {
		t.Errorf("mixColor: %+v", m)
	}
}

func TestRenderButton(t *testing.T) {
	p := theme.Light()
	for _, dpi := range []int{96, 192} {
		w, h := theme.Px(120, dpi), theme.Px(24, dpi)
		look := ButtonColors(Primary, ButtonState{Focus: true}, p, true)
		img := renderButton(buttonSpec{W: w, H: h, DPI: dpi, Look: look})
		if img.Bounds().Dx() != w || img.Bounds().Dy() != h || !opaque(img) {
			t.Fatalf("dpi %d: %v opaque=%v", dpi, img.Bounds(), opaque(img))
		}
		if c := img.NRGBAAt(0, 0); c != nrgba(p.Card) {
			t.Errorf("dpi %d: corner %+v, want the card", dpi, c)
		}
		if c := img.NRGBAAt(w/2, h/2); c != nrgba(look.Fill) {
			t.Errorf("dpi %d: middle %+v, want the fill", dpi, c)
		}
		// The ring sits inside the border, in the text colour.
		ring := theme.Px(2, dpi)
		if c := img.NRGBAAt(w/2, ring); c != nrgba(look.Text) {
			t.Errorf("dpi %d: ring %+v, want %+v", dpi, c, look.Text)
		}
		noRing := renderButton(buttonSpec{W: w, H: h, DPI: dpi, Look: ButtonColors(Primary, ButtonState{}, p, true)})
		if c := noRing.NRGBAAt(w/2, ring); c != nrgba(p.Accent) {
			t.Errorf("dpi %d: without focus %+v", dpi, c)
		}
	}
}
