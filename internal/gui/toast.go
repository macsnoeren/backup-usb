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
	"time"

	"github.com/macsnoeren/backup-usb/internal/draw"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// ToastKind is what a short message in the window means.
type ToastKind int

// The kinds: a fact, something that went well, something to look at.
const (
	ToastInfo ToastKind = iota
	ToastSuccess
	ToastWarning
)

// toastDuration is how long a toast stays.
const toastDuration = 4 * time.Second

// Toast is a short message shown in a strip at the bottom of the window
// until Until; errors and questions stay dialogs.
type Toast struct {
	Text  string
	Kind  ToastKind
	Until time.Time
}

// Toasts is the queue of one window: the newest replaces the older ones,
// so a quick series of saves shows the last.
type Toasts struct {
	list []Toast
}

// Show adds a toast at now and returns it.
func (t *Toasts) Show(text string, kind ToastKind, now time.Time) Toast {
	toast := Toast{Text: text, Kind: kind, Until: now.Add(toastDuration)}
	t.list = append(t.list, toast)
	return toast
}

// Expire drops every toast whose time is up; it reports whether the
// current toast changed.
func (t *Toasts) Expire(now time.Time) bool {
	before, _ := t.Current()
	kept := t.list[:0]
	for _, x := range t.list {
		if now.Before(x.Until) {
			kept = append(kept, x)
		}
	}
	t.list = kept
	after, _ := t.Current()
	return before != after
}

// Current is the toast to show: the newest one.
func (t *Toasts) Current() (Toast, bool) {
	if len(t.list) == 0 {
		return Toast{}, false
	}
	return t.list[len(t.list)-1], true
}

// toastTone is the colour of a kind.
func toastTone(k ToastKind) theme.State {
	switch k {
	case ToastSuccess:
		return theme.Success
	case ToastWarning:
		return theme.Warning
	default:
		return theme.Busy // the accent
	}
}

// toastHeight is the strip's height at 96 DPI.
const toastHeight = 36

// ToastRect places the strip at the bottom of a client area of w by h.
func ToastRect(w, h, dpi int) Rect {
	m := theme.Px(statusMargin, dpi)
	th := theme.Px(toastHeight, dpi)
	return Rect{m, h - m - th, max(w-2*m, 0), th}
}

// toastSpec is what the picture of a strip depends on.
type toastSpec struct {
	W, H, DPI int
	Palette   theme.Palette
	Tone      theme.State
}

// renderToast draws the strip: a rounded bar in the colour of the tone
// on the window background. The text goes on top in badgeText's colour.
func renderToast(s toastSpec) *image.NRGBA {
	to := func(c theme.Color) draw.RGB { return draw.Bytes(c.R, c.G, c.B) }
	bg, fill := to(s.Palette.Background), to(s.Palette.ForState(s.Tone))
	w, h := float64(s.W), float64(s.H)
	r := float64(theme.Px(theme.Default.Radius, s.DPI))
	if s.Palette.HighContrast {
		r = 0
	}
	return draw.Render(s.W, s.H, 3, func(x, y float64) (draw.RGB, bool) {
		if draw.RoundRect(x, y, 0, 0, w, h, r) > 0 {
			return bg, true
		}
		return fill, true
	})
}
