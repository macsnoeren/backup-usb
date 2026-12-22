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

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/draw"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// Page is one section of the settings window.
type Page int

// The pages, in the order of the navigation.
const (
	PageGeneral Page = iota
	PageDisks
	PageKeys
	PageRestore
	PageUpdates
	PageLog
	PageAdvanced // the raw list of every setting
	PageAbout
	PageHelp // not a page: opens the manual
)

// NavItem is one entry of the navigation.
type NavItem struct {
	Page Page
	Key  string // the message key of its name
}

// NavItems lists the sections the settings window shows for a keys state
// on a platform. Updates install only on Windows; Help is always last.
func NavItems(st app.KeysState, platform string) []NavItem {
	_ = st // every section needs the vault password, which the window has
	items := []NavItem{
		{PageGeneral, "gui.tab.general"},
		{PageDisks, "gui.tab.disks"},
		{PageKeys, "gui.tab.keys"},
		{PageRestore, "gui.tab.restore"},
	}
	if platform == "windows" {
		items = append(items, NavItem{PageUpdates, "gui.tab.updates"})
	}
	return append(items,
		NavItem{PageLog, "gui.tab.log"},
		NavItem{PageAdvanced, "gui.tab.advanced"},
		NavItem{PageAbout, "gui.tab.about"},
		NavItem{PageHelp, "gui.tab.help"},
	)
}

// Design sizes of the settings window at 96 DPI.
const (
	settingsWidth  = 1000 // the client area
	settingsHeight = 640
	navWidth       = 220
	navItemHeight  = 40
)

// SettingsRects places the navigation, the page and the Close button.
type SettingsRects struct {
	Nav   Rect // the list on the left
	Page  Rect // the section on the right
	Close Rect // bottom right
}

// SettingsLayout lays the settings window out in a client area of w by h
// at dpi.
func SettingsLayout(w, h, dpi int) SettingsRects {
	px := func(v int) int { return theme.Px(v, dpi) }
	m, grid := px(statusMargin), px(theme.Default.Grid)
	btnW, btnH := px(100), px(24)
	var r SettingsRects
	r.Nav = Rect{m, m, px(navWidth), h - 2*m}
	r.Close = Rect{w - m - btnW, h - m - btnH, btnW, btnH}
	x := r.Nav.Right() + m
	r.Page = Rect{x, m, w - m - x, r.Close.Y - grid - m}
	return r
}

// NavItemRects places n items from the top of the navigation.
func NavItemRects(nav Rect, n, dpi int) []Rect {
	h := theme.Px(navItemHeight, dpi)
	out := make([]Rect, n)
	for i := range out {
		out[i] = Rect{nav.X, nav.Y + i*h, nav.W, h}
	}
	return out
}

// navIndexAt is the item under a point of the navigation, or -1.
func navIndexAt(items []Rect, x, y int) int {
	for i, r := range items {
		if x >= r.X && x < r.Right() && y >= r.Y && y < r.Bottom() {
			return i
		}
	}
	return -1
}

// navStep moves a selection by step within n items, clamped.
func navStep(sel, n, step int) int {
	if n <= 0 {
		return -1
	}
	return min(max(sel+step, 0), n-1)
}

// navSpec is what the picture of one navigation item depends on.
type navSpec struct {
	W, H, DPI              int
	Palette                theme.Palette
	Selected, Hover, Focus bool
}

// renderNavItem draws an item: the background, a rounded panel when it is
// selected or hovered, an accent mark on the left when selected and a
// focus ring when the list has the keyboard focus.
func renderNavItem(s navSpec) *image.NRGBA {
	px := func(v int) float64 { return float64(theme.Px(v, s.DPI)) }
	to := func(c theme.Color) draw.RGB { return draw.Bytes(c.R, c.G, c.B) }
	p := s.Palette
	bg, text, accent := to(p.Background), to(p.Text), to(p.Accent)
	panel := to(p.Card)
	if !s.Selected {
		panel = draw.Mix(bg, text, 0.06)
	}
	w, h := float64(s.W), float64(s.H)
	inset, radius, stroke := px(2), px(theme.Default.Radius)/2, px(theme.Default.Stroke)
	if p.HighContrast {
		radius = 0
		panel = to(p.Accent)
		text = to(p.OnAccent)
	}
	markH := px(16)
	return draw.Render(s.W, s.H, 3, func(x, y float64) (draw.RGB, bool) {
		d := draw.RoundRect(x, y, inset, inset, w-inset, h-inset, radius)
		switch {
		case d > 0:
			return bg, true
		case s.Focus && d > -stroke:
			return text, true
		case s.Selected && draw.RoundRect(x, y, inset+px(4), (h-markH)/2, inset+px(7), (h+markH)/2, px(2)) <= 0:
			return accent, true
		case s.Selected || s.Hover:
			return panel, true
		default:
			return bg, true
		}
	})
}
