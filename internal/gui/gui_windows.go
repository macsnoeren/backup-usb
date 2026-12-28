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

// Package gui contains the Windows user interface. It starts
// usb-backup-cli as a child process for all work.
package gui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/gui/glyph"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/update"
	"github.com/macsnoeren/backup-usb/internal/week"
)

// Version is the program version, set by main.
var Version = "dev"

const (
	className      = "UsbBackupGuiMain"
	guiMutex       = "UsbBackupGui"
	settingsMutex  = "UsbBackupSettings"
	timerDevice    = 1
	timerOperator  = 2
	timerSettings  = 3
	timerTray      = 4
	timerUpdate    = 5
	timerSpin      = 6 // the spinner of the status card
	spinMs         = 125
	deviceSettleMs = 2500

	// Menu commands; windigo numbers its controls down from 0xDFFF.
	cmdSettings = 101
	cmdExit     = 102
	cmdAbout    = 103
	cmdTrayOpen = 104
)

// mainWindow is the status screen.
type mainWindow struct {
	wnd      *ui.Main
	theme    *themer
	buttons  *buttonSet
	toast    *toastStrip
	card     cardPicture
	cardRect Rect // where the card is, from the layout
	spin     int  // the spinner frame
	spinning bool
	head     *cardText
	detail   *cardText
	footer   *footerControl
	progress *progressControl
	action   *ui.Button
	gear     *ui.Button
	help     *ui.Button
	// The update banner (T16.8): a strip under the footer.
	banner   *ui.Static
	bInstall *ui.Button
	bLater   *ui.Button
	bSkip    *ui.Button
	bNew     *ui.Button
	menu     win.HMENU
	cli      CLI
	p        msg.Printer
	model    *Model
	mu       sync.Mutex
	job      *Job
	auto     bool
	lastView View
	drawn    bool // render ran once: from then on it only draws changes
	// settingsOnly: this process only shows the settings, as administrator.
	settingsOnly bool
	// settingsOpen: such a process was started and has not ended yet.
	settingsOpen bool

	// The icon next to the clock; see tray_windows.go. Only used in the
	// window's own thread, unless noted otherwise.
	opts     Options
	start    TraySettings
	tray     *trayIcon // nil: off
	schedule week.Schedule
	viewAt   time.Time // when lastView was new
	hinted   bool      // told that the program keeps running
	// Update state, only in the window's thread.
	updateRes       update.Result
	updateDismissed bool // Later was clicked
	updateBusy      bool // the setup is being downloaded or started
	bannerShown     bool
	screenshots     bool // screenshot mode: no automatic check
	// Also used elsewhere.
	trayOn   atomic.Bool
	arrivals Arrivals
	diskMu   sync.Mutex // one look at the disks at a time
	pending  bool       // under mu: a disk came during a run
	retrying atomic.Bool
}

// Main shows the window. "--auto" starts a backup at once (USB trigger);
// "--tray" starts hidden, behind the icon (at login); "--settings" only shows the settings, and is how the window opens them as
// administrator. The window itself, and so every backup, keeps running
// without administrator rights.
func Main(args []string) int {
	runtime.LockOSThread()
	if testMode != nil { // only in a test build (build tag "fakes")
		if code, ok := testMode(args); ok {
			return code
		}
	}
	o := ParseOptions(args)
	if o.Settings && !singleInstance(settingsMutex) {
		return 0
	}
	if !o.Settings && !singleInstance(guiMutex) {
		secondStart(o)
		return 0
	}
	cli, err := DefaultCLI()
	lang := msg.Default
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), startTimeout(o))
		err = cli.CheckVersion(ctx, Version)
		if err == nil {
			lang = cli.Language(ctx)
		}
		cancel()
	}
	p := msg.Printer{Lang: lang}
	if err != nil {
		_, _ = win.HWND(0).MessageBox(p.T("gui.versionError", err.Error()), p.T("gui.title"), co.MB_ICONERROR)
		return 1
	}
	tray, hidden := TraySettings{}, false
	if !o.Settings {
		// Unreadable settings (changed without the operator): no icon, and
		// the window shows what is wrong.
		ctx, cancel := context.WithTimeout(context.Background(), startTimeout(o))
		tray, err = cli.TraySettings(ctx)
		cancel()
		hidden = o.Tray && err == nil
		if hidden && !tray.Icon {
			return 0 // switched off since it was set to start at login
		}
	}
	m := newMainWindow(cli, p, o, tray, hidden)
	return m.wnd.RunAsMain()
}

// startTimeout is how long the CLI may take at the start: longer when a user
// just logged in and everything starts at once.
func startTimeout(o Options) time.Duration {
	if o.Tray {
		return 2 * time.Minute
	}
	return 20 * time.Second
}

// secondStart passes a start on to the window that is there already.
func secondStart(o Options) {
	h, ok := win.FindWindow(win.ClassNameStr(className), "")
	if !ok {
		return
	}
	id, msgErr := win.RegisterWindowMessage(checkMessage)
	act := SecondStart(o)
	if act == SecondCheck && msgErr == nil {
		_ = win.AllowSetForegroundWindow(asfwAny) // without the icon it comes to the front
		if h.PostMessage(id, checkDisk, 0) == nil {
			return
		}
		act = SecondShow // refused: the window runs as administrator
	}
	if act == SecondShow {
		h.ShowWindow(co.SW_RESTORE)
		h.SetForegroundWindow()
		if msgErr == nil {
			_ = h.PostMessage(id, checkOpened, 0)
		}
	}
}

// testMode, when set, may take over the program (screenshots, see
// screenshots_windows.go). It is only set in a build with the tag "fakes".
var testMode func(args []string) (code int, ok bool)

// modalHook, when set, sees every modal window as it is made (screenshots).
var modalHook func(m *ui.Modal, title string)

func newMainWindow(cli CLI, p msg.Printer, o Options, tray TraySettings, hidden bool) *mainWindow {
	m := newMainWindowControls(cli, p, o, tray, hidden)
	m.events()
	return m
}

// newMainWindowControls makes the status screen and its controls, without
// the events that start backups.
func newMainWindowControls(cli CLI, p msg.Printer, o Options, tray TraySettings, hidden bool) *mainWindow {
	settingsOnly := o.Settings
	opts := ui.OptsMain().Title(p.T("gui.title")).Size(ui.Dpi(statusWidth, statusHeight)).Center(true)
	var menu win.HMENU
	if settingsOnly {
		opts.ClassName(className + "Settings").Style(co.WS_CAPTION | co.WS_SYSMENU).CmdShow(co.SW_HIDE)
	} else {
		menu = newMainMenu(p.T)
		// windigo's own style plus a sizing frame and a maximize box; the
		// layout follows the size (StatusLayout).
		style := co.WS_CAPTION | co.WS_SYSMENU | co.WS_CLIPCHILDREN | co.WS_BORDER | co.WS_MINIMIZEBOX | co.WS_MAXIMIZEBOX | co.WS_THICKFRAME
		opts.ClassName(className).Menu(menu)
		if hidden {
			// Without WS_VISIBLE, which would show the window before it is
			// hidden.
			opts.CmdShow(co.SW_HIDE)
		} else {
			style |= co.WS_VISIBLE
		}
		opts.Style(style)
	}
	wnd := ui.NewMain(opts)
	th := attachTheme(wnd)
	bs := attachButtons(wnd, th)
	m := &mainWindow{wnd: wnd, theme: th, buttons: bs, menu: menu, cli: cli, p: p, auto: o.Auto, settingsOnly: settingsOnly, opts: o, start: tray, model: NewModel(p.Lang, time.Now)}
	// The places come from StatusLayout at the first WM_SIZE; the sizes
	// here only keep the controls visible until then.
	r := StatusLayout(ui.DpiX(statusWidth), ui.DpiY(statusHeight), 96, true)
	button := func(key string, kind ButtonKind, rc Rect, onCard bool) *ui.Button {
		return bs.add(wnd, kind, p.T(key), rc, onCard).ctl
	}
	static := func(text string, rc Rect, style co.SS) *ui.Static {
		return ui.NewStatic(wnd, ui.OptsStatic().Text(text).Position(rc.X, rc.Y).Size(rc.W, rc.H).CtrlStyle(style))
	}
	m.gear = bs.addIcon(wnd, glyph.Gear, p.T("gui.btn.settings"), r.Gear).ctl
	m.help = bs.addIcon(wnd, glyph.Help, p.T("gui.btn.help"), r.Help).ctl
	m.help.On().BnClicked(func() { openManual(m.wnd, p) })
	m.head = newCardText(wnd, th, r.Head, p.T("gui.checking"), theme.Heading)
	m.detail = newCardText(wnd, th, r.Detail, "", theme.Body)
	wnd.On().WmPaint(func() {
		var ps win.PAINTSTRUCT
		hdc, err := wnd.Hwnd().BeginPaint(&ps)
		if err != nil {
			return
		}
		m.paintCard(hdc)
		wnd.Hwnd().EndPaint(&ps)
	})
	wnd.On().WmTimer(timerSpin, func() {
		m.spin++
		rc := m.cardRect.rect()
		_ = wnd.Hwnd().InvalidateRect(&rc, false)
		m.progress.tick()
	})
	m.progress = newProgress(wnd, th, r.Progress, p.T("gui.progress"))
	m.action = button("", Primary, r.Action, true)
	m.footer = newFooter(wnd, th, r.Footer)
	// The banner is hidden until there is an update; the window grows by
	// bannerHeight when it shows.
	m.banner = static("", r.Banner, co.SS_LEFT)
	m.bInstall = button("gui.update.install", Primary, r.BInstall, false)
	m.bLater = button("gui.update.later", Secondary, r.BLater, false)
	m.bSkip = button("gui.update.skip", Secondary, r.BSkip, false)
	m.bNew = button("gui.update.whatsNew", Secondary, r.BNew, false)
	m.toast = attachToast(wnd, th)
	th.onDPI = func(_ int, suggested *win.RECT) {
		_ = wnd.Hwnd().SetWindowPos(win.HWND(0), win.POINT{X: suggested.Left, Y: suggested.Top}, win.SIZE{Cx: suggested.Right - suggested.Left, Cy: suggested.Bottom - suggested.Top}, co.SWP_NOZORDER|co.SWP_NOACTIVATE)
	}
	wnd.On().WmSize(func(p ui.WmSize) {
		if p.Request() != co.SIZE_REQ_MINIMIZED {
			m.layout(p.ClientAreaSize())
		}
	})
	wnd.On().WmGetMinMaxInfo(func(p ui.WmGetMinMaxInfo) {
		h := wnd.Hwnd()
		w, hh := MinStatusSize(h.GetDpiForWindow(), m.bannerShown)
		// Add the frame: the window rectangle minus the client rectangle.
		if wr, err := h.GetWindowRect(); err == nil {
			if cr, err := h.GetClientRect(); err == nil {
				w += int(wr.Right - wr.Left - cr.Right + cr.Left)
				hh += int(wr.Bottom - wr.Top - cr.Bottom + cr.Top)
			}
		}
		p.Info().PtMinTrackSize = win.POINT{X: int32(w), Y: int32(hh)} //nolint:gosec // pixel counts
	})
	th.role(m.banner, theme.Caption)
	return m
}

// paintCard draws the status card for the current view and theme; the
// picture is rendered again only when something it depends on changed.
func (m *mainWindow) paintCard(hdc win.HDC) {
	if m.cardRect.W <= 0 || m.theme == nil {
		return
	}
	m.card.update(cardSpec{
		W: m.cardRect.W, H: m.cardRect.H, DPI: m.wnd.Hwnd().GetDpiForWindow(),
		Palette: m.theme.p, Tone: toneOf(m.lastView), Glyph: glyphFor(m.lastView.State), Frame: m.spin,
	})
	m.card.paint(hdc, m.cardRect)
}

// animate runs the timer while the view shows a spinner or an
// indeterminate progress bar.
func (m *mainWindow) animate(v View) {
	sliding := m.progress.set(v)
	spin := sliding || glyphFor(v.State) == glyph.Spinner
	if spin == m.spinning {
		return
	}
	m.spinning = spin
	if spin {
		_ = m.wnd.Hwnd().SetTimer(timerSpin, spinMs)
	} else {
		_ = m.wnd.Hwnd().KillTimer(timerSpin)
	}
}

// layout places every control for the client size, from StatusLayout.
func (m *mainWindow) layout(size win.SIZE) {
	h := m.wnd.Hwnd()
	r := StatusLayout(int(size.Cx), int(size.Cy), h.GetDpiForWindow(), m.bannerShown)
	m.cardRect = r.Card
	places := []struct {
		ctl interface{ Hwnd() win.HWND }
		rc  Rect
	}{
		{m.help, r.Help}, {m.gear, r.Gear}, {m.head.ctl, r.Head}, {m.detail.ctl, r.Detail}, {m.progress.ctl, r.Progress},
		{m.action, r.Action}, {m.footer.ctl, r.Footer}, {m.banner, r.Banner}, {m.bInstall, r.BInstall},
		{m.bLater, r.BLater}, {m.bSkip, r.BSkip}, {m.bNew, r.BNew},
	}
	dwp, err := win.BeginDeferWindowPos(len(places))
	if err != nil {
		return
	}
	for _, pl := range places {
		if pl.ctl.Hwnd() == 0 {
			continue
		}
		dwp, err = dwp.DeferWindowPos(pl.ctl.Hwnd(), win.HWND(0), win.POINT{X: int32(pl.rc.X), Y: int32(pl.rc.Y)}, win.SIZE{Cx: int32(pl.rc.W), Cy: int32(pl.rc.H)}, co.SWP_NOZORDER|co.SWP_NOACTIVATE) //nolint:gosec // pixel counts
		if err != nil {
			return
		}
	}
	_ = dwp.EndDeferWindowPos()
	m.toast.place()
	_ = h.InvalidateRect(nil, true) // centred texts move
}

// bannerControls are the controls of the update banner.
func (m *mainWindow) bannerControls() []win.HWND {
	return []win.HWND{m.banner.Hwnd(), m.bInstall.Hwnd(), m.bLater.Hwnd(), m.bSkip.Hwnd(), m.bNew.Hwnd()}
}

// showBanner shows or hides the banner and resizes the window to fit.
func (m *mainWindow) showBanner(show bool) {
	if show == m.bannerShown {
		return
	}
	m.bannerShown = show
	h := m.wnd.Hwnd()
	rc, err := h.GetWindowRect()
	if err == nil && !h.IsZoomed() {
		d := theme.Px(bannerHeight, h.GetDpiForWindow())
		if !show {
			d = -d
		}
		_ = h.SetWindowPos(win.HWND(0), win.POINT{}, win.SIZE{Cx: rc.Right - rc.Left, Cy: rc.Bottom - rc.Top + int32(d)}, co.SWP_NOMOVE|co.SWP_NOZORDER|co.SWP_NOACTIVATE) //nolint:gosec // small pixel counts
	} else if cr, err := h.GetClientRect(); err == nil {
		m.layout(win.SIZE{Cx: cr.Right, Cy: cr.Bottom}) // maximized: same size, new layout
	}
	cmd := co.SW_HIDE
	if show {
		cmd = co.SW_SHOW
	}
	for _, c := range m.bannerControls() {
		c.ShowWindow(cmd)
	}
}

// layoutBanner decides from the current state whether the banner shows
// and what it says; called by render and after a check.
func (m *mainWindow) layoutBanner() {
	res := m.updateRes
	show := !m.updateDismissed && (m.updateBusy || OfferUpdate(res, m.lastView, m.busy(), m.settingsOnly, false))
	if !show {
		m.showBanner(false)
		return
	}
	canInstall := CanInstall(m.lastView, m.busy(), m.settingsOnly, runtime.GOOS, runtime.GOARCH, res.Setup)
	b := BannerFor(m.p, res, canInstall)
	if !m.updateBusy {
		_ = m.banner.Hwnd().SetWindowText(b.Text)
	}
	has := map[BannerButton]bool{}
	for _, x := range b.Buttons {
		has[x] = true
	}
	for btn, ctl := range map[BannerButton]*ui.Button{BannerInstall: m.bInstall, BannerLater: m.bLater, BannerSkip: m.bSkip, BannerWhatsNew: m.bNew} {
		visible := has[btn]
		if visible {
			ctl.Hwnd().ShowWindow(co.SW_SHOW)
		} else {
			ctl.Hwnd().ShowWindow(co.SW_HIDE)
		}
		ctl.Hwnd().EnableWindow(!m.updateBusy)
	}
	m.showBanner(true)
}

// checkUpdate asks the CLI, which asks the release page at most once a
// day, and shows the banner when a newer version is known.
func (m *mainWindow) checkUpdate() {
	if m.screenshots || m.settingsOnly || m.busy() {
		return
	}
	go func() {
		ev := m.cli.Call(context.Background(), nil, "update", "check", "--auto")
		var res update.Result
		if ev.Event != "result" || json.Unmarshal(ev.Report, &res) != nil {
			return // offline, refused, or a development build: quiet
		}
		m.wnd.UiThread(func() {
			if res.Latest != m.updateRes.Latest {
				m.updateDismissed = false // a newer version than the one put off
			}
			m.updateRes = res
			m.layoutBanner()
		})
	}()
}

// updateEvents wires the banner buttons.
func (m *mainWindow) updateEvents() {
	m.bLater.On().BnClicked(func() {
		m.updateDismissed = true
		m.layoutBanner()
	})
	m.bSkip.On().BnClicked(func() {
		v := m.updateRes.Latest
		m.updateDismissed = true
		m.layoutBanner()
		go func() {
			ev := m.cli.Call(context.Background(), nil, "update", "skip", v)
			m.wnd.UiThread(func() {
				if ev.Event == "error" {
					_, _ = m.wnd.Hwnd().MessageBox(ev.Message, m.p.T("gui.title"), co.MB_ICONWARNING)
					return
				}
				m.updateRes.Skipped = true
			})
		}()
	})
	m.bNew.On().BnClicked(func() {
		if ReleasePageOK(m.updateRes.URL) {
			_ = shellExecute("open", m.updateRes.URL)
		}
	})
	m.bInstall.On().BnClicked(func() { m.installUpdate() })
}

// installUpdate downloads the setup through the CLI (signature and hash
// are checked there), then opens the file with only read sharing, hashes
// it on the open handle and starts it. The window closes once the setup
// runs; the setup asks for administrator rights itself.
func (m *mainWindow) installUpdate() {
	if m.updateBusy || !CanInstall(m.lastView, m.busy(), m.settingsOnly, runtime.GOOS, runtime.GOARCH, m.updateRes.Setup) {
		return
	}
	m.updateBusy = true
	_ = m.banner.Hwnd().SetWindowText(DownloadText(m.p, -1))
	m.layoutBanner()
	fail := func(text string) {
		m.updateBusy = false
		m.layoutBanner()
		if text != "" {
			_, _ = m.wnd.Hwnd().MessageBox(text, m.p.T("gui.title"), co.MB_ICONERROR)
		}
	}
	go func() {
		j, err := m.cli.Start(context.Background(), nil, "update", "download")
		if err != nil {
			m.wnd.UiThread(func() { fail(err.Error()) })
			return
		}
		for e := range j.Events {
			if e.Event == "progress" {
				pct := e.Pct
				m.wnd.UiThread(func() { _ = m.banner.Hwnd().SetWindowText(DownloadText(m.p, pct)) })
			}
		}
		res := j.Wait()
		m.wnd.UiThread(func() {
			if res.Event != "result" || res.Code != 0 {
				fail(res.Text())
				return
			}
			var got update.Downloaded
			if json.Unmarshal(res.Report, &got) != nil || got.Path == "" {
				fail(m.p.T("update.badDownload"))
				return
			}
			// A backup may have started while the setup was downloading
			// (a disk came in); then the setup waits for the next click.
			if !CanInstall(m.lastView, m.busy(), m.settingsOnly, runtime.GOOS, runtime.GOARCH, m.updateRes.Setup) {
				fail("")
				return
			}
			_ = m.banner.Hwnd().SetWindowText(m.p.T("gui.update.starting"))
			err := startDownloadedSetup(uintptr(m.wnd.Hwnd()), got.Path, got.SHA256)
			switch {
			case errors.Is(err, errDeclined):
				fail("")
			case err != nil:
				fail(err.Error())
			default:
				m.quit()
			}
		})
	}()
}

// settingsEvents shows the settings and ends with them.
func (m *mainWindow) settingsEvents() {
	m.wnd.On().WmCreate(func(_ ui.WmCreate) int {
		setWindowIcon(uintptr(m.wnd.Hwnd()))
		_ = m.wnd.Hwnd().SetTimer(timerSettings, 10) // after the message loop started
		return 0
	})
	m.wnd.On().WmTimer(timerSettings, func() {
		_ = m.wnd.Hwnd().KillTimer(timerSettings)
		onGear(m)
		_ = m.wnd.Hwnd().DestroyWindow()
	})
}

// openElevated opens the settings as administrator, in a process of their
// own, and waits for it in the background.
func (m *mainWindow) openElevated() {
	exe, err := os.Executable()
	var wait func()
	if err == nil {
		wait, err = startElevated(uintptr(m.wnd.Hwnd()), exe, settingsArg)
	}
	if errors.Is(err, errDeclined) {
		return
	}
	if err != nil {
		_, _ = m.wnd.Hwnd().MessageBox(err.Error(), m.p.T("gui.title"), co.MB_ICONERROR)
		return
	}
	m.settingsOpen = true
	m.render(m.lastView)
	go func() {
		wait()
		m.wnd.UiThread(func() {
			m.settingsOpen = false
			m.render(m.lastView)
		})
		m.reloadTray()
		m.refreshStatus()
	}()
}

func (m *mainWindow) events() {
	if m.settingsOnly {
		m.settingsEvents()
		return
	}
	m.wnd.On().WmCreate(func(_ ui.WmCreate) int {
		setWindowIcon(uintptr(m.wnd.Hwnd()))
		m.viewAt = time.Now()
		tray := m.setTray(m.start)
		m.render(m.model.View())
		_ = m.wnd.Hwnd().SetTimer(timerUpdate, int(UpdateFirstCheck/time.Millisecond))
		go func() {
			if tray {
				m.baseline() // first: refresh finds a disk that comes now
			}
			m.refresh(m.auto, m.opts.Tray)
		}()
		return 0
	})
	// A disk was plugged in: check again after the drive letter settled.
	m.wnd.On().WmDeviceChange(func(p ui.WmDeviceChange) co.BROADCAST_QUERY {
		switch p.Event() {
		case co.DBT_DEVICEARRIVAL:
			_ = m.wnd.Hwnd().SetTimer(timerDevice, deviceSettleMs)
		case co.DBT_DEVICEREMOVECOMPLETE:
			if m.tray != nil {
				m.arrivals.Removed(volumeLetters(p))
			}
		}
		return co.BROADCAST_QUERY_OK
	})
	m.wnd.On().WmTimer(timerDevice, func() {
		_ = m.wnd.Hwnd().KillTimer(timerDevice)
		m.deviceSettled()
	})
	m.trayEvents()
	m.updateEvents()
	m.wnd.On().WmTimer(timerUpdate, func() {
		_ = m.wnd.Hwnd().KillTimer(timerUpdate)
		m.checkUpdate()
		_ = m.wnd.Hwnd().SetTimer(timerUpdate, int(UpdateInterval/time.Millisecond))
	})
	m.action.On().BnClicked(func() { m.onAction() })
	settings := func() {
		onGear(m)
		go m.reloadTray()
	}
	m.gear.On().BnClicked(settings)
	m.wnd.On().WmCommandAccelMenu(cmdSettings, settings)
	m.wnd.On().WmCommandAccelMenu(cmdExit, func() { m.exit() })
	m.wnd.On().WmCommandAccelMenu(cmdAbout, func() { m.showAbout(m.wnd) })
	m.wnd.On().WmClose(func() {
		if m.hide() {
			return
		}
		if m.busy() {
			return // never close during a backup; use Cancel
		}
		m.quit()
	})
}

// newMainMenu makes the menu bar; 0 (no menu) if Windows refuses.
func newMainMenu(t func(string, ...any) string) win.HMENU {
	bar, err := win.CreateMenu()
	if err != nil {
		return 0
	}
	file, err1 := win.CreatePopupMenu()
	help, err2 := win.CreatePopupMenu()
	if err1 != nil || err2 != nil {
		return 0
	}
	appendMenu(file, cmdSettings, t("gui.menu.settings"))
	appendMenuSeparator(file)
	appendMenu(file, cmdExit, t("gui.menu.exit"))
	appendMenu(help, cmdAbout, t("gui.menu.about"))
	appendSubMenu(bar, file, t("gui.menu.file"))
	appendSubMenu(bar, help, t("gui.menu.help"))
	return bar
}

// showAbout shows version, settings folder, key state and license. It needs
// no password.
func (m *mainWindow) showAbout(parent ui.Parent) {
	_, _ = parentHwnd(parent).MessageBox(m.aboutText(), m.p.T("gui.tab.about"), co.MB_ICONINFORMATION)
}

// aboutText is the version, the keys state and the license notice.
func (m *mainWindow) aboutText() string {
	a := AboutInfo{Version: Version, Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH, Folder: config.Dir()}
	a.Keys, a.KeysErr = m.cli.KeysState(context.Background())
	return AboutText(m.p, a)
}

func (m *mainWindow) busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.job != nil
}

// refresh reads the status (footer, disk that is due) and, if start is
// set, starts a backup; otherwise a dry run shows which disk is expected.
// passive: the user did not start the program, but logged in or clicked the
// icon.
func (m *mainWindow) refresh(start, passive bool) {
	ctx := context.Background()
	m.refreshStatus()
	if start {
		m.startRun(runOptions{args: []string{"--wait", "30"}})
		return
	}
	// Show "insert X" or "wrong disk" without writing anything.
	res := m.cli.Call(ctx, nil, "run", "--dry-run")
	m.wnd.UiThread(func() {
		if m.tray != nil && m.busy() {
			return // a backup started meanwhile; its messages count
		}
		m.viewAt = time.Now()
		switch {
		case res.Event == "error":
			v := m.model.Apply(res)
			m.render(v)
			m.attend(&Attendant{}, res, v)
		case !StartWhenReady(m.schedule, passive):
			m.render(View{State: StateNoDisk, Headline: m.p.T("gui.waiting"), Footer: m.model.View().Footer, Items: m.model.View().Items, Progress: -1})
		default:
			m.render(View{State: StateChecking, Headline: m.p.T("gui.checking"), Footer: m.model.View().Footer, Items: m.model.View().Items, Progress: -1})
			go m.refresh(true, passive)
		}
	})
}

// refreshStatus reads the status for the footer and the disk that is due.
func (m *mainWindow) refreshStatus() {
	ev := m.cli.Call(context.Background(), nil, "status")
	var st app.StatusReport
	if json.Unmarshal(ev.Report, &st) == nil {
		m.wnd.UiThread(func() { m.model.SetStatus(&st); m.render(m.model.View()) })
	}
}

// runOptions say why a run starts.
type runOptions struct {
	args []string
	// inserted: because a registered disk was plugged in.
	inserted bool
	// fresh are the new disks it is for; more: others came at the same time.
	fresh []string
	more  bool
}

// startRun starts a backup; false when one is running.
func (m *mainWindow) startRun(o runOptions) bool {
	m.mu.Lock()
	if m.job != nil {
		m.mu.Unlock()
		return false
	}
	att := &Attendant{Inserted: o.inserted} // used in the window's thread
	j, err := m.cli.Start(context.Background(), nil, append([]string{"run"}, o.args...)...)
	if err != nil {
		m.mu.Unlock()
		m.wnd.UiThread(func() {
			v := View{State: StateFailed, Color: Red, Headline: m.p.T("gui.failed"), Detail: err.Error(), Progress: -1, Button: ButtonRetry}
			m.render(v)
			m.attend(att, Event{Event: "error"}, v)
		})
		return true
	}
	m.job = j
	m.pending = o.more
	m.mu.Unlock()
	go func() {
		var last Event
		for e := range j.Events {
			e := e
			last = e
			m.arrivals.Seen(e.Disk)
			m.wnd.UiThread(func() {
				v := m.model.Apply(e)
				m.viewAt = time.Now()
				m.render(v)
				m.attend(att, e, v)
			})
		}
		m.mu.Lock()
		m.job = nil
		pending := m.pending
		m.pending = false
		m.mu.Unlock()
		// Footer with the new numbers; an ejected disk is not listed any
		// more, then the numbers of the backup report stay.
		ev := m.cli.Call(context.Background(), nil, "status")
		var st app.StatusReport
		if json.Unmarshal(ev.Report, &st) == nil && len(st.Disks) > 0 {
			m.wnd.UiThread(func() {
				m.model.SetStatus(&st)
				v := m.lastView
				v.Footer, v.Items = m.model.View().Footer, m.model.View().Items
				m.render(v)
			})
		}
		m.runEnded(o, last, pending)
	}()
	return true
}

func (m *mainWindow) onAction() {
	switch m.lastView.Button {
	case ButtonCancel:
		m.mu.Lock()
		if m.job != nil {
			m.job.Cancel()
		}
		m.mu.Unlock()
	case ButtonRetry:
		go m.refresh(true, false)
	case ButtonDetails:
		_, _ = m.wnd.Hwnd().MessageBox(m.lastView.Details, m.p.T("gui.btn.details"), co.MB_ICONINFORMATION)
	case ButtonEject:
		go func() {
			ev := m.cli.Call(context.Background(), nil, "eject")
			m.wnd.UiThread(func() {
				if ev.Event == "error" {
					_, _ = m.wnd.Hwnd().MessageBox(ev.Message, m.p.T("gui.title"), co.MB_ICONWARNING)
					return
				}
				var r map[string]string
				_ = json.Unmarshal(ev.Report, &r)
				v := m.lastView
				v.Headline, v.Button, v.Detail = m.p.T("gui.ejected", r["ejected"]), ButtonNone, ""
				m.render(v)
			})
		}()
	}
}

// render draws what changed since the last view.
func (m *mainWindow) render(v View) {
	ch, first := changed(m.lastView, v), !m.drawn
	m.lastView, m.drawn = v, true
	m.animate(v)
	if m.cardRect.W > 0 && (ch.Card || first) {
		rc := m.cardRect.rect()
		_ = m.wnd.Hwnd().InvalidateRect(&rc, false)
	}
	m.head.set(v.Headline)
	m.detail.set(v.Detail)
	if v.Footer != "" && (ch.Footer || first) {
		m.footer.set(v.Items, v.Footer)
	}
	label := map[Button]string{ButtonCancel: "gui.btn.cancel", ButtonEject: "gui.btn.eject", ButtonDetails: "gui.btn.details", ButtonRetry: "gui.btn.retry"}[v.Button]
	switch {
	case !ch.Action && !first:
	case label == "":
		m.action.Hwnd().ShowWindow(co.SW_HIDE)
	default:
		m.action.SetText(m.p.T(label))
		m.action.Hwnd().ShowWindow(co.SW_SHOW)
	}
	if ch.Title || first {
		icon := map[Color]string{Green: "✔ ", Orange: "⚠ ", Red: "✖ "}[v.Color]
		_ = m.wnd.Hwnd().SetWindowText(strings.TrimSpace(icon + m.p.T("gui.title")))
	}
	// The settings and closing are not available while a backup runs.
	if m.tray != nil {
		m.tray.setTip(TrayTip(m.p, v))
	}
	idle := !v.State.Running() && !m.settingsOpen
	m.gear.Hwnd().EnableWindow(idle)
	if m.menu != 0 {
		_ = m.menu.EnableMenuItemByCmd(idle, cmdSettings, cmdExit)
	}
	if m.banner != nil {
		m.layoutBanner()
	}
}

// openManual opens manual.html next to the program in the default browser
// (ShellExecute, no shell), or the manual on GitHub when it is not there.
func openManual(owner ui.Parent, p msg.Printer) {
	target := app.ManualURL
	if exe, err := os.Executable(); err == nil {
		target = app.ManualLocation(exe, "windows", func(f string) bool {
			st, err := os.Stat(f)
			return err == nil && st.Mode().IsRegular()
		})
	}
	if err := shellExecute("open", target); err != nil {
		_, _ = owner.Hwnd().MessageBox(p.T("gui.noManual", target), p.T("gui.title"), co.MB_ICONWARNING)
	}
}
