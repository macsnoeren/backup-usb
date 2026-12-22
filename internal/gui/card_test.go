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
	"bytes"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/gui/glyph"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

var allStates = []State{StateChecking, StateNoDisk, StateWrongDisk, StateUnknownDisk, StateBusy, StateVerifying, StateCopying, StateDone, StateDoneWarning, StateFailed, StateNeedsUpdate, StateSkipped, StateOtherBackup}

func TestGlyphForEveryState(t *testing.T) {
	want := map[State]glyph.Kind{
		StateChecking: glyph.Spinner, StateBusy: glyph.Spinner, StateVerifying: glyph.Spinner, StateCopying: glyph.Spinner,
		StateNoDisk: glyph.Plug, StateWrongDisk: glyph.Plug, StateUnknownDisk: glyph.Plug,
		StateDone: glyph.Check, StateDoneWarning: glyph.Warning, StateFailed: glyph.Cross,
		StateSkipped: glyph.Clock, StateOtherBackup: glyph.Clock, StateNeedsUpdate: glyph.Clock,
	}
	for _, s := range allStates {
		k, ok := want[s]
		if !ok {
			t.Fatalf("state %s not in the test table", s)
		}
		if got := glyphFor(s); got != k {
			t.Errorf("glyphFor(%s) = %s, want %s", s, glyph.Names[got], glyph.Names[k])
		}
	}
	if glyphFor(State("new")) != glyph.Plug {
		t.Error("unknown state has no glyph")
	}
}

func TestToneOf(t *testing.T) {
	for _, tt := range []struct {
		v    View
		want theme.State
	}{
		{View{State: StateDone, Color: Green}, theme.Success},
		{View{State: StateDoneWarning, Color: Orange}, theme.Warning},
		{View{State: StateFailed, Color: Red}, theme.Error},
		{View{State: StateBusy, Color: Neutral}, theme.Busy},
		{View{State: StateVerifying}, theme.Busy},
		{View{State: StateCopying}, theme.Busy},
		{View{State: StateChecking}, theme.Busy},
		{View{State: StateNoDisk, Color: Neutral}, theme.Neutral},
		{View{State: StateWrongDisk}, theme.Neutral},
		{View{State: StateBusy, Color: Red}, theme.Error}, // a colour wins
	} {
		if got := toneOf(tt.v); got != tt.want {
			t.Errorf("toneOf(%s, %s) = %d, want %d", tt.v.State, tt.v.Color, got, tt.want)
		}
	}
}

func TestRenderCard(t *testing.T) {
	for _, p := range []theme.Palette{theme.Light(), theme.Dark(), theme.HighContrast(theme.SystemColors{Window: theme.RGB(0), WindowText: theme.RGB(0xFFFFFF), Highlight: theme.RGB(0x1AEBFF), HighlightText: theme.RGB(0), GrayText: theme.RGB(0x3FF23F), ButtonFace: theme.RGB(0), ButtonText: theme.RGB(0xFFFFFF), WindowFrame: theme.RGB(0xFFFFFF)})} {
		for _, dpi := range []int{96, 192} {
			w, h := theme.Px(520, dpi), theme.Px(160, dpi)
			s := cardSpec{W: w, H: h, DPI: dpi, Palette: p, Tone: theme.Success, Glyph: glyph.Check}
			img := renderCard(s)
			if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
				t.Fatalf("%s: size %v", p.Name, img.Bounds())
			}
			if !opaque(img) {
				t.Errorf("%s: not opaque", p.Name)
			}
			// The corners show the window background (rounded), the
			// middle the card, the bar the tone colour, and the glyph
			// its colour. High contrast has square corners.
			corner, middle := img.NRGBAAt(0, 0), img.NRGBAAt(w/2, h/2)
			if p.HighContrast {
				if corner != nrgba(p.Border) {
					t.Errorf("%s: corner %+v, want the border", p.Name, corner)
				}
			} else if corner != nrgba(p.Background) {
				t.Errorf("%s: corner %+v, want the background", p.Name, corner)
			}
			if middle != nrgba(p.Card) {
				t.Errorf("%s: middle %+v, want the card", p.Name, middle)
			}
			bar := cardBar(w, h, dpi)
			if c := img.NRGBAAt(bar.X+bar.W/2, h/2); c != nrgba(p.Success) {
				t.Errorf("%s: bar %+v, want %+v", p.Name, c, p.Success)
			}
			g := cardGlyph(w, h, dpi)
			if g.Right() > w/2 || g.Bottom() > h || g.X <= bar.Right() {
				t.Errorf("%s: glyph at %+v", p.Name, g)
			}
			// Somewhere on the check mark the glyph colour shows.
			found := false
			for y := g.Y; y < g.Bottom() && !found; y++ {
				for x := g.X; x < g.Right(); x++ {
					if img.NRGBAAt(x, y) == nrgba(p.Success) {
						found = true
						break
					}
				}
			}
			if !found {
				t.Errorf("%s: glyph not drawn", p.Name)
			}
		}
	}
	// Another tone changes the bar; another frame changes the spinner.
	a := renderCard(cardSpec{W: 300, H: 100, DPI: 96, Palette: theme.Light(), Tone: theme.Error, Glyph: glyph.Spinner})
	b := renderCard(cardSpec{W: 300, H: 100, DPI: 96, Palette: theme.Light(), Tone: theme.Error, Glyph: glyph.Spinner, Frame: 2})
	if bytes.Equal(a.Pix, b.Pix) {
		t.Error("spinner frames look the same")
	}
	if c := a.NRGBAAt(cardBar(300, 100, 96).X+2, 50); c != nrgba(theme.Light().Error) {
		t.Errorf("error bar %+v", c)
	}
}
