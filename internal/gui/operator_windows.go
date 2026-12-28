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
	"fmt"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/password"
	"github.com/macsnoeren/backup-usb/internal/secmem"
	"github.com/macsnoeren/backup-usb/internal/update"
	"github.com/macsnoeren/backup-usb/internal/vault"
)

// operator is an open operator session.
type operator struct {
	main    *mainWindow
	session *Session
	busy    bool // follow runs: the session does not expire meanwhile
}

func (o *operator) t(key string, args ...any) string { return o.main.p.T(key, args...) }

// call runs a CLI command with the vault password; Touch keeps the session.
func (o *operator) call(args ...string) Event {
	pw := o.session.Password()
	if pw == nil {
		return Event{Event: "error", Code: 13, Message: o.t("gui.loginWrong")}
	}
	defer clear(pw)
	return o.main.cli.Call(context.Background(), [][]byte{pw}, args...)
}

// The window of a long command: its timer moves the bar while there is no
// percentage yet. A command that does not stop within stopWait after
// Cancel is ended.
const (
	timerFollow = 11
	followMs    = 125
	stopWait    = 30 * time.Second
)

// follow is call for a command that can take long: it shows the progress
// in a small window with Cancel, and returns when the command has ended.
func (o *operator) follow(parent ui.Parent, args ...string) Event {
	pw := o.session.Password()
	if pw == nil {
		return Event{Event: "error", Code: 13, Message: o.t("gui.loginWrong")}
	}
	job, err := o.main.cli.Start(context.Background(), pw, args...)
	clear(pw)
	if err != nil {
		return Event{Event: "error", Code: -1, Message: err.Error()}
	}
	m, th := newModalThemed(parent, o.t("gui.title"), 420, 116)
	cancel := cancelButton(m, o.t("gui.btn.cancel"), 310, 76, 90)
	text := label(m, o.t("gui.restoring"), 20, 16, 380, 20)
	x, y := ui.Dpi(20, 46)
	w, h := ui.Dpi(380, 10)
	bar := newProgress(m, th, Rect{x, y, w, h}, o.t("gui.progress"))
	// A restore that runs is not an operator who walked away.
	o.busy = true
	defer func() { o.busy = false; o.session.Touch() }()
	ended, stopping := false, false
	var stopAt time.Time
	stop := func() {
		if ended || stopping {
			return
		}
		stopping, stopAt = true, time.Now().Add(stopWait)
		cancel.Hwnd().EnableWindow(false)
		_ = text.Hwnd().SetWindowText(o.t("gui.stopping"))
		job.Cancel()
	}
	m.On().WmCreate(func(ui.WmCreate) int {
		bar.set(View{State: StateBusy})
		_ = m.Hwnd().SetTimer(timerFollow, followMs)
		go func() {
			for e := range job.Events {
				if e.Event != "progress" {
					continue
				}
				e := e
				m.UiThread(func() {
					bar.set(View{State: StateBusy, Progress: e.Pct})
					if !stopping {
						_ = text.Hwnd().SetWindowText(o.t("gui.restoringOf", app.HumanBytes(e.Done), app.HumanBytes(e.Total)))
					}
				})
			}
			m.UiThread(func() {
				ended = true
				// Posted, not sent: the window's own message loop has to
				// see it to end.
				_ = m.Hwnd().PostMessage(co.WM_CLOSE, 0, 0)
			})
		}()
		return 0
	})
	m.On().WmTimer(timerFollow, func() {
		bar.tick()
		if stopping && !ended && time.Now().After(stopAt) {
			job.Kill()
		}
	})
	cancel.On().BnClicked(stop)
	m.On().WmClose(func() {
		if !ended {
			stop()
			return
		}
		// This handler replaces windigo's own, which enables the owner again.
		if owner, err := m.Hwnd().GetWindow(co.GW_OWNER); err == nil {
			owner.EnableWindow(true)
		}
		_ = m.Hwnd().DestroyWindow()
	})
	m.ShowModal()
	if !ended { // the window went away with its owner
		job.Cancel()
	}
	return job.Wait()
}

// plain runs a CLI command without a password.
func (o *operator) plain(args ...string) Event {
	o.session.Touch()
	return o.main.cli.Call(context.Background(), nil, args...)
}

func (o *operator) report(parent ui.Parent, ev Event, okText string) bool {
	h := parentHwnd(parent)
	if ev.Event == "error" {
		_, _ = h.MessageBox(ev.Message, o.t("gui.title"), co.MB_ICONERROR)
		return false
	}
	if okText != "" {
		toast(parent, o.t("gui.title"), okText, ToastSuccess)
	}
	return true
}

// onGear opens the settings: after the vault password, or, when there are
// no keys yet, after the first-time setup.
func onGear(mw *mainWindow) {
	p, h := mw.p.T, mw.wnd.Hwnd()
	st, err := mw.cli.KeysState(context.Background())
	if err != nil {
		_, _ = h.MessageBox(err.Error(), p("gui.title"), co.MB_ICONERROR)
		return
	}
	if NeedsAdmin(st) && !mw.settingsOnly {
		if ActionFor(st) == GearNeedAdmin {
			if id, _ := h.MessageBox(p("gui.askAdminSetup"), p("gui.title"), co.MB_OKCANCEL|co.MB_ICONINFORMATION); id == co.ID_OK {
				mw.openElevated()
			}
			return
		}
		switch id, _ := h.MessageBox(p("gui.askAdmin"), p("gui.title"), co.MB_YESNOCANCEL|co.MB_ICONINFORMATION); id {
		case co.ID_YES:
			mw.openElevated()
			return
		case co.ID_NO:
		default:
			return
		}
	}
	switch ActionFor(st) {
	case GearSetup:
		firstSetup(mw)
	case GearNeedAdmin:
		_, _ = h.MessageBox(p("gui.needAdmin"), p("gui.title"), co.MB_ICONINFORMATION)
	case GearNoVault:
		_, _ = h.MessageBox(p("gui.noVault", st.Vault), p("gui.title"), co.MB_ICONWARNING)
	case GearLoginIncomplete:
		_, _ = h.MessageBox(p("gui.keysIncomplete", st.Vault), p("gui.title"), co.MB_ICONWARNING)
		showOperatorLogin(mw)
	default:
		showOperatorLogin(mw)
	}
}

// firstSetup makes the keys on a fresh installation with the wizard and
// opens the settings with the new password. The CLI refuses when there
// are keys already.
func firstSetup(mw *mainWindow) {
	o := &operator{main: mw}
	if !runWizard(o, StepPassword) {
		return
	}
	o.settings()
	o.session.End()
}

// showOperatorLogin asks the vault password and opens the settings.
func showOperatorLogin(mw *mainWindow) {
	p := mw.p.T
	m := newModal(mw.wnd, p("gui.title"), 380, 130)
	// windigo gives the focus to the control that was made first, also when
	// the window comes back after a message: type the password at once.
	pwEdit := edit(m, "", 10, 35, 360, true)
	label(m, p("gui.login"), 10, 10, 360, 20)
	ok := okButton(m, p("gui.btn.ok"), 200, 75, 80)
	cancel := cancelButton(m, p("gui.btn.close"), 290, 75, 80)
	var sess *Session
	ok.On().BnClicked(func() {
		raw := takeSecret(pwEdit)
		pw := secmem.From(raw)
		ev := mw.cli.Call(context.Background(), [][]byte{pw.Bytes()}, "keys", "status")
		if ev.Event != "result" {
			pw.Wipe()
			text := ev.Message
			if ev.Key == "err.vaultPassword" || text == "" {
				text = p("gui.loginWrong")
			}
			_, _ = m.Hwnd().MessageBox(text, p("gui.title"), co.MB_ICONWARNING)
			return
		}
		sess = NewSession(pw, mw.cli.OperatorTimeout(context.Background()), time.Now)
		closeModal(m)
	})
	cancel.On().BnClicked(func() { closeModal(m) })
	m.ShowModal()
	if sess == nil {
		return
	}
	o := &operator{main: mw, session: sess}
	o.settings()
	o.session.End() // a password change replaced the session
}

// about shows the version and the license notice (GPL-3.0-or-later) on
// its page.
func (o *operator) about(pg *settingsPage) {
	head := label(pg.ctl, o.t("gui.tab.about"), 0, 0, 500, 30)
	pg.th.role(head, theme.Heading)
	label(pg.ctl, o.main.aboutText(), 0, 44, 700, 480)
}

// --- General and sources (T11.6) ---

func (o *operator) loadConfig() *config.Config {
	o.session.Touch()
	cfg, err := o.main.cli.Config(context.Background())
	if err != nil {
		return config.Defaults()
	}
	return cfg
}

// The form saves an edited field after a pause, or when it loses focus.
const (
	timerForm  = 10
	formSaveMs = 900
)

// formControl is one field on the General page.
type formControl struct {
	field Field
	label *ui.Static
	edit  *ui.Edit
	combo *ui.ComboBox
	check *ui.CheckBox
}

// fieldText is the text an edit shows for a setting.
func fieldText(cfg *config.Config, f Field) string {
	raw, _ := cfg.Get(f.Key)
	switch f.Kind {
	case FieldList:
		var items []string
		_ = json.Unmarshal([]byte(raw), &items)
		return ListText(items)
	case FieldNumber, FieldBool:
		return raw
	default:
		var s string
		if json.Unmarshal([]byte(raw), &s) == nil {
			return s
		}
		return raw
	}
}

func (o *operator) general(pg *settingsPage) {
	m := pg.ctl
	dpi := ui.DpiX(96)
	page := SettingsLayout(theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi), dpi).Page
	groups := FormFields()
	ctls := map[string]*formControl{}
	var srcList *ui.ListView
	var add, remove, exclusions, pickCopy, copyOff *ui.Button
	var combos []*ui.ComboBox
	for gi, g := range GeneralLayout(page.W, page.H, dpi) {
		staticAt(m, o.t(g.Title), g.Head)
		rows := map[string]FormRow{}
		for _, r := range g.Rows {
			rows[r.Key] = r
		}
		for _, f := range groups[gi] {
			c := &formControl{field: f}
			row := rows[f.Key]
			switch f.Kind {
			case FieldSources:
				srcList = listViewAt(m, g.List, o.t("gui.tag"), o.t("gui.path"), o.t("gui.exclude"))
				add = buttonAt(m, o.t("gui.addSource"), g.Add)
				remove = buttonAt(m, o.t("gui.removeSource"), g.Remove)
				exclusions = buttonAt(m, o.t("gui.exclusions"), g.Exclusions)
			case FieldFolder:
				c.label = staticAt(m, "", row.Label)
				pickCopy = buttonAt(m, o.t("gui.copyPick"), g.Pick)
				copyOff = buttonAt(m, o.t("gui.copyOff"), g.Off)
			case FieldBool:
				// Two lines when the text is long (Dutch): the box stays at the top.
				c.check = checkBoxAt(m, o.t(f.Label), row.Ctrl, co.BS_MULTILINE|co.BS_TOP)
			case FieldChoice:
				c.label = staticAt(m, o.t(f.Label), row.Label)
				var texts []string
				for _, v := range f.Choices {
					key := "gui.choice." + f.Key + "." + v
					if f.Key == "schedule" {
						key = "gui.schedule." + v
					}
					texts = append(texts, o.t(key))
				}
				c.combo = comboAt(m, row.Ctrl, texts...)
				combos = append(combos, c.combo)
			case FieldNumber:
				c.label = staticAt(m, o.t(f.Label), row.Label)
				c.edit = editAt(m, row.Ctrl, co.ES_NUMBER)
				ui.NewUpDown(m, ui.OptsUpDown().Range(f.Min, f.Max).CtrlStyle(co.UDS_AUTOBUDDY|co.UDS_SETBUDDYINT|co.UDS_ALIGNRIGHT|co.UDS_ARROWKEYS|co.UDS_NOTHOUSANDS))
			default:
				c.label = staticAt(m, o.t(f.Label), row.Label)
				c.edit = editAt(m, row.Ctrl, 0)
			}
			ctls[f.Key] = c
		}
	}
	usb, login, tray := ctls[TaskUSB].check, ctls[TaskLogin].check, ctls["trayIcon"].check
	copyNow := ctls["copyPath"].label
	cfg := config.Defaults()
	last := map[string]string{} // what each edit showed when it was last saved or filled
	dirty := map[string]bool{}
	fillStart := func() {
		st := o.main.cli.starts(context.Background())
		usb.SetCheck(st.USB)
		login.SetCheck(st.Login)
		login.Hwnd().EnableWindow(tray.IsChecked() || st.Login)
	}
	fill := func() {
		cfg = o.loadConfig()
		for key, c := range ctls {
			switch {
			case c.edit != nil:
				text := fieldText(cfg, c.field)
				if c.edit.Text() != text { // keep the caret while the user types
					c.edit.SetText(text)
				}
				last[key] = text
			case c.combo != nil:
				v := fieldText(cfg, c.field)
				for i, choice := range c.field.Choices {
					if choice == v {
						c.combo.SelectIndex(i)
					}
				}
			case c.check != nil && key != TaskUSB && key != TaskLogin:
				c.check.SetCheck(fieldText(cfg, c.field) == "true")
			}
		}
		if cfg.CopyPath == "" {
			_ = copyNow.Hwnd().SetWindowText(o.t("gui.copyNone"))
		} else {
			_ = copyNow.Hwnd().SetWindowText(cfg.CopyPath)
		}
		copyOff.Hwnd().EnableWindow(cfg.CopyPath != "")
		srcList.DeleteAllItems()
		for _, s := range cfg.Sources {
			srcList.AddItem(s.Tag, s.Path, ListText(s.Exclude))
		}
	}
	mark := func(key string, on bool) {
		if c := ctls[key]; c != nil && c.label != nil {
			pg.th.mark(c.label.Hwnd(), on)
		}
	}
	// save sets one setting; a validation error marks the field it is
	// about and stays a dialog.
	save := func(key, value string) bool {
		ev := o.call("config", "set", key, value)
		if ev.Event == "error" {
			mark(key, true)
			if k, ok := FieldFor(ev.Message); ok {
				mark(k, true)
			}
			o.report(m, ev, "")
			return false
		}
		mark(key, false)
		toast(m, o.t("gui.title"), o.t("gui.saved"), ToastSuccess)
		return true
	}
	trayChanged := func(on bool) {
		if !on && login.IsChecked() {
			o.report(m, o.plain("uninstall", "--trigger", "login"), "")
		}
		if on && usb.IsChecked() {
			// Without a time limit for the window that stays. The task becomes
			// one of this user, who can be another one (the administrator).
			if id, _ := m.Hwnd().MessageBox(o.t("gui.taskAgain", userName()), o.t("gui.title"), co.MB_YESNO|co.MB_ICONQUESTION); id == co.ID_YES {
				o.report(m, o.plain("install"), "")
			}
		}
	}
	flush := func(key string) {
		c := ctls[key]
		delete(dirty, key)
		if c == nil || c.edit == nil {
			return
		}
		text := strings.TrimSpace(c.edit.Text())
		if text == last[key] {
			return
		}
		if save(key, text) {
			last[key] = text
			fill()
		}
	}
	m.On().WmCreate(func(_ ui.WmCreate) int {
		showDropDowns(combos...)
		fill()
		fillStart()
		return 0
	})
	m.On().WmTimer(timerForm, func() {
		_ = m.Hwnd().KillTimer(timerForm)
		for key := range dirty {
			flush(key)
		}
	})
	for key, c := range ctls {
		key, c := key, c
		switch {
		case c.edit != nil:
			c.edit.On().EnChange(func() {
				dirty[key] = true
				_ = m.Hwnd().SetTimer(timerForm, formSaveMs)
			})
			c.edit.On().EnKillFocus(func() { flush(key) })
		case c.combo != nil:
			c.combo.On().CbnSelChange(func() {
				// Takes effect at once; on an error the list goes back to
				// what is saved.
				if i := c.combo.SelectedIndex(); i >= 0 && i < len(c.field.Choices) && c.field.Choices[i] != fieldText(cfg, c.field) {
					save(key, c.field.Choices[i])
				}
				fill()
			})
		case c.check != nil && key != TaskUSB && key != TaskLogin:
			c.check.On().BnClicked(func() {
				on := c.check.IsChecked()
				if save(key, strconv.FormatBool(on)) && key == "trayIcon" {
					trayChanged(on)
				}
				fill()
				fillStart()
			})
		}
	}
	usb.On().BnClicked(func() {
		// Takes effect at once; the box shows what really is the case.
		args := []string{"uninstall", "--trigger", "usb"}
		if usb.IsChecked() {
			args = []string{"install"}
		}
		o.report(m, o.plain(args...), "")
		fillStart()
	})
	login.On().BnClicked(func() {
		cmd := "uninstall"
		if login.IsChecked() {
			cmd = "install"
		}
		o.report(m, o.plain(cmd, "--trigger", "login"), "")
		fillStart()
	})
	setCopy := func(dir string) {
		ev := o.call(CopyPathArgs(dir)...)
		switch {
		case ev.Event == "error":
			mark("copyPath", true)
			o.report(m, ev, "")
		case ev.Code == 1: // saved, but without encryption there is no copy
			mark("copyPath", false)
			_, _ = m.Hwnd().MessageBox(o.t("msg.copyNotEncrypted"), o.t("gui.title"), co.MB_ICONWARNING)
		default:
			mark("copyPath", false)
			toast(m, o.t("gui.title"), o.t("gui.saved"), ToastSuccess)
		}
		fill()
	}
	pickCopy.On().BnClicked(func() {
		if dir := pickFolder(uintptr(pg.win.Hwnd()), o.t("gui.copyPick")); dir != "" {
			setCopy(dir)
		}
	})
	copyOff.On().BnClicked(func() {
		if id, _ := m.Hwnd().MessageBox(o.t("gui.copyOffAsk"), o.t("gui.title"), co.MB_YESNO|co.MB_ICONQUESTION); id == co.ID_YES {
			setCopy("")
		}
	})
	add.On().BnClicked(func() {
		dir := pickFolder(uintptr(pg.win.Hwnd()), o.t("gui.addSource"))
		if dir == "" {
			return
		}
		tag, ok := askText(pg.win, o.t("gui.addSource"), o.t("gui.tag"), filepath.Base(dir), o.t)
		if !ok {
			return
		}
		if o.report(m, o.call("config", "add-source", "--tag", tag, "--path", dir), "") {
			fill()
		}
	})
	remove.On().BnClicked(func() {
		items := srcList.SelectedItems()
		if len(items) != 1 {
			return
		}
		if o.report(m, o.call("config", "remove-source", items[0].Text(0)), "") {
			fill()
		}
	})
	exclusions.On().BnClicked(func() {
		items := srcList.SelectedItems()
		if len(items) != 1 {
			return
		}
		tag := items[0].Text(0)
		text, ok := askText(pg.win, o.t("gui.exclusions"), o.t("gui.exclusionsPrompt", tag), items[0].Text(2), o.t)
		if !ok {
			return
		}
		if value, ok := SourcesWithExclude(cfg.Sources, tag, SplitList(text)); ok && save("sources", value) {
			fill()
		}
	})
}

// --- Advanced: the raw list of every other setting ---

func (o *operator) advanced(pg *settingsPage) {
	m := pg.ctl
	label(m, o.t("gui.advancedNote"), 0, 0, 700, 36)
	setList := listView(m, 0, 44, 700, 400, o.t("gui.setting"), o.t("gui.value"))
	value := edit(m, "", 0, 456, 580, false)
	save := button(m, o.t("gui.save"), 590, 454, 110)
	fill := func() {
		cfg := o.loadConfig()
		setList.DeleteAllItems()
		for _, k := range AdvancedKeys() {
			v, _ := cfg.Get(k)
			setList.AddItem(k, v)
		}
	}
	m.On().WmCreate(func(_ ui.WmCreate) int {
		fill()
		return 0
	})
	setList.On().LvnItemChanged(func(_ *winNMLISTVIEW) {
		if items := setList.SelectedItems(); len(items) == 1 {
			value.SetText(strings.Trim(items[0].Text(1), `"`))
		}
	})
	save.On().BnClicked(func() {
		items := setList.SelectedItems()
		if len(items) != 1 {
			return
		}
		if o.report(m, o.call("config", "set", items[0].Text(0), value.Text()), o.t("gui.saved")) {
			fill()
		}
	})
}

// --- Disks (T11.7) ---

func (o *operator) disks(pg *settingsPage) {
	m := pg.ctl
	regList := listView(m, 10, 10, 620, 120, o.t("gui.name"), o.t("gui.lastBackup"), o.t("gui.connected"))
	forget := button(m, o.t("gui.forget"), 10, 138, 120)
	label(m, o.t("gui.disksInTurn"), 140, 135, 490, 40)
	conList := listView(m, 10, 180, 620, 120, o.t("gui.path"), o.t("gui.col.label"), o.t("gui.col.state"))
	label(m, o.t("gui.name"), 10, 305, 60, 20)
	name := edit(m, "", 70, 302, 140, false)
	register := button(m, o.t("gui.register"), 220, 300, 120)
	var rep app.DisksReport
	fill := func() {
		ev := o.plain("disks")
		_ = json.Unmarshal(ev.Report, &rep)
		regList.DeleteAllItems()
		for _, r := range rep.Registered {
			c := "-"
			if r.Connected {
				c = r.Mount
			}
			regList.AddItem(r.Name, DiskLastBackup(o.main.p, r), c)
		}
		name.SetText(NextDiskName(rep.Registered))
		conList.DeleteAllItems()
		for _, v := range rep.Connected {
			conList.AddItem(v.Mount, v.Label, v.State+" "+v.Name)
		}
	}
	m.On().WmCreate(func(_ ui.WmCreate) int {
		fill()
		return 0
	})
	register.On().BnClicked(func() {
		items := conList.SelectedItems()
		if len(items) != 1 {
			return
		}
		if o.report(m, o.call("enroll", items[0].Text(0), "--name", name.Text(), "--force"), o.t("gui.saved")) {
			fill()
		}
	})
	forget.On().BnClicked(func() {
		items := regList.SelectedItems()
		if len(items) != 1 {
			return
		}
		if o.report(m, o.call("forget", items[0].Text(0)), "") {
			fill()
		}
	})
}

// --- Keys (T11.8) ---

// askNewPassword asks a new vault password twice (at least 12 characters).
func (o *operator) askNewPassword(parent ui.Parent) *secmem.Buffer {
	m := newModal(parent, o.t("gui.tab.keys"), 400, 190)
	p1 := edit(m, "", 10, 32, 380, true) // first: gets the focus
	label(m, o.t("gui.newPassword"), 10, 10, 380, 20)
	label(m, o.t("gui.repeatPassword"), 10, 65, 380, 20)
	p2 := edit(m, "", 10, 87, 380, true)
	ok := okButton(m, o.t("gui.btn.ok"), 220, 130, 80)
	cancel := cancelButton(m, o.t("gui.btn.close"), 310, 130, 80)
	var out *secmem.Buffer
	ok.On().BnClicked(func() {
		if !isEmpty(p1) && isEmpty(p2) {
			_, _ = p2.Hwnd().SetFocus() // Enter in the first field
			return
		}
		a, b := secmem.From(takeSecret(p1)), secmem.From(takeSecret(p2))
		defer b.Wipe()
		if !a.Equal(b) || utf8.RuneCount(a.Bytes()) < password.MinNewLen {
			a.Wipe()
			_, _ = m.Hwnd().MessageBox(o.t("gui.passwordRules"), o.t("gui.title"), co.MB_ICONWARNING)
			return
		}
		out = a
		closeModal(m)
	})
	cancel.On().BnClicked(func() { closeModal(m) })
	m.ShowModal()
	return out
}

func (o *operator) keys(pg *settingsPage) {
	m := pg.ctl
	// Making the keys happens before there is a password: see firstSetup.
	passwd := button(m, o.t("gui.changePassword"), 20, 15, 280)
	rotate := button(m, o.t("gui.rotateKey"), 20, 55, 280)
	update := button(m, o.t("gui.updateDisk"), 20, 95, 280)
	passwd.On().BnClicked(func() {
		pw := o.askNewPassword(pg.win)
		if pw == nil {
			return
		}
		defer pw.Wipe()
		old := o.session.Password()
		defer clear(old)
		ev := o.main.cli.Call(context.Background(), [][]byte{old, pw.Bytes(), pw.Bytes()}, "keys", "passwd")
		if o.report(m, ev, o.t("gui.saved")) {
			o.session.End()
			o.session = NewSession(secmem.From(append([]byte(nil), pw.Bytes()...)), o.session.timeout, time.Now)
		}
	})
	rotate.On().BnClicked(func() {
		if id, _ := m.Hwnd().MessageBox(o.t("gui.rotateKey")+"?", o.t("gui.title"), co.MB_YESNO|co.MB_ICONQUESTION); id != co.ID_YES {
			return
		}
		ev := o.call("keys", "rotate")
		o.report(m, ev, ev.Text())
	})
	update.On().BnClicked(func() {
		// The copy folder needs no disk; it comes first when it waits.
		var keys []vault.Key
		if ev := o.call("keys", "status", "--json"); ev.Event != "error" {
			_ = json.Unmarshal(ev.Report, &keys)
		}
		var done []string
		for _, args := range RewrapCalls(keys) {
			ev := o.call(args...)
			if !o.report(m, ev, "") {
				break
			}
			var r app.RewrapReport
			_ = json.Unmarshal([]byte(ev.Text()), &r)
			for _, id := range r.OldKeysFree {
				if ans, _ := m.Hwnd().MessageBox(o.t("keys.oldFree", id), o.t("gui.title"), co.MB_YESNO|co.MB_ICONQUESTION); ans == co.ID_YES {
					remove := append([]string{"keys", "rewrap", "--remove-old"}, SourceArgs(r.Disk == app.CopySourceName)...)
					o.report(m, o.call(remove...), o.t("keys.oldRemoved", id))
				}
			}
			done = append(done, o.t("keys.rewrapped", r.Disk, r.Rewrapped, r.Current))
		}
		if len(done) > 0 {
			toast(m, o.t("gui.title"), strings.Join(done, " · "), ToastInfo)
		}
	})
}

// --- Browse and restore (T11.10) ---

func (o *operator) restore(pg *settingsPage) {
	m := pg.ctl
	dpi := ui.DpiX(96)
	page := SettingsLayout(theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi), dpi).Page
	r := RestoreLayout(page.W, page.H, dpi)
	source := comboAt(m, r.Source, o.t("gui.sourceDisk"), o.t("gui.sourceCopy"))
	periods := listViewAt(m, r.Periods, o.t("gui.periods"), o.t("gui.tag"), o.t("gui.col.disk"))
	tree := treeViewAt(m, r.Tree)
	bg := buttonAt(m, o.t("gui.testBreakglass"), r.Breakglass)
	crumbs := make([]*ui.Button, maxCrumbs)
	for i := range crumbs {
		crumbs[i] = buttonAt(m, "", Rect{r.Crumbs.X, r.Crumbs.Y, 1, r.Crumbs.H}) // setCrumbs places them
	}
	search := editAt(m, r.Search, 0)
	find := buttonAt(m, o.t("gui.search"), r.Find)
	files := listViewAt(m, r.Files, o.t("gui.files"), o.t("gui.size"), o.t("gui.modified"))
	note := staticAt(m, "", r.Note)
	staticAt(m, o.t("gui.restoreWhat"), r.ScopeLabel)
	var scopes []string
	for _, k := range ScopeKeys {
		scopes = append(scopes, o.t(k))
	}
	scope := comboAt(m, r.Scope, scopes...)
	toDir := buttonAt(m, o.t("gui.restoreTo"), r.ToFolder)
	toOrig := buttonAt(m, o.t("gui.restoreOriginal"), r.Original)

	var cur struct{ week, tag, path string }
	var entries []app.ListEntry           // what the files list was loaded with
	var shown []app.ListEntry             // the entry of each row of the list
	searched := false                     // entries are the result of a search
	var crumbPaths []string               // the folder behind each visible crumb
	nodes := map[string]ui.TreeViewItem{} // the tree item of each folder
	loaded := map[string]bool{}           // folders whose subfolders are in the tree
	fromCopy := func() []string { return SourceArgs(source.SelectedIndex() == 1) }
	fillFiles := func() {
		files.SetRedraw(false)
		defer func() {
			files.SetRedraw(true)
			_ = files.Hwnd().InvalidateRect(nil, true)
		}()
		files.DeleteAllItems()
		shown = FilterEntries(entries, search.Text(), cur.path, searched)
		for _, e := range shown {
			mod := ""
			if !e.Modified.IsZero() {
				mod = e.Modified.Local().Format("2006-01-02 15:04")
			}
			files.AddItem(RowName(e, cur.path, searched), SizeText(o.main.p, e), mod)
		}
	}
	setCrumbs := func() {
		var vis []PlacedCrumb
		if cur.tag != "" {
			measure, done := textMeasure(crumbs[0].Hwnd())
			vis = PlaceCrumbs(Breadcrumb(cur.tag, cur.path), r.Crumbs, theme.Px(4, dpi), theme.Px(10, dpi), maxCrumbs, measure)
			done()
		}
		crumbPaths = crumbPaths[:0]
		for i, b := range crumbs {
			if i >= len(vis) {
				b.Hwnd().ShowWindow(co.SW_HIDE)
				continue
			}
			at := vis[i].Rect
			_ = b.Hwnd().SetWindowText(strings.ReplaceAll(vis[i].Name, "&", "&&"))                                                                                           // a single & underlines
			_ = b.Hwnd().SetWindowPos(win.HWND(0), win.POINT{X: int32(at.X), Y: int32(at.Y)}, win.SIZE{Cx: int32(at.W), Cy: int32(at.H)}, co.SWP_NOZORDER|co.SWP_NOACTIVATE) //nolint:gosec // pixel counts
			crumbPaths = append(crumbPaths, vis[i].Path)
			b.Hwnd().ShowWindow(co.SW_SHOW)
		}
	}
	// The first paint sets the fonts; what was measured before is wrong.
	pg.th.onReady = append(pg.th.onReady, setCrumbs)
	// addNodes puts the subfolders of a loaded folder in the tree, once.
	addNodes := func(folder string) {
		parent, ok := nodes[folder]
		if !ok || loaded[folder] {
			return
		}
		loaded[folder] = true
		for _, n := range TreeFrom(entries) {
			child := parent.AddChild(n.Name)
			child.SetData(n.Path)
			nodes[n.Path] = child
		}
		parent.Expand(true)
	}
	// showFiles loads a folder of the chosen backup (or a search) into the
	// list, and its subfolders into the tree.
	showFiles := func(args ...string) {
		if cur.tag == "" {
			return
		}
		ev := o.call(append(append([]string{"list", "--week", cur.week, "--tag", cur.tag}, fromCopy()...), args...)...)
		if !o.report(m, ev, "") {
			// Not the rows of the folder before: they are not in this one.
			entries, searched = nil, false
			fillFiles()
			setCrumbs()
			return
		}
		var res app.ListResult
		_ = json.Unmarshal(ev.Report, &res)
		entries, searched = res.Entries, len(args) > 0 && args[0] == "--search"
		fillFiles()
		setCrumbs()
		if len(args) == 0 || args[0] == "--path" {
			addNodes(cur.path)
		}
	}
	// openFolder shows a folder and selects it in the tree.
	openFolder := func(folder string) {
		cur.path = folder
		showFiles("--path", folder)
		if item, ok := nodes[folder]; ok {
			_, _ = tree.Hwnd().SendMessage(co.TVM_SELECTITEM, win.WPARAM(co.TVGN_CARET), win.LPARAM(item.Htreeitem()))
		}
	}
	loadPeriods := func() {
		periods.DeleteAllItems()
		files.DeleteAllItems()
		tree.DeleteAllItems()
		clear(nodes)
		clear(loaded)
		entries, shown, searched = nil, nil, false
		cur.week, cur.tag, cur.path = "", "", ""
		setCrumbs()
		_ = note.Hwnd().SetWindowText("")
		if len(fromCopy()) > 0 {
			// OneDrive "files on demand": what is only online is
			// downloaded first.
			_ = note.Hwnd().SetWindowText(o.t("gui.copySlow"))
		}
		ev := o.plain(append([]string{"list"}, fromCopy()...)...)
		if ev.Event == "error" {
			_ = note.Hwnd().SetWindowText(ev.Message)
			return
		}
		var res app.ListResult
		_ = json.Unmarshal(ev.Report, &res)
		sort.Slice(res.Periods, func(i, j int) bool { return res.Periods[i].Period > res.Periods[j].Period })
		for _, p := range res.Periods {
			for _, t := range p.Tags {
				periods.AddItem(p.Period, t, p.Disk)
			}
		}
	}
	// openPeriod shows one backup of one source: the tag as the root of the
	// tree, its top folder in the list.
	openPeriod := func(item ui.ListViewItem) {
		cur.week, cur.tag, cur.path = item.Text(0), item.Text(1), ""
		tree.DeleteAllItems()
		clear(nodes)
		clear(loaded)
		root := tree.AddRoot(cur.tag)
		root.SetData("")
		nodes[""] = root
		showFiles()
	}
	m.On().WmCreate(func(_ ui.WmCreate) int {
		showDropDowns(source, scope)
		files.SetExtendedStyle(true, co.LVS_EX_CHECKBOXES)
		for i, w := range fileColumns(r.Files.W, dpi) {
			files.Col(i).SetWidth(w)
		}
		loadPeriods()
		if items := periods.Items(); o.main.screenshots && len(items) > 0 {
			items[0].Select(true)
			openPeriod(items[0]) // the picture in the manual shows a backup
		}
		return 0
	})
	source.On().CbnSelChange(func() {
		o.session.Touch()
		loadPeriods()
	})
	periods.On().LvnItemActivate(func(_ *winNMITEMACTIVATE) {
		if items := periods.SelectedItems(); len(items) == 1 {
			openPeriod(items[0])
		}
	})
	tree.On().TvnSelChanged(func(p *win.NMTREEVIEW) {
		item := tree.Item(p.ItemNew.HItem)
		if folder, ok := item.Data().(string); ok && folder != cur.path {
			cur.path = folder
			showFiles("--path", folder)
		}
	})
	tree.On().TvnItemExpanding(func(p *win.NMTREEVIEW) bool {
		// Expanding a folder that was never shown loads its subfolders.
		if folder, ok := tree.Item(p.ItemNew.HItem).Data().(string); ok && !loaded[folder] && co.TVE(p.Action) == co.TVE_EXPAND {
			openFolder(folder)
		}
		return false
	})
	files.On().LvnItemActivate(func(_ *winNMITEMACTIVATE) {
		items := files.SelectedItems()
		if len(items) == 1 && items[0].Index() < len(shown) && shown[items[0].Index()].Dir {
			openFolder(strings.TrimSuffix(shown[items[0].Index()].Path, "/"))
		}
	})
	for i, b := range crumbs {
		i := i
		b.On().BnClicked(func() {
			if i < len(crumbPaths) {
				openFolder(crumbPaths[i])
			}
		})
	}
	search.On().EnChange(fillFiles) // filters what is loaded as you type
	find.On().BnClicked(func() {    // searches the whole backup
		if strings.TrimSpace(search.Text()) == "" {
			showFiles("--path", cur.path)
			return
		}
		showFiles("--search", strings.TrimSpace(search.Text()))
	})
	rows := func() []ListItem {
		var items []ListItem
		for _, it := range files.Items() {
			if it.Index() >= len(shown) {
				break
			}
			e := shown[it.Index()]
			items = append(items, ListItem{Path: strings.TrimSuffix(e.Path, "/"), Dir: e.Dir, Checked: listChecked(files, it.Index()), Selected: it.IsSelected()})
		}
		return items
	}
	// doRestore asks where to only when there is something to restore; a
	// question that is cancelled restores nothing.
	doRestore := func(where func(sc RestoreScope, items []ListItem) (dest []string, ok bool)) {
		o.session.Touch()
		if cur.tag == "" {
			toast(m, o.t("gui.title"), o.t("gui.openBackupFirst"), ToastWarning)
			return
		}
		sc, items := RestoreScope(max(scope.SelectedIndex(), 0)), rows()
		what, ok := RestoreFiles(sc, cur.path, items)
		if !ok {
			toast(m, o.t("gui.title"), o.t("gui.selectFiles"), ToastWarning)
			return
		}
		dest, ok := where(sc, items)
		if !ok {
			return
		}
		args := append([]string{"restore", "--week", cur.week, "--tag", cur.tag}, fromCopy()...)
		ev := o.follow(pg.win, append(append(args, what...), dest...)...)
		if ev.Event == "error" && ev.Key == "err.cancelled" {
			toast(m, o.t("gui.title"), o.t("gui.restoreStopped"), ToastWarning)
			return
		}
		var rep app.RestoreReport
		_ = json.Unmarshal(ev.Report, &rep)
		// Damaged files are an error, but the others were restored; another
		// error stopped the restore.
		if !OnlyDamaged(ev, rep) && !o.report(m, ev, "") {
			return
		}
		icon := co.MB_ICONINFORMATION
		if rep.SkippedCount+rep.FailedCount > 0 {
			icon = co.MB_ICONWARNING
		}
		if ans, _ := m.Hwnd().MessageBox(RestoredText(o.main.p, rep)+"\n\n"+o.t("gui.openFolder"), o.t("gui.title"), co.MB_YESNO|icon); ans == co.ID_YES {
			_ = shellExecute("open", rep.Destination)
		}
	}
	toDir.On().BnClicked(func() {
		doRestore(func(RestoreScope, []ListItem) ([]string, bool) {
			return RestoreTo(pickFolder(uintptr(pg.win.Hwnd()), o.t("gui.restorePick")))
		})
	})
	toOrig.On().BnClicked(func() {
		doRestore(func(sc RestoreScope, items []ListItem) ([]string, bool) {
			if AskOriginal(sc, items) {
				if ans, _ := m.Hwnd().MessageBox(o.t("gui.restoreAskOriginal"), o.t("gui.title"), co.MB_YESNO|co.MB_ICONQUESTION); ans != co.ID_YES {
					return nil, false
				}
			}
			return []string{"--original"}, true
		})
	})
	bg.On().BnClicked(func() {
		file := fileDialog(uintptr(pg.win.Hwnd()), false, o.t("gui.testBreakglass"), "")
		if file == "" {
			return
		}
		ev := o.plain(append([]string{"verify", "--identity", file}, fromCopy()...)...)
		o.report(m, ev, o.t("gui.breakglassOK"))
	})
}

// --- Log and language (T11.11) ---

func (o *operator) logAndLanguage(pg *settingsPage) {
	m := pg.ctl
	open := button(m, o.t("gui.openLog"), 20, 15, 320)
	label(m, o.t("gui.language"), 20, 65, 100, 20)
	current := 0
	if o.main.p.Lang == "nl" {
		current = 1
	}
	lang := combo(m, 120, 62, 120, current, "English", "Nederlands")
	save := button(m, o.t("gui.save"), 250, 60, 90)
	m.On().WmCreate(func(_ ui.WmCreate) int {
		showDropDowns(lang)
		return 0
	})
	open.On().BnClicked(func() {
		cfg := o.loadConfig()
		_ = shellExecute("open", filepath.Join(cfg.LogDir(config.Dir()), config.LogFileName))
	})
	save.On().BnClicked(func() {
		l := "en"
		if lang.SelectedIndex() == 1 {
			l = "nl"
		}
		o.report(m, o.call("config", "set", "language", l), fmt.Sprintf("%s (%s)", o.t("gui.saved"), l))
	})
}

// --- Updates (T16.8) ---

// updates lets the operator switch the automatic check and choose the
// repository, and lets anyone check now.
func (o *operator) updates(pg *settingsPage) {
	m := pg.ctl
	cfg := o.loadConfig()
	check := ui.NewCheckBox(m, ui.OptsCheckBox().Text(o.t("gui.update.check")).Position(ui.Dpi(20, 15)).Size(ui.Dpi(660, 20)))
	// The controls exist from the page's WM_CREATE on; a SetCheck before
	// that is lost, and Save would then switch the check off unasked.
	m.On().WmCreate(func(ui.WmCreate) int {
		check.SetCheck(cfg.UpdateCheck)
		return 0
	})
	label(m, o.t("gui.update.repo"), 20, 48, 400, 20)
	repo := edit(m, cfg.UpdateRepo, 20, 70, 400, false)
	save := button(m, o.t("gui.save"), 20, 105, 100)
	now := button(m, o.t("gui.update.checkNow"), 130, 105, 130)
	status := label(m, "", 20, 145, 400, 40)
	setStatus := func(ev Event) {
		var res update.Result
		if ev.Event == "error" {
			_ = status.Hwnd().SetWindowText(ev.Message)
			return
		}
		if json.Unmarshal(ev.Report, &res) == nil {
			_ = status.Hwnd().SetWindowText(LastCheckText(o.main.p, res))
		}
	}
	m.On().WmShowWindow(func(p ui.WmShowWindow) {
		if p.IsBeingShown() {
			go func() {
				ev := o.plain("update", "check", "--auto")
				m.UiThread(func() { setStatus(ev) })
			}()
		}
	})
	save.On().BnClicked(func() {
		on := "false"
		if check.IsChecked() {
			on = "true"
		}
		if !o.report(m, o.call("config", "set", "updateRepo", strings.TrimSpace(repo.Text())), "") {
			return
		}
		o.report(m, o.call("config", "set", "updateCheck", on), o.t("gui.saved"))
	})
	now.On().BnClicked(func() {
		_ = status.Hwnd().SetWindowText(o.t("gui.busyWait"))
		go func() {
			ev := o.plain("update", "check")
			m.UiThread(func() {
				setStatus(ev)
				var res update.Result
				if ev.Event != "error" && json.Unmarshal(ev.Report, &res) == nil && !res.Available && !res.Checked.IsZero() {
					toast(m, o.t("gui.title"), o.t("update.upToDate", res.Current), ToastInfo)
				}
			})
		}()
	})
}

// userName is the Windows user of this process, for messages.
func userName() string {
	u, err := user.Current()
	if err != nil {
		return "?"
	}
	return u.Username
}
