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
	"time"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
)

func TestFooterItems(t *testing.T) {
	m := NewModel(msg.EN, time.Now)
	if m.View().Items != nil {
		t.Fatal("items before a status")
	}
	last := time.Date(2026, 11, 11, 9, 30, 0, 0, time.Local)
	m.SetStatus(&app.StatusReport{Disks: []app.DiskStatus{
		{Name: "BACKUP1", Health: "Healthy", Folders: 12, FreeBytes: 40 << 30, TotalBytes: 160 << 30, LastBackup: &last},
	}})
	one := m.View().Items
	want := FooterItem{Name: "BACKUP1", Last: "Last backup: 2026-11-11 09:30", Free: "40.0 GiB free of 160.0 GiB (25%)", FreePct: 25, Badge: "Healthy", Tone: theme.Success}
	if len(one) != 1 || one[0] != want {
		t.Fatalf("one disk: %+v", one)
	}
	// Two disks, the second never used and of unknown size; the copy
	// cannot be read.
	m.SetStatus(&app.StatusReport{
		Disks: []app.DiskStatus{
			{Name: "BACKUP1", Health: "Warning", Folders: 12, FreeBytes: 4 << 30, TotalBytes: 160 << 30, LastBackup: &last, NeedsUpdate: true},
			{Name: "BACKUP2", Health: "Unknown", FreeBytes: 1 << 30},
		},
		Copy: &app.CopyStatus{Path: `E:\Copy`, Problem: "not there"},
	})
	items := m.View().Items
	if len(items) != 3 {
		t.Fatalf("items: %+v", items)
	}
	if items[0].Badge != "Key update" || items[0].Tone != theme.Warning || items[0].FreePct != 2 {
		t.Errorf("needs update: %+v", items[0])
	}
	if items[1] != (FooterItem{Name: "BACKUP2", Last: "Last backup: never", Free: "1.0 GiB free", FreePct: -1, Badge: "Unknown", Tone: theme.Neutral}) {
		t.Errorf("second disk: %+v", items[1])
	}
	if items[2] != (FooterItem{Copy: true, Name: `E:\Copy`, Last: `Copy in E:\Copy: not available`, FreePct: -1, Badge: "Not available", Tone: theme.Warning, Missing: true}) {
		t.Errorf("missing copy: %+v", items[2])
	}
	// A copy that is there, in Dutch.
	nl := NewModel(msg.NL, time.Now)
	nl.SetStatus(&app.StatusReport{Copy: &app.CopyStatus{Path: `D:\Copy`, Available: true, Folders: 3, LastCopy: &last, FreeBytes: 5 << 30}})
	if got := nl.View().Items; len(got) != 1 || got[0] != (FooterItem{Copy: true, Name: `D:\Copy`, Last: "Laatste kopie: 2026-11-11 09:30", Free: "5.0 GiB vrij", FreePct: -1, Badge: "Kopie", Tone: theme.Neutral}) {
		t.Errorf("copy: %+v", got)
	}
	// Events keep the items; the text footer is unchanged.
	v := play(m, `{"event":"state","state":"searching"}`)
	if len(v.Items) != 3 || v.Footer == "" {
		t.Errorf("after an event: %d items, footer %q", len(v.Items), v.Footer)
	}
	for h, tone := range map[string]theme.State{"Healthy": theme.Success, "Warning": theme.Warning, "Unhealthy": theme.Error, "Unknown": theme.Neutral, "": theme.Neutral} {
		if healthTone(h) != tone {
			t.Errorf("healthTone(%q) = %v", h, healthTone(h))
		}
	}
}

func TestFooterCards(t *testing.T) {
	area := Rect{20, 210, 520, 70}
	if FooterCards(area, 0, 96) != nil || FooterCards(Rect{}, 2, 96) != nil {
		t.Fatal("cards without items or room")
	}
	for _, n := range []int{1, 2, 3} {
		cards := FooterCards(area, n, 96)
		if len(cards) != n {
			t.Fatalf("%d cards: %v", n, cards)
		}
		for i, c := range cards {
			if c.X < area.X || c.Right() > area.Right() || c.Y != area.Y || c.H != theme.Px(footerCardHeight, 96) {
				t.Errorf("%d cards: card %d %+v outside %+v", n, i, c, area)
			}
			for j := 0; j < i; j++ {
				if c.Overlaps(cards[j]) {
					t.Errorf("%d cards: %d and %d overlap", n, i, j)
				}
			}
		}
		if cards[n-1].Right() < area.Right()-n {
			t.Errorf("%d cards: the row does not fill the width: %v", n, cards)
		}
	}
	// Five cards at 520 px need two rows.
	five := FooterCards(area, 5, 96)
	if five[3].Y == five[0].Y || five[3].X != area.X || five[0].W < theme.Px(footerCardMin, 96) {
		t.Errorf("five cards: %v", five)
	}
	// Parts stay inside the card and do not overlap.
	for _, dpi := range []int{96, 192} {
		w, h := theme.Px(170, dpi), theme.Px(footerCardHeight, dpi)
		p := footerParts(w, h, dpi)
		card := Rect{0, 0, w, h}
		for name, r := range map[string]Rect{"name": p.Name, "last": p.Last, "free": p.Free, "badge": p.Badge, "bar": p.Bar} {
			if r.X < 0 || r.Y < 0 || r.Right() > card.W || r.Bottom() > card.H || r.W <= 0 || r.H <= 0 {
				t.Errorf("dpi %d: %s %+v outside the card", dpi, name, r)
			}
		}
		if p.Name.Overlaps(p.Badge) || p.Last.Overlaps(p.Free) || p.Free.Overlaps(p.Bar) {
			t.Errorf("dpi %d: parts overlap: %+v", dpi, p)
		}
	}
}

func TestRenderFooterCard(t *testing.T) {
	for _, p := range []theme.Palette{theme.Light(), theme.Dark()} {
		w, h := 170, theme.Px(footerCardHeight, 96)
		parts := footerParts(w, h, 96)
		img := renderFooterCard(footerSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Success, FreePct: 50})
		if !opaque(img) {
			t.Fatal("not opaque")
		}
		if c := img.NRGBAAt(0, 0); c != nrgba(p.Background) {
			t.Errorf("%s corner %+v", p.Name, c)
		}
		if c := img.NRGBAAt(parts.Badge.X+parts.Badge.W/2, parts.Badge.Y+parts.Badge.H/2); c != nrgba(p.Success) {
			t.Errorf("%s badge %+v", p.Name, c)
		}
		y := parts.Bar.Y + parts.Bar.H/2
		if c := img.NRGBAAt(parts.Bar.X+parts.Bar.W/4, y); c != nrgba(p.Accent) {
			t.Errorf("%s bar at a quarter %+v, want the accent", p.Name, c)
		}
		if c := img.NRGBAAt(parts.Bar.X+parts.Bar.W*3/4, y); c != nrgba(p.Border) {
			t.Errorf("%s bar at three quarters %+v, want the track", p.Name, c)
		}
		if c := img.NRGBAAt(w/2, parts.Last.Y); c != nrgba(p.Card) {
			t.Errorf("%s face %+v", p.Name, c)
		}
		low := renderFooterCard(footerSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Warning, FreePct: 5})
		if c := low.NRGBAAt(parts.Bar.X+parts.Bar.W/50, y); c != nrgba(p.Warning) {
			t.Errorf("%s low space %+v", p.Name, c)
		}
		none := renderFooterCard(footerSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Neutral, FreePct: -1})
		if c := none.NRGBAAt(parts.Bar.X+parts.Bar.W/4, y); c != nrgba(p.Card) {
			t.Errorf("%s unknown size shows a bar: %+v", p.Name, c)
		}
		missing := renderFooterCard(footerSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Warning, FreePct: 50, Missing: true})
		if c := missing.NRGBAAt(w/2, parts.Last.Y); c != nrgba(p.Background) {
			t.Errorf("%s missing face %+v", p.Name, c)
		}
		for _, tone := range theme.States {
			if c := theme.Contrast(badgeText(p, tone), p.ForState(tone)); c < theme.MinTextContrast {
				t.Errorf("%s badge %v: contrast %.2f", p.Name, tone, c)
			}
		}
	}
	hc := theme.HighContrast(theme.SystemColors{Window: theme.RGB(0), WindowText: theme.RGB(0xFFFFFF), Highlight: theme.RGB(0x1AEBFF), HighlightText: theme.RGB(0), GrayText: theme.RGB(0x3FF23F), ButtonFace: theme.RGB(0), ButtonText: theme.RGB(0xFFFFFF), WindowFrame: theme.RGB(0xFFFFFF)})
	img := renderFooterCard(footerSpec{W: 170, H: 64, DPI: 96, Palette: hc, FreePct: 50})
	if c := img.NRGBAAt(0, 0); c != nrgba(hc.Text) {
		t.Errorf("high contrast: square corner is the border: %+v", c)
	}
	if badgeText(hc, theme.Success) != hc.OnAccent {
		t.Error("high contrast badge text")
	}
}

func TestProgress(t *testing.T) {
	for _, tc := range []struct {
		v                   View
		pct                 int
		indeterminate, show bool
	}{
		{View{Progress: -1}, 0, false, false},
		{View{State: StateBusy, Progress: 0}, 0, true, true},
		{View{State: StateCopying, Progress: 0}, 0, true, true},
		{View{State: StateBusy, Progress: 40}, 40, false, true},
		{View{State: StateVerifying, Progress: 100}, 100, false, true},
		{View{State: StateVerifying, Progress: 250}, 100, false, true},
		{View{State: StateDone, Progress: 0}, 0, false, true},
	} {
		pct, ind, show := progressOf(tc.v)
		if pct != tc.pct || ind != tc.indeterminate || show != tc.show {
			t.Errorf("%+v: %d %v %v", tc.v, pct, ind, show)
		}
	}
	p := theme.Light()
	w, h := 300, 10
	half := renderProgress(progressSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Busy, Pct: 50})
	if !opaque(half) || half.Bounds().Dx() != w {
		t.Fatal("size")
	}
	if c := half.NRGBAAt(w/4, h/2); c != nrgba(p.Accent) {
		t.Errorf("filled quarter %+v", c)
	}
	if c := half.NRGBAAt(w*3/4, h/2); c != nrgba(p.Border) {
		t.Errorf("empty quarter %+v", c)
	}
	if c := half.NRGBAAt(0, 0); c != nrgba(p.Card) {
		t.Errorf("round corner %+v", c)
	}
	if c := renderProgress(progressSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Error, Pct: 100}).NRGBAAt(w-3, h/2); c != nrgba(p.Error) {
		t.Errorf("error tone %+v", c)
	}
	if c := renderProgress(progressSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Neutral, Pct: 100}).NRGBAAt(w/2, h/2); c != nrgba(p.Accent) {
		t.Errorf("neutral tone %+v", c)
	}
	// The indeterminate segment moves from left to right and wraps.
	at := func(frame int) int {
		img := renderProgress(progressSpec{W: w, H: h, DPI: 96, Palette: p, Tone: theme.Busy, Indeterminate: true, Frame: frame})
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, h/2) == nrgba(p.Accent) {
				return x
			}
		}
		return -1
	}
	if a, b, c := at(8), at(16), at(progressFrames+8); a < 0 || b <= a || c != a {
		t.Errorf("segment at frames 8, 16, wrapped: %d %d %d", a, b, c)
	}
	if a := at(2); a < 0 || a > w/8 || at(progressFrames-1) < w/2 {
		t.Errorf("segment enters from the left and leaves at the right: %d %d", a, at(progressFrames-1))
	}
}
