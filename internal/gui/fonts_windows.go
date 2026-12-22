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
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// fontSet holds one HFONT per role at one DPI.
type fontSet struct {
	dpi   int
	fonts map[theme.FontRole]win.HFONT
}

// newFontSet creates the fonts of the scale at dpi. A face that is not
// installed (Segoe UI Variable before Windows 11) is replaced by the
// fallback, checked by asking the DC which face it really got.
func newFontSet(dpi int) *fontSet {
	fs := &fontSet{dpi: dpi, fonts: make(map[theme.FontRole]win.HFONT, len(theme.FontRoles))}
	for _, r := range theme.FontRoles {
		spec := theme.FontSpec(r, dpi)
		f, ok := createFont(spec.Face, spec)
		if !ok {
			if f != 0 {
				_ = f.DeleteObject()
			}
			f, _ = createFont(spec.Fallback, spec)
		}
		if f != 0 {
			fs.fonts[r] = f
		}
	}
	return fs
}

// createFont makes the font and reports whether the face asked for is the
// face that was given.
func createFont(face string, spec theme.Font) (win.HFONT, bool) {
	lf := win.LOGFONT{Height: int32(spec.Height), Weight: co.FW(spec.Weight), CharSet: co.CHARSET_DEFAULT, Quality: co.QUALITY_CLEARTYPE} //nolint:gosec // a font height is a few dozen pixels
	lf.SetFaceName(face)
	f, err := win.CreateFontIndirect(&lf)
	if err != nil {
		return 0, false
	}
	hdc, err := win.HWND(0).GetDC()
	if err != nil {
		return f, true // cannot check; keep what we have
	}
	defer func() { _ = win.HWND(0).ReleaseDC(hdc) }()
	old, err := hdc.SelectObjectFont(f)
	if err != nil {
		return f, true
	}
	got, err := hdc.GetTextFace()
	_, _ = hdc.SelectObjectFont(old)
	return f, err != nil || got == face
}

// apply sets the font of a role on a control.
func (fs *fontSet) apply(h win.HWND, role theme.FontRole) {
	if f, ok := fs.fonts[role]; ok && h != 0 {
		_, _ = h.SendMessage(co.WM_SETFONT, win.WPARAM(f), 1)
	}
}

// free deletes the fonts; only after no control uses them any more.
func (fs *fontSet) free() {
	for r, f := range fs.fonts {
		_ = f.DeleteObject()
		delete(fs.fonts, r)
	}
}
