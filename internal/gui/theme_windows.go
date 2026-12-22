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
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// useMica would ask Windows 11 for the Mica backdrop behind the window.
// Off: Mica needs a transparent background and shows through every
// control, which the standard controls do not support.
const useMica = false

// forcedPalette replaces what Windows reports; the screenshot build sets
// it for the dark pictures.
var forcedPalette *theme.Palette

// themer paints one window (the main window or a modal) in the palette:
// the background, the text of labels, the dark title bar and the rounded
// corners. It follows a theme change while the window is open.
type themer struct {
	hwnd  func() win.HWND
	p     theme.Palette
	brush win.HBRUSH // the background; 0 in high contrast
	dwm   bool       // the window attributes were set
}

// attachTheme registers the paint handlers on a window that is not yet
// created. Each window gets its own themer, so modals follow too.
func attachTheme(w interface {
	On() *ui.WindowEvents
	Hwnd() win.HWND
}) *themer {
	t := &themer{hwnd: w.Hwnd}
	t.set(detectPalette())
	w.On().WmEraseBkgnd(func(p ui.WmEraseBkgnd) int {
		if !t.dwm {
			t.applyDwm()
		}
		if t.brush == 0 {
			return int(t.hwnd().DefWindowProc(p.Raw.Msg, p.Raw.WParam, p.Raw.LParam))
		}
		rc, err := t.hwnd().GetClientRect()
		if err == nil {
			_ = p.Hdc().FillRect(&rc, t.brush)
		}
		return 1
	})
	w.On().WmCtlColorStatic(func(p ui.WmCtlColor) win.HBRUSH {
		if t.brush == 0 {
			return win.HBRUSH(t.hwnd().DefWindowProc(p.Raw.Msg, p.Raw.WParam, p.Raw.LParam))
		}
		_, _ = p.Hdc().SetTextColor(colorref(t.p.Text))
		_, _ = p.Hdc().SetBkColor(colorref(t.p.Background))
		return t.brush
	})
	refresh := func() {
		t.set(detectPalette())
		t.applyDwm()
		_ = t.hwnd().InvalidateRect(nil, true)
	}
	w.On().WmThemeChanged(refresh)
	w.On().Wm(co.WM_WININICHANGE, func(p ui.Wm) uintptr { // WM_SETTINGCHANGE: also "ImmersiveColorSet"
		refresh()
		return 0
	})
	w.On().WmNcDestroy(t.free)
	return t
}

// set takes a palette and makes its background brush.
func (t *themer) set(p theme.Palette) {
	t.free()
	t.p = p
	if !p.HighContrast {
		t.brush, _ = win.CreateBrushIndirect(&win.LOGBRUSH{Style: co.BRS_SOLID, Color: colorref(p.Background)})
	}
}

func (t *themer) free() {
	if t.brush != 0 {
		_ = t.brush.DeleteObject()
		t.brush = 0
	}
}

// applyDwm sets the title bar colour and the corners. Windows 10 does not
// know these attributes and refuses them; that is fine.
func (t *themer) applyDwm() {
	h := t.hwnd()
	if h == 0 {
		return
	}
	t.dwm = true
	_ = h.DwmSetWindowAttribute(win.DwmAttrUseImmersiveDarkMode(t.p.IsDark()))
	_ = h.DwmSetWindowAttribute(win.DwmAttrWindowCornerPreference(co.DWMWCP_ROUND))
	if useMica {
		_ = h.DwmSetWindowAttribute(win.DwmAttrSystemBackdropType(co.DWMSBT_MAINWINDOW))
	}
}

func colorref(c theme.Color) win.COLORREF { return win.COLORREF(c.Colorref()) }

func fromColorref(c win.COLORREF) theme.Color {
	return theme.Color{R: c.Red(), G: c.Green(), B: c.Blue()}
}

// detectPalette asks Windows: the light or dark app theme (registry),
// high contrast (SystemParametersInfo) and the accent colour (DWM).
func detectPalette() theme.Palette {
	if forcedPalette != nil {
		return *forcedPalette
	}
	light := true
	if v, err := win.HKEY_CURRENT_USER.RegGetValue(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme", co.RRF_RT_REG_DWORD); err == nil {
		if d, ok := v.Dword(); ok {
			light = d != 0
		}
	}
	var accent theme.Color
	if c, _, err := win.DwmGetColorizationColor(); err == nil {
		// The colorization colour is ARGB, not a COLORREF.
		accent = theme.Color{R: uint8(c >> 16 & 0xFF), G: uint8(c >> 8 & 0xFF), B: uint8(c & 0xFF)}
	}
	return theme.Detect(light, highContrastOn(), accent, systemColors())
}

// highContrast is the HIGHCONTRASTW structure of SystemParametersInfo.
type highContrast struct {
	size   uint32
	flags  uint32
	scheme *uint16
}

const hcfHighContrastOn = 1

func highContrastOn() bool {
	hc := highContrast{size: uint32(unsafe.Sizeof(highContrast{}))}
	err := win.SystemParametersInfo(co.SPI_GETHIGHCONTRAST, hc.size, unsafe.Pointer(&hc), co.SPIF(0)) //nolint:gosec // Win32 call
	return err == nil && hc.flags&hcfHighContrastOn != 0
}

func systemColors() theme.SystemColors {
	return theme.SystemColors{
		Window:        fromColorref(win.GetSysColor(co.COLOR_WINDOW)),
		WindowText:    fromColorref(win.GetSysColor(co.COLOR_WINDOWTEXT)),
		Highlight:     fromColorref(win.GetSysColor(co.COLOR_HIGHLIGHT)),
		HighlightText: fromColorref(win.GetSysColor(co.COLOR_HIGHLIGHTTEXT)),
		GrayText:      fromColorref(win.GetSysColor(co.COLOR_GRAYTEXT)),
		ButtonFace:    fromColorref(win.GetSysColor(co.COLOR_BTNFACE)),
		ButtonText:    fromColorref(win.GetSysColor(co.COLOR_BTNTEXT)),
		WindowFrame:   fromColorref(win.GetSysColor(co.COLOR_WINDOWFRAME)),
	}
}
