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
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// newPainted creates a child window the program paints itself: no
// border, no tab stop, no erasing (the paint covers everything). text is
// its window text, which a screen reader says.
func newPainted(parent ui.Parent, rc Rect, text string, visible bool, paint func(hdc win.HDC, size Rect)) *ui.Control {
	style := co.WS_CHILD | co.WS_CLIPSIBLINGS
	if visible {
		style |= co.WS_VISIBLE
	}
	c := ui.NewControl(parent, ui.OptsControl().Position(rc.X, rc.Y).Size(rc.W, rc.H).
		Style(style).ExStyle(co.WS_EX_LEFT).ClassBrush(0))
	c.On().WmEraseBkgnd(func(ui.WmEraseBkgnd) int { return 1 })
	c.On().WmPaint(func() {
		h := c.Hwnd()
		var ps win.PAINTSTRUCT
		hdc, err := h.BeginPaint(&ps)
		if err != nil {
			return
		}
		defer h.EndPaint(&ps)
		if rc, err := h.GetClientRect(); err == nil {
			paint(hdc, Rect{0, 0, int(rc.Right), int(rc.Bottom)})
		}
	})
	c.On().WmCreate(func(ui.WmCreate) int {
		_ = c.Hwnd().SetWindowText(text)
		return 0
	})
	return c
}

// fillBackground paints the window background of the themer, or the
// system window colour in high contrast.
func fillBackground(hdc win.HDC, t *themer, size Rect) {
	rc := size.rect()
	brush := t.brush
	if brush == 0 {
		brush = win.HBRUSH(co.COLOR_WINDOW + 1)
	}
	_ = hdc.FillRect(&rc, brush)
}

// drawText writes one line in a font and colour, clipped to the rect.
func drawText(hdc win.HDC, text string, rc Rect, font win.HFONT, c theme.Color, format co.DT) {
	if text == "" || rc.W <= 0 {
		return
	}
	if font != 0 {
		if old, err := hdc.SelectObjectFont(font); err == nil {
			defer func() { _, _ = hdc.SelectObjectFont(old) }()
		}
	}
	_, _ = hdc.SetBkMode(co.BKMODE_TRANSPARENT)
	_, _ = hdc.SetTextColor(colorref(c))
	r := rc.rect()
	_, _ = hdc.DrawText(text, &r, format|co.DT_SINGLELINE|co.DT_NOPREFIX)
}

// footerControl shows the footer items as a row of cards.
type footerControl struct {
	ctl   *ui.Control
	t     *themer
	items []FooterItem
	pics  []picture
}

// picture is a rendered card, kept until its spec changes.
type picture struct {
	spec footerSpec
	bgra []byte
}

// newFooter creates the footer control.
func newFooter(parent ui.Parent, t *themer, rc Rect) *footerControl {
	f := &footerControl{t: t}
	f.ctl = newPainted(parent, rc, "", true, f.paint)
	return f
}

// set shows new items and words.
func (f *footerControl) set(items []FooterItem, text string) {
	f.items = items
	_ = f.ctl.Hwnd().SetWindowText(text)
	_ = f.ctl.Hwnd().InvalidateRect(nil, false)
}

func (f *footerControl) paint(hdc win.HDC, size Rect) {
	fillBackground(hdc, f.t, size)
	dpi := f.ctl.Hwnd().GetDpiForWindow()
	p := f.t.p
	cards := FooterCards(size, len(f.items), dpi)
	if len(f.pics) != len(cards) {
		f.pics = make([]picture, len(cards))
	}
	for i, it := range f.items {
		rc := cards[i]
		spec := footerSpec{W: rc.W, H: rc.H, DPI: dpi, Palette: p, Tone: it.Tone, FreePct: it.FreePct, Missing: it.Missing}
		if f.pics[i].bgra == nil || f.pics[i].spec != spec {
			f.pics[i] = picture{spec, bgra(renderFooterCard(spec))}
		}
		blit(hdc, f.pics[i].bgra, rc)
		parts := footerParts(rc.W, rc.H, dpi)
		at := func(r Rect) Rect { return Rect{rc.X + r.X, rc.Y + r.Y, r.W, r.H} }
		drawText(hdc, it.Name, at(parts.Name), f.t.font(theme.Body), p.Text, co.DT_LEFT|co.DT_VCENTER|co.DT_END_ELLIPSIS)
		drawText(hdc, it.Last, at(parts.Last), f.t.font(theme.Caption), p.TextSecondary, co.DT_LEFT|co.DT_VCENTER|co.DT_END_ELLIPSIS)
		drawText(hdc, it.Free, at(parts.Free), f.t.font(theme.Caption), p.TextSecondary, co.DT_LEFT|co.DT_VCENTER|co.DT_END_ELLIPSIS)
		drawText(hdc, it.Badge, at(parts.Badge), f.t.font(theme.Caption), badgeText(p, it.Tone), co.DT_CENTER|co.DT_VCENTER|co.DT_END_ELLIPSIS)
	}
}

// progressControl is the thin progress bar on the status card.
type progressControl struct {
	ctl           *ui.Control
	t             *themer
	pct, frame    int
	tone          theme.State
	indeterminate bool
	spec          progressSpec
	bgra          []byte
}

// newProgress creates the bar.
func newProgress(parent ui.Parent, t *themer, rc Rect, text string) *progressControl {
	c := &progressControl{t: t}
	c.ctl = newPainted(parent, rc, text, true, c.paint)
	return c
}

// set shows a view's progress; it reports whether the bar animates.
func (c *progressControl) set(v View) bool {
	pct, indeterminate, show := progressOf(v)
	c.pct, c.indeterminate, c.tone = pct, indeterminate, toneOf(v)
	cmd := co.SW_HIDE
	if show {
		cmd = co.SW_SHOW
	}
	c.ctl.Hwnd().ShowWindow(cmd)
	_ = c.ctl.Hwnd().InvalidateRect(nil, false)
	return show && indeterminate
}

// tick advances the animation.
func (c *progressControl) tick() {
	if c.indeterminate {
		c.frame = (c.frame + 1) % progressFrames
		_ = c.ctl.Hwnd().InvalidateRect(nil, false)
	}
}

func (c *progressControl) paint(hdc win.HDC, size Rect) {
	spec := progressSpec{W: size.W, H: size.H, DPI: c.ctl.Hwnd().GetDpiForWindow(), Palette: c.t.p, Tone: c.tone, Pct: c.pct, Indeterminate: c.indeterminate, Frame: c.frame}
	if c.bgra == nil || c.spec != spec {
		c.spec, c.bgra = spec, bgra(renderProgress(spec))
	}
	blit(hdc, c.bgra, size)
}
