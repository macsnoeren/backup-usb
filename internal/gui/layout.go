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

import "github.com/macsnoeren/backup-usb/internal/gui/theme"

// Rect is a control's place in the client area, in pixels.
type Rect struct{ X, Y, W, H int }

// Right and Bottom are the edges just outside the rectangle.
func (r Rect) Right() int  { return r.X + r.W }
func (r Rect) Bottom() int { return r.Y + r.H }

// Overlaps reports whether two rectangles share a pixel.
func (r Rect) Overlaps(o Rect) bool {
	return r.X < o.Right() && o.X < r.Right() && r.Y < o.Bottom() && o.Y < r.Bottom()
}

// StatusRects places every control of the status screen.
type StatusRects struct {
	Help, Gear                    Rect // top right
	Card                          Rect // the panel with the glyph and the texts
	Head, Detail                  Rect // the sentence and the line under it, beside the glyph
	Progress, Action              Rect // under the texts, inside the card
	Footer                        Rect // takes the room that is left
	Banner                        Rect // the update strip: text ...
	BInstall, BLater, BSkip, BNew Rect // ... and its buttons
}

// Design sizes of the status screen at 96 DPI.
const (
	statusWidth  = 560 // the smallest client width
	statusHeight = 324 // the smallest client height without the banner
	bannerHeight = 56  // the update strip at the bottom
	statusMargin = 20
)

// MinStatusSize is the smallest client area at dpi, with or without the
// banner.
func MinStatusSize(dpi int, banner bool) (w, h int) {
	w, h = theme.Px(statusWidth, dpi), theme.Px(statusHeight, dpi)
	if banner {
		h += theme.Px(bannerHeight, dpi)
	}
	return w, h
}

// StatusLayout lays the status screen out in a client area of w by h
// pixels at dpi. Smaller than MinStatusSize it lays out as if the window
// had the minimum size (Windows keeps it from getting smaller). Extra
// width goes to the card and the texts, extra height to the footer; the
// banner, when shown, takes the bottom strip.
func StatusLayout(w, h, dpi int, banner bool) StatusRects {
	minW, minH := MinStatusSize(dpi, banner)
	w, h = max(w, minW), max(h, minH)
	px := func(v int) int { return theme.Px(v, dpi) }
	m, grid := px(statusMargin), px(theme.Default.Grid)
	var r StatusRects

	btn := px(24)
	r.Gear = Rect{w - m - px(36), grid, px(36), btn}
	r.Help = Rect{r.Gear.X - px(4) - px(36), grid, px(36), btn}
	r.Card = Rect{m, px(40), w - 2*m, px(184)}
	g := cardGlyph(r.Card.W, r.Card.H, dpi)
	tx := r.Card.X + g.Right() + px(18)
	tw := r.Card.Right() - px(16) - tx
	// The headline wraps to two lines (20 pt: about 32 px a line).
	r.Head = Rect{tx, r.Card.Y + px(16), tw, px(68)}
	r.Detail = Rect{tx, r.Card.Y + px(88), tw, px(36)}
	r.Progress = Rect{tx, r.Card.Y + px(128), tw, px(10)}
	r.Action = Rect{tx, r.Card.Y + px(144), px(180), btn}

	bottom := h
	if banner {
		bottom = h - px(bannerHeight)
		r.Banner = Rect{m, bottom + px(4), w - 2*m, px(20)}
		y := bottom + px(28)
		x := m
		for _, b := range []struct {
			rect *Rect
			w    int
		}{{&r.BInstall, 100}, {&r.BLater, 80}, {&r.BSkip, 150}, {&r.BNew, 130}} {
			*b.rect = Rect{x, y, px(b.w), btn}
			x += px(b.w) + grid
		}
	}
	r.Footer = Rect{m, px(234), w - 2*m, bottom - px(234) - m}
	return r
}

// Sizes of the footer cards at 96 DPI.
const (
	footerCardHeight = 72
	footerCardMin    = 150 // narrower cards go to the next row
)

// FooterCards places n cards in the footer area: one row of equal
// widths when they fit, otherwise as many rows as needed. Cards below the
// area are clipped by the window; the area grows with the window.
func FooterCards(area Rect, n, dpi int) []Rect {
	if n <= 0 || area.W <= 0 {
		return nil
	}
	gap, h, minW := theme.Px(theme.Default.Grid, dpi), theme.Px(footerCardHeight, dpi), theme.Px(footerCardMin, dpi)
	perRow := max(1, min(n, (area.W+gap)/(minW+gap)))
	w := (area.W - (perRow-1)*gap) / perRow
	out := make([]Rect, 0, n)
	for i := 0; i < n; i++ {
		row, col := i/perRow, i%perRow
		out = append(out, Rect{area.X + col*(w+gap), area.Y + row*(h+gap), w, h})
	}
	return out
}

// FooterParts are the places inside a footer card.
type FooterParts struct {
	Name, Last, Free Rect // the text lines
	Badge            Rect // the pill at the top right
	Bar              Rect // the free-space bar along the bottom
}

// footerParts lays a card of w by h out.
func footerParts(w, h, dpi int) FooterParts {
	px := func(v int) int { return theme.Px(v, dpi) }
	m, line, caption := px(10), px(16), px(14)
	badgeW, badgeH := px(88), px(18)
	var p FooterParts
	p.Badge = Rect{w - m - badgeW, px(8), badgeW, badgeH}
	p.Name = Rect{m, px(8), p.Badge.X - 2*m, line}
	p.Last = Rect{m, p.Badge.Bottom(), w - 2*m, caption}
	p.Bar = Rect{m, h - m - px(4), w - 2*m, px(4)}
	p.Free = Rect{m, p.Bar.Y - caption, w - 2*m, caption}
	return p
}

// visible lists the rectangles that are on screen, for tests and for the
// window: the banner ones only when the banner shows.
func (r StatusRects) visible(banner bool) []Rect {
	out := []Rect{r.Help, r.Gear, r.Head, r.Detail, r.Progress, r.Action, r.Footer}
	if banner {
		out = append(out, r.Banner, r.BInstall, r.BLater, r.BSkip, r.BNew)
	}
	return out
}
