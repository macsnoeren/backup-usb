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
	"testing"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
)

func TestNavItems(t *testing.T) {
	p := msg.Printer{Lang: msg.EN}
	win := NavItems(app.KeysState{State: app.KeysReady}, "windows")
	if len(win) != 9 || win[0].Page != PageGeneral || win[len(win)-1].Page != PageHelp {
		t.Fatalf("windows: %+v", win)
	}
	seen := map[Page]bool{}
	for i, it := range win {
		if seen[it.Page] || it.Page != Page(i) {
			t.Errorf("item %d: %+v out of order or twice", i, it)
		}
		seen[it.Page] = true
		if p.T(it.Key) == it.Key {
			t.Errorf("item %d: no text for %s", i, it.Key)
		}
	}
	lin := NavItems(app.KeysState{State: app.KeysReady}, "linux")
	if len(lin) != 8 {
		t.Fatalf("linux: %+v", lin)
	}
	for _, it := range lin {
		if it.Page == PageUpdates {
			t.Error("linux shows Updates")
		}
	}
}

func TestSettingsLayout(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		w, h := theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi)
		r := SettingsLayout(w, h, dpi)
		all := map[string]Rect{"nav": r.Nav, "page": r.Page, "close": r.Close}
		for name, rc := range all {
			if rc.X < 0 || rc.Y < 0 || rc.Right() > w || rc.Bottom() > h || rc.W <= 0 || rc.H <= 0 {
				t.Errorf("dpi %d: %s %+v outside %dx%d", dpi, name, rc, w, h)
			}
			for other, o := range all {
				if other != name && rc.Overlaps(o) {
					t.Errorf("dpi %d: %s overlaps %s", dpi, name, other)
				}
			}
		}
		if r.Nav.W != theme.Px(navWidth, dpi) || r.Page.X <= r.Nav.Right() || r.Page.W < theme.Px(600, dpi) {
			t.Errorf("dpi %d: nav %+v page %+v", dpi, r.Nav, r.Page)
		}
		items := NavItemRects(r.Nav, 9, dpi)
		if len(items) != 9 || items[8].Bottom() > r.Nav.Bottom() || items[0].Y != r.Nav.Y || items[1].Y != items[0].Bottom() {
			t.Errorf("dpi %d: items %v in %+v", dpi, items, r.Nav)
		}
		if got := navIndexAt(items, items[3].X+1, items[3].Y+items[3].H/2); got != 3 {
			t.Errorf("dpi %d: index at the fourth item: %d", dpi, got)
		}
		if got := navIndexAt(items, r.Nav.X, r.Nav.Bottom()-1); got != -1 {
			t.Errorf("dpi %d: index below the items: %d", dpi, got)
		}
	}
	for _, tc := range []struct{ sel, n, step, want int }{{0, 8, 1, 1}, {7, 8, 1, 7}, {0, 8, -1, 0}, {3, 8, -100, 0}, {3, 8, 100, 7}, {0, 0, 1, -1}} {
		if got := navStep(tc.sel, tc.n, tc.step); got != tc.want {
			t.Errorf("navStep(%d, %d, %d) = %d, want %d", tc.sel, tc.n, tc.step, got, tc.want)
		}
	}
}

func TestRenderNavItem(t *testing.T) {
	for _, p := range []theme.Palette{theme.Light(), theme.Dark()} {
		w, h := theme.Px(navWidth, 96), theme.Px(navItemHeight, 96)
		plain := renderNavItem(navSpec{W: w, H: h, DPI: 96, Palette: p})
		sel := renderNavItem(navSpec{W: w, H: h, DPI: 96, Palette: p, Selected: true})
		hover := renderNavItem(navSpec{W: w, H: h, DPI: 96, Palette: p, Hover: true})
		focus := renderNavItem(navSpec{W: w, H: h, DPI: 96, Palette: p, Selected: true, Focus: true})
		for _, img := range []*image.NRGBA{plain, sel, hover, focus} {
			if !opaque(img) || img.NRGBAAt(0, 0) != nrgba(p.Background) {
				t.Fatalf("%s: corner %+v", p.Name, img.NRGBAAt(0, 0))
			}
		}
		if c := plain.NRGBAAt(w/2, h/2); c != nrgba(p.Background) {
			t.Errorf("%s plain middle %+v", p.Name, c)
		}
		if c := sel.NRGBAAt(w/2, h/2); c != nrgba(p.Card) {
			t.Errorf("%s selected middle %+v", p.Name, c)
		}
		if c := sel.NRGBAAt(7, h/2); c != nrgba(p.Accent) {
			t.Errorf("%s selected mark %+v", p.Name, c)
		}
		if c := hover.NRGBAAt(w/2, h/2); c == nrgba(p.Background) || c == nrgba(p.Card) {
			t.Errorf("%s hover middle %+v is not a hint", p.Name, c)
		}
		if c := focus.NRGBAAt(w/2, 2); c != nrgba(p.Text) {
			t.Errorf("%s focus ring %+v", p.Name, c)
		}
		if c := sel.NRGBAAt(w/2, 2); c != nrgba(p.Card) {
			t.Errorf("%s no ring without focus: %+v", p.Name, c)
		}
	}
}
