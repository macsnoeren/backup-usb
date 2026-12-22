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
	"encoding/json"
	"fmt"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/testutil"
)

func TestStatusLayoutInvariants(t *testing.T) {
	sizes := [][2]int{{560, 300}, {560, 356}, {700, 400}, {900, 600}, {1400, 900}, {100, 100}}
	for _, dpi := range []int{96, 120, 144, 192} {
		for _, banner := range []bool{false, true} {
			minW, minH := MinStatusSize(dpi, banner)
			for _, sz := range sizes {
				w, h := sz[0]*dpi/96, sz[1]*dpi/96
				r := StatusLayout(w, h, dpi, banner)
				name := fmt.Sprintf("%dx%d@%d banner=%v", w, h, dpi, banner)
				W, H := max(w, minW), max(h, minH) // smaller than the minimum: laid out at the minimum
				rects := r.visible(banner)
				for i, a := range rects {
					if a.W <= 0 || a.H <= 0 {
						t.Errorf("%s: rect %d is empty: %+v", name, i, a)
					}
					if a.X < 0 || a.Y < 0 || a.Right() > W || a.Bottom() > H {
						t.Errorf("%s: rect %d outside the window: %+v", name, i, a)
					}
					for j, b := range rects[i+1:] {
						if a.Overlaps(b) {
							t.Errorf("%s: rects %d and %d overlap: %+v %+v", name, i, i+1+j, a, b)
						}
					}
				}
				if banner {
					if r.Banner.Y < r.Footer.Bottom() || r.BInstall.Y < r.Banner.Bottom() {
						t.Errorf("%s: banner not at the bottom: %+v", name, r)
					}
				} else if r.Banner != (Rect{}) {
					t.Errorf("%s: banner laid out while hidden", name)
				}
				// The texts take the width; the footer takes the height.
				if r.Card.W != W-2*r.Card.X || r.Footer.W != r.Card.W {
					t.Errorf("%s: card and footer do not span the width: %+v", name, r)
				}
				if r.Footer.Bottom() != H-r.Footer.X && !banner {
					t.Errorf("%s: footer does not reach the bottom: %+v", name, r.Footer)
				}
				// The texts, the progress bar and the button lie inside the
				// card, right of the glyph.
				glyphRight := r.Card.X + cardGlyph(r.Card.W, r.Card.H, dpi).Right()
				for _, in := range []Rect{r.Head, r.Detail, r.Progress, r.Action} {
					if in.X <= glyphRight || in.Y < r.Card.Y || in.Right() > r.Card.Right() || in.Bottom() > r.Card.Bottom() {
						t.Errorf("%s: %+v not inside the card %+v beside the glyph", name, in, r.Card)
					}
				}
				if r.Card.Y < r.Gear.Bottom() || r.Footer.Y < r.Card.Bottom() {
					t.Errorf("%s: card overlaps the buttons or the footer", name)
				}
			}
			// Growing the window grows the texts and the footer, never the buttons.
			a, b := StatusLayout(minW, minH, dpi, banner), StatusLayout(minW+200, minH+100, dpi, banner)
			if b.Head.W != a.Head.W+200 || b.Card.W != a.Card.W+200 || b.Footer.H != a.Footer.H+100 || b.Action.W != a.Action.W || b.Gear.X != a.Gear.X+200 {
				t.Errorf("dpi %d banner=%v: growth wrong: %+v vs %+v", dpi, banner, a, b)
			}
		}
	}
}

func TestMinStatusSize(t *testing.T) {
	for _, tt := range []struct {
		dpi    int
		banner bool
		w, h   int
	}{{96, false, 560, 300}, {96, true, 560, 356}, {144, false, 840, 450}, {192, true, 1120, 712}} {
		if w, h := MinStatusSize(tt.dpi, tt.banner); w != tt.w || h != tt.h {
			t.Errorf("MinStatusSize(%d, %v) = %dx%d, want %dx%d", tt.dpi, tt.banner, w, h, tt.w, tt.h)
		}
	}
}

// The exact places at three DPIs, so that a change in the layout is a
// deliberate one (-update).
func TestStatusLayoutGolden(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		w, h := MinStatusSize(dpi, true)
		got, err := json.MarshalIndent(StatusLayout(w, h, dpi, true), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		testutil.Golden(t, fmt.Sprintf("layout-status-%d.json", dpi), append(got, '\n'))
	}
}

func TestRect(t *testing.T) {
	a := Rect{0, 0, 10, 10}
	for _, tt := range []struct {
		b    Rect
		want bool
	}{{Rect{10, 0, 5, 5}, false}, {Rect{9, 9, 5, 5}, true}, {Rect{0, 10, 5, 5}, false}, {Rect{-5, -5, 6, 6}, true}, {Rect{2, 2, 1, 1}, true}} {
		if got := a.Overlaps(tt.b); got != tt.want {
			t.Errorf("%+v overlaps %+v = %v", a, tt.b, got)
		}
	}
	if a.Right() != 10 || a.Bottom() != 10 {
		t.Error("edges")
	}
}
