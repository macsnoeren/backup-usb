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

	"github.com/macsnoeren/backup-usb/internal/draw"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// progressFrames is the number of frames of the indeterminate animation.
const progressFrames = 32

// progressSpec is everything the picture of the progress bar depends on.
type progressSpec struct {
	W, H, DPI     int
	Palette       theme.Palette
	Tone          theme.State
	Pct           int // 0..100
	Indeterminate bool
	Frame         int // of progressFrames, when indeterminate
}

// progressOf reads the bar from a view: hidden below zero, indeterminate
// while a backup or copy runs and nothing has been reported yet.
func progressOf(v View) (pct int, indeterminate, show bool) {
	if v.Progress < 0 {
		return 0, false, false
	}
	pct = min(v.Progress, 100)
	indeterminate = pct == 0 && (v.State == StateBusy || v.State == StateCopying)
	return pct, indeterminate, true
}

// renderProgress draws a thin bar: a track in the border colour with the
// filled part in the colour of the tone (the accent while busy). When
// indeterminate a segment of a third slides along the track.
func renderProgress(s progressSpec) *image.NRGBA {
	to := func(c theme.Color) draw.RGB { return draw.Bytes(c.R, c.G, c.B) }
	p := s.Palette
	bg, track := to(p.Card), to(p.Border)
	fill := to(p.ForState(s.Tone))
	if s.Tone == theme.Neutral {
		fill = to(p.Accent)
	}
	w, h := float64(s.W), float64(s.H)
	r := h / 2
	if p.HighContrast {
		r = 0
	}
	x0, x1 := 0.0, w*float64(min(max(s.Pct, 0), 100))/100
	if s.Indeterminate {
		seg := w / 3
		f := float64(s.Frame%progressFrames) / progressFrames
		x0 = -seg + (w+seg)*f
		x1 = x0 + seg
	}
	return draw.Render(s.W, s.H, 3, func(x, y float64) (draw.RGB, bool) {
		if draw.RoundRect(x, y, 0, 0, w, h, r) > 0 {
			return bg, true
		}
		if x1 > x0 && draw.RoundRect(x, y, max(x0, 0), 0, min(x1, w), h, r) <= 0 {
			return fill, true
		}
		return track, true
	})
}
