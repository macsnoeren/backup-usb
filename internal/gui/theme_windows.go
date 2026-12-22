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
	"strings"
	"syscall"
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
// corners, and gives every control the font of its role at the window's
// DPI. It follows a theme change and a DPI change while the window is
// open.
type themer struct {
	hwnd  func() win.HWND
	p     theme.Palette
	brush win.HBRUSH // the background; 0 in high contrast
	card  win.HBRUSH // the card, for the labels on it
	dwm   bool       // the window attributes were set
	// onCard are the labels that stand on the card and get its colour.
	onCard []interface{ Hwnd() win.HWND }
	// marked are the labels of fields with a validation error.
	marked map[win.HWND]bool
	plain  map[win.HWND]bool // check boxes without visual style (dark palette), see plainCheckBox
	fonts  *fontSet
	old    []*fontSet // fonts of earlier DPIs, freed with the window
	// roles are the controls with another font than Body: the heading,
	// captions and buttons; set with role before the window is created.
	roles []fontRole
	// onDPI runs after the fonts changed for a new DPI (the layout).
	onDPI func(dpi int, suggested *win.RECT)
	// onTheme runs after the palette changed while the window is open.
	onTheme func(p theme.Palette)
	// onReady runs once, at the first paint, when the window exists.
	onReady []func()
	// onDestroy runs when the window is gone.
	onDestroy []func()
}

type fontRole struct {
	ctl  interface{ Hwnd() win.HWND }
	role theme.FontRole
}

// font is the font of a role at the window's DPI; 0 before the first paint.
func (t *themer) font(r theme.FontRole) win.HFONT {
	if t.fonts == nil {
		return 0
	}
	return t.fonts.fonts[r]
}

// role gives a control another font than Body.
func (t *themer) role(ctl interface{ Hwnd() win.HWND }, r theme.FontRole) {
	t.roles = append(t.roles, fontRole{ctl, r})
}

// applyFonts gives every child its font: Body, Button for buttons, and
// the registered roles.
func (t *themer) applyFonts(dpi int) {
	if t.fonts != nil {
		if t.fonts.dpi == dpi {
			return
		}
		t.old = append(t.old, t.fonts) // controls may still reference them
	}
	t.fonts = newFontSet(dpi)
	for _, h := range t.hwnd().EnumChildWindows() {
		role := theme.Body
		if class, err := h.GetClassName(); err == nil && class == "Button" {
			role = theme.Button
		}
		t.fonts.apply(h, role)
	}
	for _, r := range t.roles {
		t.fonts.apply(r.ctl.Hwnd(), r.role)
	}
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
			t.applyFonts(t.hwnd().GetDpiForWindow())
			for _, f := range t.onReady {
				f()
			}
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
		t.plainCheckBox(p.HwndControl())
		_, _ = p.Hdc().SetTextColor(colorref(t.p.Text))
		if t.marked[p.HwndControl()] {
			_, _ = p.Hdc().SetTextColor(colorref(t.p.Error))
		}
		for _, c := range t.onCard {
			if c.Hwnd() == p.HwndControl() {
				_, _ = p.Hdc().SetBkColor(colorref(t.p.Card))
				return t.card
			}
		}
		_, _ = p.Hdc().SetBkColor(colorref(t.p.Background))
		return t.brush
	})
	refresh := func() {
		t.set(detectPalette())
		t.applyDwm()
		if t.onTheme != nil {
			t.onTheme(t.p)
		}
		_ = t.hwnd().InvalidateRect(nil, true)
	}
	w.On().WmThemeChanged(refresh)
	w.On().Wm(co.WM_WININICHANGE, func(p ui.Wm) uintptr { // WM_SETTINGCHANGE: also "ImmersiveColorSet"
		refresh()
		return 0
	})
	w.On().Wm(co.WM_DPICHANGED, func(p ui.Wm) uintptr {
		dpi := int(p.WParam.LoWord())
		t.applyFonts(dpi)
		if t.onDPI != nil {
			t.onDPI(dpi, (*win.RECT)(unsafe.Add(unsafe.Pointer(nil), uintptr(p.LParam)))) //nolint:gosec // Win32 message parameter
		}
		return 0
	})
	// WM_DESTROY, not WM_NCDESTROY: windigo posts the quit message of a main
	// window from its own WM_NCDESTROY handler, and a later handler for the
	// same message replaces it; the process would then never end.
	w.On().WmDestroy(t.freeAll)
	return t
}

// set takes a palette and makes its background brush.
func (t *themer) set(p theme.Palette) {
	t.free()
	t.p = p
	if !p.HighContrast {
		t.brush, _ = win.CreateBrushIndirect(&win.LOGBRUSH{Style: co.BRS_SOLID, Color: colorref(p.Background)})
		t.card, _ = win.CreateBrushIndirect(&win.LOGBRUSH{Style: co.BRS_SOLID, Color: colorref(p.Card)})
	}
}

// mark shows a label in the error colour, or normally again.
func (t *themer) mark(h win.HWND, on bool) {
	if t.marked == nil {
		t.marked = map[win.HWND]bool{}
	}
	if on {
		t.marked[h] = true
	} else {
		delete(t.marked, h)
	}
	_ = h.InvalidateRect(nil, true)
}

// standsOnCard marks labels that stand on the status card.
func (t *themer) standsOnCard(ctls ...interface{ Hwnd() win.HWND }) {
	t.onCard = append(t.onCard, ctls...)
}

// free deletes the brush; the fonts go with the window (freeAll).
func (t *themer) free() {
	if t.brush != 0 {
		_ = t.brush.DeleteObject()
		t.brush = 0
	}
	if t.card != 0 {
		_ = t.card.DeleteObject()
		t.card = 0
	}
}

// freeAll frees the brush and every font set, when the window is gone.
func (t *themer) freeAll() {
	for _, f := range t.onDestroy {
		f()
	}
	t.free()
	for _, fs := range append(t.old, t.fonts) {
		if fs != nil {
			fs.free()
		}
	}
	t.fonts, t.old = nil, nil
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

var procSetWindowTheme = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")

// plainCheckBox takes the visual style off a check box (or radio button)
// in the dark palette, and gives it back in the light one. A styled check
// box draws its text in the theme's own black and ignores the colour set
// in WM_CTLCOLORSTATIC, so on a dark background the text would vanish.
func (t *themer) plainCheckBox(h win.HWND) {
	cls, err := h.GetClassName()
	if err != nil || !strings.EqualFold(cls, "Button") {
		return
	}
	dark := t.p.Name == "dark"
	if t.plain == nil {
		t.plain = map[win.HWND]bool{}
	}
	if was, seen := t.plain[h]; seen && was == dark {
		return
	}
	t.plain[h] = dark
	var sub, id *uint16
	if dark {
		empty, _ := syscall.UTF16PtrFromString("")
		sub, id = empty, empty // no theme class: the classic look
	}
	_, _, _ = procSetWindowTheme.Call(uintptr(h), uintptr(unsafe.Pointer(sub)), uintptr(unsafe.Pointer(id))) //nolint:gosec // Win32 call
	_ = h.InvalidateRect(nil, true)
}
