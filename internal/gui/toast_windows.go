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
	"time"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// timerToast checks every toastTickMs whether the toast's time is up.
const (
	timerToast  = 8
	toastTickMs = 250
)

// toastStrip shows the toasts of one window in a strip at the bottom.
type toastStrip struct {
	owner  func() win.HWND
	ctl    *ui.Control
	t      *themer
	toasts Toasts
	now    func() time.Time
	spec   toastSpec
	bgra   []byte
}

// strips finds the strip of a window, for toast(). One UI thread.
var strips = map[win.HWND]*toastStrip{}

// attachToast gives a window that is not yet created a toast strip.
func attachToast(w ui.Parent, t *themer) *toastStrip {
	s := &toastStrip{owner: w.Hwnd, t: t, now: time.Now}
	s.ctl = newPainted(w, Rect{0, 0, 10, 10}, "", false, s.paint)
	w.On().WmTimer(timerToast, func() {
		if s.toasts.Expire(s.now()) {
			s.refresh()
		}
	})
	// Not a WmShowWindow handler: a window may register its own, and the
	// last one wins. The themer's first paint is a hook nobody else uses.
	t.onReady = append(t.onReady, s.register)
	t.onDestroy = append(t.onDestroy, func() { delete(strips, s.owner()) })
	return s
}

// register makes the strip findable once the window exists.
func (s *toastStrip) register() {
	if h := s.owner(); h != 0 {
		strips[h] = s
	}
}

// show puts a toast up for toastDuration.
func (s *toastStrip) show(text string, kind ToastKind) {
	s.register()
	s.toasts.Show(text, kind, s.now())
	_ = s.owner().SetTimer(timerToast, toastTickMs)
	s.refresh()
}

// refresh shows or hides the strip for the current toast.
func (s *toastStrip) refresh() {
	h := s.ctl.Hwnd()
	cur, ok := s.toasts.Current()
	if !ok {
		h.ShowWindow(co.SW_HIDE)
		_ = s.owner().KillTimer(timerToast)
		return
	}
	_ = h.SetWindowText(cur.Text)
	s.place()
	_ = h.InvalidateRect(nil, false)
}

// place puts the strip at the bottom of the owner, above every sibling.
func (s *toastStrip) place() {
	if _, ok := s.toasts.Current(); !ok {
		return
	}
	owner := s.owner()
	rc, err := owner.GetClientRect()
	if err != nil {
		return
	}
	at := ToastRect(int(rc.Right), int(rc.Bottom), owner.GetDpiForWindow())
	_ = s.ctl.Hwnd().SetWindowPos(win.HWND(0), win.POINT{X: int32(at.X), Y: int32(at.Y)}, win.SIZE{Cx: int32(at.W), Cy: int32(at.H)}, co.SWP_SHOWWINDOW) //nolint:gosec // pixel counts
}

func (s *toastStrip) paint(hdc win.HDC, size Rect) {
	cur, ok := s.toasts.Current()
	if !ok {
		return
	}
	tone := toastTone(cur.Kind)
	spec := toastSpec{W: size.W, H: size.H, DPI: s.ctl.Hwnd().GetDpiForWindow(), Palette: s.t.p, Tone: tone}
	if s.bgra == nil || s.spec != spec {
		s.spec, s.bgra = spec, bgra(renderToast(spec))
	}
	blit(hdc, s.bgra, size)
	m := theme.Px(12, spec.DPI)
	drawText(hdc, cur.Text, Rect{m, 0, size.W - 2*m, size.H}, s.t.font(theme.Body), badgeText(s.t.p, tone), co.DT_LEFT|co.DT_VCENTER|co.DT_END_ELLIPSIS)
}

// toast shows a short message in the strip of a window, or of the window
// a page sits in; a window without one (none is expected) falls back to
// a message box so nothing is lost.
func toast(parent ui.Parent, title, text string, kind ToastKind) {
	for h := parentHwnd(parent); h != 0; {
		if s, ok := strips[h]; ok {
			s.show(text, kind)
			return
		}
		var err error
		if h, err = h.GetParent(); err != nil {
			break
		}
	}
	_, _ = parentHwnd(parent).MessageBox(text, title, co.MB_ICONINFORMATION)
}
