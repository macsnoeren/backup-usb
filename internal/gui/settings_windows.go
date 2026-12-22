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
	"runtime"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

// settingsWindow is the one settings window: the navigation on the left,
// the page of the selected section on the right, Close at the bottom.
// The session timeout closes the whole window.
type settingsWindow struct {
	o     *operator
	wnd   *ui.Modal
	th    *themer
	items []NavItem
	nav   *ui.Control
	rects []Rect // of the items, in the navigation's client area
	pages map[Page]*settingsPage
	// build makes the controls of a section on its page; open holds the
	// sections that still live in a modal of their own, whose page shows
	// a button that opens it.
	build map[Page]func(pg *settingsPage)
	open  map[Page]func(parent ui.Parent)
	sel   int // the selected item
	hover int // the item under the mouse, or -1
	focus bool
	pics  map[navSpec][]byte
}

// settingsPage is the child window of one section; win is the settings
// window, the owner of the dialogs a section opens.
type settingsPage struct {
	ctl *ui.Control
	th  *themer
	win *ui.Modal
}

// settings opens the settings window on the first page.
func (o *operator) settings() { o.settingsAt(PageGeneral) }

// settingsAt opens the settings window on a page.
func (o *operator) settingsAt(start Page) {
	sw := newSettingsWindow(o, start)
	sw.wnd.ShowModal()
}

func newSettingsWindow(o *operator, start Page) *settingsWindow {
	m, th := newModalThemed(o.main.wnd, o.t("gui.settings"), settingsWidth, settingsHeight)
	sw := &settingsWindow{o: o, wnd: m, th: th, items: NavItems(app.KeysState{}, runtime.GOOS), pages: map[Page]*settingsPage{}, hover: -1, pics: map[navSpec][]byte{}}
	sw.build = map[Page]func(*settingsPage){
		PageGeneral: o.general, PageDisks: o.disks, PageKeys: o.keys, PageRestore: o.restore,
		PageUpdates: o.updates,
	}
	sw.open = map[Page]func(ui.Parent){PageLog: o.logAndLanguage, PageAbout: o.about}
	for i, it := range sw.items {
		if it.Page == start {
			sw.sel = i
		}
	}
	// The window is laid out again at WM_CREATE from the real client
	// area; these places only make the controls.
	dpi := ui.DpiX(96)
	r := SettingsLayout(ui.DpiX(settingsWidth), ui.DpiY(settingsHeight), dpi)
	sw.nav = ui.NewControl(m, ui.OptsControl().Position(r.Nav.X, r.Nav.Y).Size(r.Nav.W, r.Nav.H).
		Style(co.WS_CHILD|co.WS_VISIBLE|co.WS_TABSTOP|co.WS_CLIPSIBLINGS).ExStyle(co.WS_EX_LEFT).ClassBrush(0))
	sw.navEvents()
	for _, it := range sw.items {
		if it.Page == PageHelp {
			continue
		}
		sw.pages[it.Page] = sw.newPage(it, r.Page, it.Page == start)
	}
	closeBtn := ui.NewButton(m, ui.OptsButton().Text(o.t("gui.btn.close")).Position(r.Close.X, r.Close.Y).Width(r.Close.W).Height(r.Close.H).CtrlId(uint16(co.ID_CANCEL)))
	closeBtn.On().BnClicked(func() { closeModal(m) })
	m.On().WmCreate(func(ui.WmCreate) int {
		_ = m.Hwnd().SetWindowText(o.t("gui.settings"))
		sw.layout(closeBtn)
		_ = sw.nav.Hwnd().SetWindowText(o.t(sw.items[sw.sel].Key))
		_ = m.Hwnd().SetTimer(timerOperator, 5000)
		return 0
	})
	m.On().WmTimer(timerOperator, func() {
		if o.session.Expired() {
			_ = m.Hwnd().KillTimer(timerOperator)
			closeModal(m)
		}
	})
	return sw
}

// layout places the navigation, every page and Close from the client area.
func (sw *settingsWindow) layout(closeBtn *ui.Button) {
	h := sw.wnd.Hwnd()
	rc, err := h.GetClientRect()
	if err != nil {
		return
	}
	// The modal was made with the design size as its window size; grow it
	// by the frame so the client area gets that size.
	dpi := h.GetDpiForWindow()
	wantW, wantH := theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi)
	if wr, err := h.GetWindowRect(); err == nil && (int(rc.Right) != wantW || int(rc.Bottom) != wantH) {
		frameW, frameH := int(wr.Right-wr.Left)-int(rc.Right), int(wr.Bottom-wr.Top)-int(rc.Bottom)
		_ = h.SetWindowPos(win.HWND(0), win.POINT{}, win.SIZE{Cx: int32(wantW + frameW), Cy: int32(wantH + frameH)}, co.SWP_NOMOVE|co.SWP_NOZORDER|co.SWP_NOACTIVATE) //nolint:gosec // pixel counts
		if rc, err = h.GetClientRect(); err != nil {
			return
		}
	}
	r := SettingsLayout(int(rc.Right), int(rc.Bottom), dpi)
	move := func(c interface{ Hwnd() win.HWND }, at Rect) {
		_ = c.Hwnd().SetWindowPos(win.HWND(0), win.POINT{X: int32(at.X), Y: int32(at.Y)}, win.SIZE{Cx: int32(at.W), Cy: int32(at.H)}, co.SWP_NOZORDER|co.SWP_NOACTIVATE) //nolint:gosec // pixel counts
	}
	move(sw.nav, r.Nav)
	move(closeBtn, r.Close)
	for _, pg := range sw.pages {
		move(pg.ctl, r.Page)
	}
}

// newPage makes the child window of a section, hidden unless it is the
// start page, with the section's controls on it.
func (sw *settingsWindow) newPage(it NavItem, at Rect, visible bool) *settingsPage {
	style := co.WS_CHILD | co.WS_CLIPCHILDREN | co.WS_CLIPSIBLINGS
	if visible {
		style |= co.WS_VISIBLE
	}
	ctl := ui.NewControl(sw.wnd, ui.OptsControl().Position(at.X, at.Y).Size(at.W, at.H).
		Style(style).ExStyle(co.WS_EX_LEFT|co.WS_EX_CONTROLPARENT).ClassBrush(0))
	pg := &settingsPage{ctl: ctl, th: attachTheme(ctl), win: sw.wnd}
	if build, ok := sw.build[it.Page]; ok {
		build(pg)
	} else if open, ok := sw.open[it.Page]; ok {
		sw.stubPage(pg, it, open)
	}
	return pg
}

// stubPage is the page of a section that still opens in its own window:
// its name and a button that opens it.
func (sw *settingsWindow) stubPage(pg *settingsPage, it NavItem, open func(ui.Parent)) {
	o := sw.o
	head := label(pg.ctl, o.t(it.Key), 0, 0, 500, 30)
	pg.th.role(head, theme.Heading)
	b := button(pg.ctl, o.t(it.Key)+"…", 0, 44, 260)
	b.On().BnClicked(func() {
		if o.session.Expired() {
			closeModal(sw.wnd)
			return
		}
		open(sw.wnd)
	})
}

// navEvents wires the navigation: mouse, keyboard, focus and painting.
func (sw *settingsWindow) navEvents() {
	n := sw.nav
	n.On().WmEraseBkgnd(func(ui.WmEraseBkgnd) int { return 1 })
	n.On().WmPaint(func() {
		h := n.Hwnd()
		var ps win.PAINTSTRUCT
		hdc, err := h.BeginPaint(&ps)
		if err != nil {
			return
		}
		defer h.EndPaint(&ps)
		if rc, err := h.GetClientRect(); err == nil {
			sw.paintNav(hdc, Rect{0, 0, int(rc.Right), int(rc.Bottom)})
		}
	})
	n.On().WmGetDlgCode(func(ui.WmGetDlgCode) co.DLGC { return co.DLGC_WANTARROWS })
	n.On().WmSetFocus(func(ui.WmSetFocus) { sw.focus = true; sw.repaintNav() })
	n.On().WmKillFocus(func(ui.WmKillFocus) { sw.focus = false; sw.repaintNav() })
	n.On().WmLButtonDown(func(p ui.WmMouse) {
		_, _ = n.Hwnd().SetFocus()
		if i := navIndexAt(sw.rects, int(p.Pos().X), int(p.Pos().Y)); i >= 0 {
			sw.activate(i)
		}
	})
	n.On().WmMouseMove(func(p ui.WmMouse) {
		i := navIndexAt(sw.rects, int(p.Pos().X), int(p.Pos().Y))
		if i != sw.hover {
			if sw.hover == -1 {
				var tme win.TRACKMOUSEEVENT
				tme.SetCbSize()
				tme.DwFlags, tme.HwndTrack = co.TME_LEAVE, n.Hwnd()
				_ = win.TrackMouseEvent(&tme)
			}
			sw.hover = i
			sw.repaintNav()
		}
	})
	n.On().WmMouseLeave(func() {
		if sw.hover != -1 {
			sw.hover = -1
			sw.repaintNav()
		}
	})
	n.On().WmKeyDown(func(p ui.WmKey) {
		switch p.VirtualKeyCode() {
		case co.VK_UP:
			sw.move(-1)
		case co.VK_DOWN:
			sw.move(1)
		case co.VK_HOME:
			sw.move(-len(sw.items))
		case co.VK_END:
			sw.move(len(sw.items))
		case co.VK_RETURN, co.VK_SPACE:
			sw.activate(sw.sel)
		}
	})
}

// move selects another item from the keyboard and shows its page.
func (sw *settingsWindow) move(step int) {
	i := navStep(sw.sel, len(sw.items), step)
	if i >= 0 && i != sw.sel && sw.pages[sw.items[i].Page] != nil {
		sw.show(i)
	}
}

// activate is a click or Enter on an item: Help opens the manual, a page
// shows.
func (sw *settingsWindow) activate(i int) {
	if sw.o.session.Expired() {
		closeModal(sw.wnd)
		return
	}
	it := sw.items[i]
	if it.Page == PageHelp {
		openManual(sw.wnd, sw.o.main.p)
		return
	}
	sw.show(i)
}

// show makes the page of item i the visible one.
func (sw *settingsWindow) show(i int) {
	if cur := sw.pages[sw.items[sw.sel].Page]; cur != nil && i != sw.sel {
		cur.ctl.Hwnd().ShowWindow(co.SW_HIDE)
	}
	sw.sel = i
	if pg := sw.pages[sw.items[i].Page]; pg != nil {
		pg.ctl.Hwnd().ShowWindow(co.SW_SHOW)
	}
	_ = sw.nav.Hwnd().SetWindowText(sw.o.t(sw.items[i].Key))
	sw.repaintNav()
}

func (sw *settingsWindow) repaintNav() { _ = sw.nav.Hwnd().InvalidateRect(nil, false) }

// paintNav draws every item and its name.
func (sw *settingsWindow) paintNav(hdc win.HDC, size Rect) {
	fillBackground(hdc, sw.th, size)
	dpi := sw.nav.Hwnd().GetDpiForWindow()
	p := sw.th.p
	sw.rects = NavItemRects(size, len(sw.items), dpi)
	pad := theme.Px(16, dpi)
	for i, rc := range sw.rects {
		spec := navSpec{W: rc.W, H: rc.H, DPI: dpi, Palette: p, Selected: i == sw.sel, Hover: i == sw.hover, Focus: sw.focus && i == sw.sel}
		pic, ok := sw.pics[spec]
		if !ok {
			pic = bgra(renderNavItem(spec))
			sw.pics[spec] = pic
		}
		blit(hdc, pic, rc)
		colour := p.Text
		if p.HighContrast && (spec.Selected || spec.Hover) {
			colour = p.OnAccent
		}
		drawText(hdc, sw.o.t(sw.items[i].Key), Rect{rc.X + pad, rc.Y, rc.W - pad - theme.Px(8, dpi), rc.H}, sw.th.font(theme.Body), colour, co.DT_LEFT|co.DT_VCENTER|co.DT_END_ELLIPSIS)
	}
}
