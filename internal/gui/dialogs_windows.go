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
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// newModal creates a modal window.
func newModal(parent ui.Parent, title string, w, h int) *ui.Modal {
	m, _ := newModalThemed(parent, title, w, h)
	return m
}

// newModalThemed is newModal with the window's themer.
func newModalThemed(parent ui.Parent, title string, w, h int) (*ui.Modal, *themer) {
	opts := ui.OptsModal().Title(title).Size(ui.Dpi(w, h))
	if !parent.Hwnd().IsWindowVisible() { // the settings process has no visible main window
		opts.ExStyle(co.WS_EX_LEFT | co.WS_EX_DLGMODALFRAME | co.WS_EX_APPWINDOW)
	}
	m := ui.NewModal(parent, opts)
	th := attachTheme(m)
	attachToast(m, th)
	// windigo hands the focus to the first child, which is the toast strip
	// since attachToast; move it on to the first tab stop (the password
	// field of a login, the navigation of the settings), so typing can
	// start at once.
	m.On().Wm(co.WM_SETFOCUS, func(ui.Wm) uintptr {
		if first, err := m.Hwnd().GetNextDlgTabItem(win.HWND(0), false); err == nil && first != 0 {
			_, _ = first.SetFocus()
		}
		return 0
	})
	if modalHook != nil {
		modalHook(m, title)
	}
	return m, th
}

func closeModal(m *ui.Modal) { _, _ = m.Hwnd().SendMessage(co.WM_CLOSE, 0, 0) }

func label(p ui.Parent, text string, x, y, w, h int) *ui.Static {
	return ui.NewStatic(p, ui.OptsStatic().Text(text).Position(ui.Dpi(x, y)).Size(ui.Dpi(w, h)))
}

// okButton is the default button: Enter in a field presses it.
func okButton(p ui.Parent, text string, x, y, w int) *ui.Button {
	return ui.NewButton(p, ui.OptsButton().Text(text).Position(ui.Dpi(x, y)).Width(ui.DpiX(w)).
		CtrlId(uint16(co.ID_OK)).CtrlStyle(co.BS_DEFPUSHBUTTON))
}

// cancelButton is pressed by Escape.
func cancelButton(p ui.Parent, text string, x, y, w int) *ui.Button {
	return ui.NewButton(p, ui.OptsButton().Text(text).Position(ui.Dpi(x, y)).Width(ui.DpiX(w)).CtrlId(uint16(co.ID_CANCEL)))
}

// isEmpty reports whether a field has no text, without reading it.
func isEmpty(e *ui.Edit) bool {
	n, _, _ := procGetWindowTextLength.Call(uintptr(e.Hwnd()))
	return n == 0
}

func button(p ui.Parent, text string, x, y, w int) *ui.Button {
	return ui.NewButton(p, ui.OptsButton().Text(text).Position(ui.Dpi(x, y)).Width(ui.DpiX(w)))
}

func edit(p ui.Parent, text string, x, y, w int, password bool) *ui.Edit {
	o := ui.OptsEdit().Text(text).Position(ui.Dpi(x, y)).Width(ui.DpiX(w))
	if password {
		// ES_PASSWORD shows dots and blocks copy and cut.
		o = o.CtrlStyle(co.ES_AUTOHSCROLL | co.ES_PASSWORD)
	}
	return ui.NewEdit(p, o)
}

func listView(p ui.Parent, x, y, w, h int, cols ...string) *ui.ListView {
	o := ui.OptsListView().Position(ui.Dpi(x, y)).Size(ui.Dpi(w, h)).
		CtrlStyle(co.LVS_REPORT | co.LVS_SHOWSELALWAYS).CtrlExStyle(co.LVS_EX_FULLROWSELECT)
	for _, c := range cols {
		o = o.Column(c, ui.DpiX(w/len(cols)))
	}
	return ui.NewListView(p, o)
}

// combo makes a drop-down list with selected chosen. windigo creates it with
// height 0, and without version 6 of the common controls Windows takes that
// as the height of the list: nothing to choose from. showDropDowns fixes it.
func combo(p ui.Parent, x, y, w, selected int, items ...string) *ui.ComboBox {
	return ui.NewComboBox(p, ui.OptsComboBox().Position(ui.Dpi(x, y)).Width(ui.DpiX(w)).CtrlStyle(co.CBS_DROPDOWNLIST).Texts(items...).Select(selected))
}

// The same controls at a place in pixels, for pages laid out by a
// layout function.

func staticAt(p ui.Parent, text string, rc Rect) *ui.Static {
	return ui.NewStatic(p, ui.OptsStatic().Text(text).Position(rc.X, rc.Y).Size(rc.W, rc.H))
}

func buttonAt(p ui.Parent, text string, rc Rect) *ui.Button {
	return ui.NewButton(p, ui.OptsButton().Text(text).Position(rc.X, rc.Y).Width(rc.W).Height(rc.H))
}

func editAt(p ui.Parent, rc Rect, style co.ES) *ui.Edit {
	return ui.NewEdit(p, ui.OptsEdit().Position(rc.X, rc.Y).Width(rc.W).CtrlStyle(co.ES_AUTOHSCROLL|style))
}

func comboAt(p ui.Parent, rc Rect, items ...string) *ui.ComboBox {
	return ui.NewComboBox(p, ui.OptsComboBox().Position(rc.X, rc.Y).Width(rc.W).CtrlStyle(co.CBS_DROPDOWNLIST).Texts(items...).Select(0))
}

func checkBoxAt(p ui.Parent, text string, rc Rect, style ...co.BS) *ui.CheckBox {
	o := ui.OptsCheckBox().Text(text).Position(rc.X, rc.Y).Size(rc.W, rc.H)
	for _, s := range style {
		o = o.CtrlStyle(co.BS_AUTOCHECKBOX | s)
	}
	return ui.NewCheckBox(p, o)
}

func listViewAt(p ui.Parent, rc Rect, cols ...string) *ui.ListView {
	o := ui.OptsListView().Position(rc.X, rc.Y).Size(rc.W, rc.H).
		CtrlStyle(co.LVS_REPORT | co.LVS_SHOWSELALWAYS).CtrlExStyle(co.LVS_EX_FULLROWSELECT)
	for _, c := range cols {
		o = o.Column(c, rc.W/len(cols))
	}
	return ui.NewListView(p, o)
}

// listChecked reads the tick of a row in a list with LVS_EX_CHECKBOXES:
// state image 2 is ticked, 1 is not.
func listChecked(lv *ui.ListView, index int) bool {
	state, _ := lv.Hwnd().SendMessage(co.LVM_GETITEMSTATE, win.WPARAM(index), win.LPARAM(co.LVIS_STATEIMAGEMASK))
	return (state>>12)&0xF == 2
}

// textMeasure measures texts in the font of a control, in pixels; call
// done afterwards.
func textMeasure(h win.HWND) (measure func(string) int, done func()) {
	hdc, err := h.GetDC()
	if err != nil {
		return func(s string) int { return ui.DpiX(8) * utf8.RuneCountInString(s) }, func() {}
	}
	f, _ := h.SendMessage(co.WM_GETFONT, 0, 0)
	old, ferr := hdc.SelectObjectFont(win.HFONT(f))
	measure = func(s string) int {
		if s == "" {
			return 0
		}
		sz, err := hdc.GetTextExtentPoint32(s)
		if err != nil {
			return ui.DpiX(8) * utf8.RuneCountInString(s)
		}
		return int(sz.Cx)
	}
	return measure, func() {
		if ferr == nil {
			_, _ = hdc.SelectObjectFont(old)
		}
		_ = h.ReleaseDC(hdc)
	}
}

// treeViewAt makes a folder tree with lines and buttons.
func treeViewAt(p ui.Parent, rc Rect) *ui.TreeView {
	return ui.NewTreeView(p, ui.OptsTreeView().Position(rc.X, rc.Y).Size(rc.W, rc.H).
		CtrlStyle(co.TVS_HASBUTTONS|co.TVS_HASLINES|co.TVS_LINESATROOT|co.TVS_SHOWSELALWAYS))
}

// showDropDowns gives drop-down lists room to open; Windows shrinks the
// list to the number of items. Call it from WM_CREATE on.
func showDropDowns(boxes ...*ui.ComboBox) {
	for _, b := range boxes {
		rc, err := b.Hwnd().GetWindowRect()
		if err != nil {
			continue
		}
		_ = b.Hwnd().SetWindowPos(win.HWND(0), win.POINT{},
			win.SIZE{Cx: rc.Right - rc.Left, Cy: int32(ui.DpiY(220))}, //nolint:gosec // a small constant
			co.SWP_NOMOVE|co.SWP_NOZORDER|co.SWP_NOACTIVATE)
	}
}

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procGetWindowTextLength = user32.NewProc("GetWindowTextLengthW")
	procGetWindowText       = user32.NewProc("GetWindowTextW")
)

// takeSecret reads a password field straight into a UTF-16 buffer, turns
// it into UTF-8 bytes, wipes the buffer and clears the field. No Go string
// copy of the password is made; the control's own memory is outside our
// reach.
func takeSecret(e *ui.Edit) []byte {
	h := uintptr(e.Hwnd())
	n, _, _ := procGetWindowTextLength.Call(h)
	if n == 0 || n > 4096 {
		e.SetText("")
		return nil
	}
	buf := make([]uint16, n+1)
	procGetWindowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1) //nolint:errcheck,gosec // Win32 call
	out := make([]byte, 0, n*3)
	for _, r := range utf16.Decode(buf[:n]) {
		out = utf8.AppendRune(out, r)
	}
	clear(buf)
	e.SetText("")
	return out
}

// askText asks for one line of text.
func askText(parent ui.Parent, title, prompt, initial string, p func(string, ...any) string) (string, bool) {
	m := newModal(parent, title, 380, 130)
	// windigo gives the focus to the control that was made first.
	e := edit(m, initial, 10, 35, 360, false)
	label(m, prompt, 10, 10, 360, 20)
	ok := okButton(m, p("gui.btn.ok"), 200, 75, 80)
	cancel := cancelButton(m, p("gui.btn.close"), 290, 75, 80)
	var result string
	var done bool
	ok.On().BnClicked(func() { result, done = e.Text(), true; closeModal(m) })
	cancel.On().BnClicked(func() { closeModal(m) })
	m.ShowModal()
	return result, done
}
