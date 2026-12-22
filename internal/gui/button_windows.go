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

	"github.com/macsnoeren/backup-usb/internal/gui/glyph"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// timerHover polls whether the mouse is still over the hovered button;
// hoverMs is its period.
const (
	timerHover = 7
	hoverMs    = 60
)

// drawnButton is a button the window paints itself: rounded, in the
// palette, with hover, pressed, focus and disabled looks.
type drawnButton struct {
	ctl    *ui.Button
	kind   ButtonKind
	glyph  glyph.Kind
	onCard bool
	hover  bool
	spec   buttonSpec // of the cached picture
	bgra   []byte
}

// buttonSet owns the drawn buttons of one window. In high contrast the
// buttons become standard buttons, which Windows paints with the system
// colours; they switch back when the theme does.
type buttonSet struct {
	t        *themer
	list     []*drawnButton
	hovered  *drawnButton
	standard bool
}

// attachButtons registers the painting and hover handlers on a window
// that is not yet created; call it once per window.
func attachButtons(w interface {
	On() *ui.WindowEvents
	Hwnd() win.HWND
}, t *themer) *buttonSet {
	s := &buttonSet{t: t, standard: t.p.HighContrast}
	w.On().WmDrawItem(func(p ui.WmDrawItem) {
		d := p.DrawItemStruct()
		if b := s.find(d.HwndItem); b != nil {
			s.paint(b, d)
		}
	})
	// WM_SETCURSOR reaches the parent with the child under the mouse.
	w.On().Wm(co.WM_SETCURSOR, func(p ui.Wm) uintptr {
		s.setHover(s.find(win.HWND(p.WParam)))
		return w.Hwnd().DefWindowProc(p.Msg, p.WParam, p.LParam)
	})
	w.On().WmTimer(timerHover, func() {
		if s.hovered == nil {
			_ = w.Hwnd().KillTimer(timerHover)
			return
		}
		pt, err := win.GetCursorPos()
		if err != nil || win.WindowFromPoint(pt) != s.hovered.ctl.Hwnd() {
			s.setHover(nil)
		}
	})
	prev := t.onTheme
	t.onTheme = func(p theme.Palette) {
		if prev != nil {
			prev(p)
		}
		s.setStandard(p.HighContrast)
		for _, b := range s.list {
			_ = b.ctl.Hwnd().InvalidateRect(nil, true)
		}
	}
	return s
}

// add creates a drawn button of a kind at a place.
func (s *buttonSet) add(parent ui.Parent, kind ButtonKind, text string, rc Rect, onCard bool) *drawnButton {
	style := co.BS_OWNERDRAW
	if s.standard {
		style = co.BS_PUSHBUTTON
	}
	b := &drawnButton{kind: kind, onCard: onCard}
	b.ctl = ui.NewButton(parent, ui.OptsButton().Text(text).Position(rc.X, rc.Y).Width(rc.W).Height(rc.H).CtrlStyle(style))
	s.list = append(s.list, b)
	return b
}

// addIcon creates a drawn button that shows a glyph; text is what a
// standard button shows in high contrast, and what a screen reader says.
func (s *buttonSet) addIcon(parent ui.Parent, k glyph.Kind, text string, rc Rect) *drawnButton {
	b := s.add(parent, IconButton, text, rc, false)
	b.glyph = k
	return b
}

// find returns the drawn button with a window handle, or nil.
func (s *buttonSet) find(h win.HWND) *drawnButton {
	if h == 0 {
		return nil
	}
	for _, b := range s.list {
		if b.ctl.Hwnd() == h {
			return b
		}
	}
	return nil
}

// setHover moves the hover to b (nil: none) and repaints what changed.
func (s *buttonSet) setHover(b *drawnButton) {
	if b == s.hovered {
		return
	}
	if s.hovered != nil {
		s.hovered.hover = false
		_ = s.hovered.ctl.Hwnd().InvalidateRect(nil, false)
	}
	s.hovered = b
	if b != nil {
		b.hover = true
		_ = b.ctl.Hwnd().InvalidateRect(nil, false)
		if parent, err := b.ctl.Hwnd().GetParent(); err == nil {
			_ = parent.SetTimer(timerHover, hoverMs)
		}
	}
}

// setStandard switches every button between owner-drawn and standard.
func (s *buttonSet) setStandard(standard bool) {
	if standard == s.standard {
		return
	}
	s.standard = standard
	style := co.BS_OWNERDRAW
	if standard {
		style = co.BS_PUSHBUTTON
	}
	for _, b := range s.list {
		_, _ = b.ctl.Hwnd().SendMessage(co.BM_SETSTYLE, win.WPARAM(style), 1)
	}
}

// paint draws a button for the state Windows reports and the hover.
func (s *buttonSet) paint(b *drawnButton, d *win.DRAWITEMSTRUCT) {
	rc := d.RcItem
	at := Rect{X: int(rc.Left), Y: int(rc.Top), W: int(rc.Right - rc.Left), H: int(rc.Bottom - rc.Top)}
	st := ButtonState{
		Hover:    b.hover,
		Pressed:  d.ItemState&co.ODS_SELECTED != 0,
		Focus:    d.ItemState&co.ODS_FOCUS != 0,
		Disabled: d.ItemState&co.ODS_DISABLED != 0,
	}
	look := ButtonColors(b.kind, st, s.t.p, b.onCard)
	spec := buttonSpec{W: at.W, H: at.H, DPI: b.ctl.Hwnd().GetDpiForWindow(), Look: look, Icon: b.kind == IconButton, Glyph: b.glyph}
	if b.bgra == nil || b.spec != spec {
		b.spec = spec
		b.bgra = bgra(buttonFace(spec))
	}
	blit(d.Hdc, b.bgra, at)
	if b.kind == IconButton {
		return
	}
	text, err := b.ctl.Hwnd().GetWindowText()
	if err != nil || text == "" {
		return
	}
	f, _ := b.ctl.Hwnd().SendMessage(co.WM_GETFONT, 0, 0)
	if old, err := d.Hdc.SelectObjectFont(win.HFONT(f)); err == nil {
		defer func() { _, _ = d.Hdc.SelectObjectFont(old) }()
	}
	_, _ = d.Hdc.SetBkMode(co.BKMODE_TRANSPARENT)
	_, _ = d.Hdc.SetTextColor(colorref(look.Text))
	_, _ = d.Hdc.DrawText(text, &rc, co.DT_CENTER|co.DT_VCENTER|co.DT_SINGLELINE)
}
