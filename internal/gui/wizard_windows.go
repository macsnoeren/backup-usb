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
	"context"
	"encoding/json"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/password"
	"github.com/macsnoeren/backup-usb/internal/secmem"
)

// wizardWindow is the first-time setup: one page per step, the step and
// a progress bar at the top, Back, Next and Cancel at the bottom.
type wizardWindow struct {
	o        *operator
	wnd      *ui.Modal
	wiz      *Wizard
	title    *ui.Static
	progress *progressControl
	back     *ui.Button
	next     *ui.Button
	cancel   *ui.Button
	pages    map[WizardStep]*settingsPage
	pw       *secmem.Buffer // the new password until the keys are made
	keyFile  string         // where the break-glass key went; "" until the keys exist
	finished bool
}

// runWizard shows the first-time setup from a step (the screenshots start
// further on) and reports whether the keys were made; o.session is then
// set.
func runWizard(o *operator, start WizardStep) bool {
	m, th := newModalThemed(o.main.wnd, o.t("gui.wizard.title"), wizardWidth, wizardHeight)
	w := &wizardWindow{o: o, wnd: m, wiz: NewWizard(), pages: map[WizardStep]*settingsPage{}}
	w.wiz.force(start)
	dpi := ui.DpiX(96)
	r := WizardLayout(theme.Px(wizardWidth, dpi), theme.Px(wizardHeight, dpi), dpi)
	w.title = staticAt(m, "", r.Title)
	th.role(w.title, theme.Heading)
	w.progress = newProgress(m, th, r.Progress, o.t("gui.progress"))
	for step := StepPassword; step <= StepDone; step++ {
		ctl := ui.NewControl(m, ui.OptsControl().Position(r.Page.X, r.Page.Y).Size(r.Page.W, r.Page.H).
			Style(co.WS_CHILD|co.WS_CLIPCHILDREN|co.WS_CLIPSIBLINGS).ExStyle(co.WS_EX_LEFT|co.WS_EX_CONTROLPARENT).ClassBrush(0))
		pg := &settingsPage{ctl: ctl, th: attachTheme(ctl), win: m}
		w.pages[step] = pg
	}
	w.back = buttonAt(m, o.t("gui.btn.back"), r.Back)
	w.next = ui.NewButton(m, ui.OptsButton().Text(o.t("gui.btn.next")).Position(r.Next.X, r.Next.Y).Width(r.Next.W).Height(r.Next.H).CtrlId(uint16(co.ID_OK)).CtrlStyle(co.BS_DEFPUSHBUTTON))
	w.cancel = ui.NewButton(m, ui.OptsButton().Text(o.t("gui.btn.cancel")).Position(r.Cancel.X, r.Cancel.Y).Width(r.Cancel.W).Height(r.Cancel.H).CtrlId(uint16(co.ID_CANCEL)))
	onNext := map[WizardStep]func() bool{
		StepPassword:   w.passwordPage(r.Page),
		StepBreakglass: w.breakglassPage(r.Page),
		StepSource:     w.sourcePage(r.Page),
		StepDisk:       w.diskPage(r.Page),
		StepDone:       w.donePage(r.Page),
	}
	m.On().WmCreate(func(ui.WmCreate) int {
		w.layout(r)
		w.show()
		return 0
	})
	w.back.On().BnClicked(func() {
		if w.wiz.Back() {
			w.show()
		}
	})
	w.next.On().BnClicked(func() {
		if w.wiz.Step() == StepDone {
			w.finished = true
			closeModal(m)
			return
		}
		if onNext[w.wiz.Step()]() {
			w.wiz.Complete()
			w.wiz.Next()
			w.show()
		}
	})
	w.cancel.On().BnClicked(func() { closeModal(m) })
	m.On().WmClose(func() {
		// Once the keys exist the key must be confirmed as stored before
		// the window closes; before that, cancelling forgets the password.
		if w.keyFile != "" && !w.wiz.done[StepBreakglass] {
			_, _ = m.Hwnd().MessageBox(o.t("gui.wizard.confirmFirst"), o.t("gui.title"), co.MB_ICONWARNING)
			return
		}
		if w.pw != nil {
			w.pw.Wipe()
			w.pw = nil
		}
		// This handler replaces windigo's own, which enables the owner
		// again; without that the window behind stays frozen.
		if owner, err := m.Hwnd().GetWindow(co.GW_OWNER); err == nil {
			owner.EnableWindow(true)
		}
		_ = m.Hwnd().DestroyWindow()
	})
	m.ShowModal()
	return o.session != nil
}

// layout grows the window by its frame so the client area has the
// design size, like the settings window.
func (w *wizardWindow) layout(r WizardRects) {
	h := w.wnd.Hwnd()
	rc, err := h.GetClientRect()
	if err != nil {
		return
	}
	wantW, wantH := r.Cancel.Right()+r.Title.X, r.Cancel.Bottom()+r.Title.Y
	if wr, err := h.GetWindowRect(); err == nil && (int(rc.Right) != wantW || int(rc.Bottom) != wantH) {
		frameW, frameH := int(wr.Right-wr.Left)-int(rc.Right), int(wr.Bottom-wr.Top)-int(rc.Bottom)
		_ = h.SetWindowPos(win.HWND(0), win.POINT{}, win.SIZE{Cx: int32(wantW + frameW), Cy: int32(wantH + frameH)}, co.SWP_NOMOVE|co.SWP_NOZORDER|co.SWP_NOACTIVATE) //nolint:gosec // pixel counts
	}
}

// show puts the current step on screen.
func (w *wizardWindow) show() {
	step := w.wiz.Step()
	i, n := w.wiz.Progress()
	_ = w.title.Hwnd().SetWindowText(w.o.t("gui.wizard.step", i, n, w.o.t(StepKeys[step])))
	w.progress.set(View{State: StateChecking, Progress: (i - 1) * 100 / (n - 1)})
	for s, pg := range w.pages {
		cmd := co.SW_HIDE
		if s == step {
			cmd = co.SW_SHOW
		}
		pg.ctl.Hwnd().ShowWindow(cmd)
	}
	w.back.Hwnd().EnableWindow(w.wiz.CanBack())
	label := "gui.btn.next"
	if step == StepDone {
		label = "gui.btn.finish"
	}
	_ = w.next.Hwnd().SetWindowText(w.o.t(label))
	w.cancel.Hwnd().EnableWindow(step < StepDone)
}

// passwordPage asks the vault password twice; Next takes it.
func (w *wizardWindow) passwordPage(page Rect) func() bool {
	m, o := w.pages[StepPassword].ctl, w.o
	px := func(v int) int { return theme.Px(v, ui.DpiX(96)) }
	staticAt(m, o.t("gui.wizard.passwordHint"), Rect{0, 0, page.W, px(60)})
	staticAt(m, o.t("gui.newPassword"), Rect{0, px(72), page.W, px(20)})
	p1 := editAt(m, Rect{0, px(94), page.W, px(24)}, co.ES_PASSWORD)
	staticAt(m, o.t("gui.repeatPassword"), Rect{0, px(130), page.W, px(20)})
	p2 := editAt(m, Rect{0, px(152), page.W, px(24)}, co.ES_PASSWORD)
	return func() bool {
		if !isEmpty(p1) && isEmpty(p2) {
			_, _ = p2.Hwnd().SetFocus() // Enter in the first field
			return false
		}
		a, b := secmem.From(takeSecret(p1)), secmem.From(takeSecret(p2))
		defer b.Wipe()
		if !a.Equal(b) || utf8.RuneCount(a.Bytes()) < password.MinNewLen {
			a.Wipe()
			_, _ = w.wnd.Hwnd().MessageBox(o.t("gui.passwordRules"), o.t("gui.title"), co.MB_ICONWARNING)
			return false
		}
		if w.pw != nil {
			w.pw.Wipe()
		}
		w.pw = a
		return true
	}
}

// breakglassPage saves the key to a new file (which makes the keys) and
// wants the confirmation that it is stored.
func (w *wizardWindow) breakglassPage(page Rect) func() bool {
	m, o := w.pages[StepBreakglass].ctl, w.o
	px := func(v int) int { return theme.Px(v, ui.DpiX(96)) }
	staticAt(m, o.t("gui.wizard.breakglassHint"), Rect{0, 0, page.W, px(48)})
	choose := buttonAt(m, o.t("gui.wizard.chooseKeyFile"), Rect{0, px(56), px(260), px(24)})
	saved := staticAt(m, "", Rect{0, px(92), page.W, px(110)})
	print := buttonAt(m, o.t("gui.print"), Rect{0, px(210), px(120), px(24)})
	confirm := checkBoxAt(m, o.t("gui.confirmStored"), Rect{0, px(244), page.W, px(20)})
	m.On().WmCreate(func(ui.WmCreate) int {
		print.Hwnd().EnableWindow(false)
		confirm.Hwnd().EnableWindow(false)
		return 0
	})
	makeKeys := func() bool {
		if w.pw == nil {
			return false
		}
		h := w.wnd.Hwnd()
		file := ""
		for {
			file = fileDialog(uintptr(h), true, o.t("gui.breakglassTitle"), "usb-backup-breakglass.txt")
			if file == "" {
				return false
			}
			if IsNewFile(file) {
				break
			}
			_, _ = h.MessageBox(o.t("err.fileExists", file), o.t("gui.title"), co.MB_ICONWARNING)
		}
		ev := o.main.cli.Call(context.Background(), [][]byte{w.pw.Bytes(), w.pw.Bytes()}, "keys", "init", "--breakglass-out", file)
		if !o.report(w.wnd, ev, "") {
			return false
		}
		w.keyFile = file
		o.session = NewSession(w.pw, o.main.cli.OperatorTimeout(context.Background()), time.Now) // takes pw over
		w.pw = nil
		_ = saved.Hwnd().SetWindowText(o.t("gui.breakglassSaved", file))
		choose.Hwnd().EnableWindow(false)
		print.Hwnd().EnableWindow(true)
		confirm.Hwnd().EnableWindow(true)
		w.back.Hwnd().EnableWindow(false) // the password is set now
		return true
	}
	choose.On().BnClicked(func() { makeKeys() })
	print.On().BnClicked(func() { _ = shellExecute("print", w.keyFile) })
	return func() bool {
		if w.keyFile == "" {
			return makeKeys() && confirm.IsChecked()
		}
		if !confirm.IsChecked() {
			toast(w.wnd, o.t("gui.title"), o.t("gui.wizard.confirmFirst"), ToastWarning)
			return false
		}
		return true
	}
}

// sourcePage adds folders to back up; none is fine for now.
func (w *wizardWindow) sourcePage(page Rect) func() bool {
	m, o := w.pages[StepSource].ctl, w.o
	px := func(v int) int { return theme.Px(v, ui.DpiX(96)) }
	staticAt(m, o.t("gui.wizard.sourceHint"), Rect{0, 0, page.W, px(40)})
	list := listViewAt(m, Rect{0, px(48), page.W, page.H - px(48) - px(32)}, o.t("gui.tag"), o.t("gui.path"))
	add := buttonAt(m, o.t("gui.addSource"), Rect{0, page.H - px(24), px(160), px(24)})
	fill := func() {
		if o.session == nil {
			return
		}
		list.DeleteAllItems()
		for _, s := range o.loadConfig().Sources {
			list.AddItem(s.Tag, s.Path)
		}
	}
	m.On().WmShowWindow(func(p ui.WmShowWindow) {
		if p.IsBeingShown() {
			fill()
		}
	})
	add.On().BnClicked(func() {
		dir := pickFolder(uintptr(w.wnd.Hwnd()), o.t("gui.addSource"))
		if dir == "" {
			return
		}
		tag, ok := askText(w.wnd, o.t("gui.addSource"), o.t("gui.tag"), filepath.Base(dir), o.t)
		if !ok {
			return
		}
		if o.report(w.wnd, o.call("config", "add-source", "--tag", tag, "--path", dir), "") {
			fill()
		}
	})
	return func() bool { return true }
}

// diskPage registers a connected disk; without one, later.
func (w *wizardWindow) diskPage(page Rect) func() bool {
	m, o := w.pages[StepDisk].ctl, w.o
	px := func(v int) int { return theme.Px(v, ui.DpiX(96)) }
	staticAt(m, o.t("gui.wizard.diskHint"), Rect{0, 0, page.W, px(40)})
	list := listViewAt(m, Rect{0, px(48), page.W, page.H - px(48) - px(32)}, o.t("gui.path"), o.t("gui.col.label"), o.t("gui.col.state"))
	staticAt(m, o.t("gui.name"), Rect{0, page.H - px(20), px(60), px(20)})
	name := editAt(m, Rect{px(64), page.H - px(24), px(160), px(24)}, 0)
	register := buttonAt(m, o.t("gui.register"), Rect{px(232), page.H - px(24), px(120), px(24)})
	fill := func() {
		if o.session == nil {
			return
		}
		var rep app.DisksReport
		_ = json.Unmarshal(o.plain("disks").Report, &rep)
		list.DeleteAllItems()
		for _, v := range rep.Connected {
			list.AddItem(v.Mount, v.Label, v.State+" "+v.Name)
		}
		name.SetText(NextDiskName(rep.Registered))
	}
	m.On().WmShowWindow(func(p ui.WmShowWindow) {
		if p.IsBeingShown() {
			fill()
		}
	})
	register.On().BnClicked(func() {
		items := list.SelectedItems()
		if len(items) != 1 {
			return
		}
		if o.report(w.wnd, o.call("enroll", items[0].Text(0), "--name", name.Text(), "--force"), o.t("gui.saved")) {
			fill()
		}
	})
	return func() bool { return true }
}

// donePage says what happens next.
func (w *wizardWindow) donePage(page Rect) func() bool {
	staticAt(w.pages[StepDone].ctl, w.o.t("gui.wizard.doneText"), Rect{0, 0, page.W, theme.Px(100, ui.DpiX(96))})
	return func() bool { return true }
}
