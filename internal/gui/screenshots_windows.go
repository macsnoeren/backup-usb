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

//go:build fakes

package gui

// The screenshot mode of a test build: with USB_BACKUP_SCREENSHOTS=<folder>
// the window plays every screen of Screens with a stand-in for the CLI (this
// program itself, with USB_BACKUP_SCREENSHOT_CLI=1, answering FakeAnswer),
// captures it with PrintWindow and saves it as <folder>\<name>.png. It
// exists only with the build tag "fakes": a real build never reads these
// variables.

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/secmem"
	"github.com/macsnoeren/backup-usb/internal/update"
)

const timerShot = 9

// stuckAfter is how long a screen may take before the run gives up: a
// dialog that waits for a click would otherwise hang the CI job for hours.
const stuckAfter = 2 * time.Minute

func init() {
	testMode = func(args []string) (int, bool) {
		if os.Getenv("USB_BACKUP_SCREENSHOT_CLI") == "1" {
			fmt.Println(FakeAnswer(args[1:]))
			return 0, true
		}
		if dir := os.Getenv("USB_BACKUP_SCREENSHOTS"); dir != "" {
			return runScreenshots(dir), true
		}
		return 0, false
	}
}

// shooter walks through Screens.
type shooter struct {
	dir     string
	m       *mainWindow
	i       int
	capture bool // the status screen of Screens[i] is drawn; save it next
	name    string
	suffix  string // "-dark" for the dark theme
	failed  error
	// steps counts every stage that was reached and stage names the last
	// one; the watchdog ends the run when they stop changing.
	steps atomic.Int64
	stage atomic.Pointer[string]
}

// note records a stage and prints it, so the log shows how far the run got.
func (s *shooter) note(stage string) {
	s.stage.Store(&stage)
	s.steps.Add(1)
	fmt.Println("screenshots:", stage)
}

// watchdog ends the process when no stage is reached for stuckAfter.
func (s *shooter) watchdog() {
	last, since := s.steps.Load(), time.Now()
	for range time.Tick(5 * time.Second) {
		if n := s.steps.Load(); n != last {
			last, since = n, time.Now()
			continue
		}
		if time.Since(since) >= stuckAfter {
			stage := ""
			if p := s.stage.Load(); p != nil {
				stage = *p
			}
			fmt.Fprintf(os.Stderr, "screenshots: no progress for %s after %q\n", stuckAfter, stage)
			os.Exit(2)
		}
	}
}

func runScreenshots(dir string) int {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cli := CLI{Path: exe, Prepare: func(cmd *exec.Cmd) {
		hideWindow(cmd)
		cmd.Env = append(os.Environ(), "USB_BACKUP_SCREENSHOT_CLI=1")
	}}
	// USB_BACKUP_SCREENSHOT_THEME=dark makes the dark pictures, named
	// <name>-dark.png; they are not part of the manual.
	suffix := ""
	if os.Getenv("USB_BACKUP_SCREENSHOT_THEME") == "dark" {
		dark := theme.Dark()
		forcedPalette = &dark
		suffix = "-dark"
	} else {
		light := theme.Light()
		forcedPalette = &light
	}
	m := newMainWindowControls(cli, msg.Printer{Lang: msg.EN}, Options{}, TraySettings{}, false)
	m.screenshots = true
	s := &shooter{dir: dir, m: m, suffix: suffix}
	s.note("start")
	go s.watchdog()
	modalHook = s.modal
	m.wnd.On().WmCreate(func(_ ui.WmCreate) int {
		setWindowIcon(uintptr(m.wnd.Hwnd()))
		_ = m.wnd.Hwnd().SetTimer(timerShot, 500)
		return 0
	})
	m.wnd.On().WmTimer(timerShot, s.tick)
	m.wnd.RunAsMain()
	if s.failed != nil {
		fmt.Fprintln(os.Stderr, "screenshots:", s.failed)
		return 1
	}
	return 0
}

func (s *shooter) tick() {
	h := s.m.wnd.Hwnd()
	if s.capture {
		s.save(h, Screens[s.i].Name)
		s.capture = false
		s.i++
		return
	}
	if s.i >= len(Screens) || s.failed != nil {
		_ = h.KillTimer(timerShot)
		_ = h.DestroyWindow()
		return
	}
	sc := Screens[s.i]
	s.note("screen " + sc.Name)
	if len(sc.Lines) > 0 {
		model := NewModel(msg.EN, func() time.Time { return screenTime })
		model.SetStatus(ScreenStatus())
		var v View
		for _, l := range sc.Lines {
			var e Event
			if err := json.Unmarshal([]byte(l), &e); err != nil {
				s.failed = fmt.Errorf("%s: %w", sc.Name, err)
				return
			}
			v = model.Apply(e)
		}
		if sc.Update {
			s.m.updateRes = ScreenUpdate()
		} else {
			s.m.updateRes = update.Result{}
		}
		s.m.render(v)
		if sc.Update {
			// OfferUpdate refuses in screenshot mode; this screen shows the
			// banner on purpose.
			s.m.layoutBannerForced()
		}
		s.capture = true // drawn by the next tick
		return
	}
	_ = h.KillTimer(timerShot)
	s.name = sc.Name
	o := &operator{main: s.m, session: NewSession(secmem.From([]byte("screenshot")), time.Hour, time.Now)}
	switch sc.Window {
	case "settings":
		o.settings()
	case "general":
		o.settingsAt(PageGeneral)
	case "disks":
		o.settingsAt(PageDisks)
	case "keys":
		o.settingsAt(PageKeys)
	case "restore":
		o.settingsAt(PageRestore)
	case "updates":
		o.settingsAt(PageUpdates)
	default:
		var step int
		if n, _ := fmt.Sscanf(sc.Window, "setup-%d", &step); n == 1 && step >= 1 && step <= WizardSteps {
			runWizard(o, WizardStep(step-1))
		} else {
			s.failed = fmt.Errorf("%s: unknown window %q", sc.Name, sc.Window)
		}
	}
	o.session.End()
	s.note("closed " + sc.Name)
	s.i++
	_ = h.SetTimer(timerShot, 300)
}

// layoutBannerForced shows the banner for the current result in screenshot
// mode (the status-update screenshot), where OfferUpdate would refuse.
func (m *mainWindow) layoutBannerForced() {
	saved := m.screenshots
	m.screenshots = false
	m.updateDismissed = false
	m.layoutBanner()
	m.screenshots = saved
}

// modal captures a settings window once it is shown and filled, then
// closes it.
func (s *shooter) modal(m *ui.Modal, _ string) {
	name := s.name
	s.name = "" // windows that open from this one are not captured
	if name == "" {
		return
	}
	m.On().WmShowWindow(func(p ui.WmShowWindow) {
		if p.IsBeingShown() {
			s.note("shown " + name)
			_ = m.Hwnd().SetTimer(timerShot, 1500) // after the lists were filled
		}
	})
	m.On().WmTimer(timerShot, func() {
		_ = m.Hwnd().KillTimer(timerShot)
		s.save(m.Hwnd(), name)
		closeModal(m)
	})
}

func (s *shooter) save(h win.HWND, name string) {
	img, err := capture(h)
	if err == nil {
		var f *os.File
		f, err = os.Create(filepath.Join(s.dir, name+s.suffix+".png"))
		if err == nil {
			err = errors.Join(png.Encode(f, img), f.Close())
		}
	}
	if err != nil && s.failed == nil {
		s.failed = fmt.Errorf("%s: %w", name, err)
	}
	s.note("saved " + name + s.suffix)
}

var (
	user32Shot             = syscall.NewLazyDLL("user32.dll")
	gdi32Shot              = syscall.NewLazyDLL("gdi32.dll")
	procPrintWindow        = user32Shot.NewProc("PrintWindow")
	procGetWindowDC        = user32Shot.NewProc("GetWindowDC")
	procReleaseDC          = user32Shot.NewProc("ReleaseDC")
	procCreateCompatibleDC = gdi32Shot.NewProc("CreateCompatibleDC")
	procCreateCompatBitmap = gdi32Shot.NewProc("CreateCompatibleBitmap")
	procSelectObject       = gdi32Shot.NewProc("SelectObject")
	procGetDIBits          = gdi32Shot.NewProc("GetDIBits")
	procDeleteObject       = gdi32Shot.NewProc("DeleteObject")
	procDeleteDC           = gdi32Shot.NewProc("DeleteDC")
)

// bitmapInfoHeader is BITMAPINFOHEADER.
type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// capture draws the window, frame included, into an image (PrintWindow with
// PW_RENDERFULLCONTENT, so it works when the window is covered).
func capture(h win.HWND) (*image.RGBA, error) {
	rc, err := h.GetWindowRect()
	if err != nil {
		return nil, err
	}
	w, ht := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	if w <= 0 || ht <= 0 {
		return nil, errors.New("window has no size")
	}
	wdc, _, _ := procGetWindowDC.Call(uintptr(h))
	if wdc == 0 {
		return nil, errors.New("GetWindowDC failed")
	}
	defer procReleaseDC.Call(uintptr(h), wdc) //nolint:errcheck // cleanup
	mdc, _, _ := procCreateCompatibleDC.Call(wdc)
	if mdc == 0 {
		return nil, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(mdc) //nolint:errcheck // cleanup
	bmp, _, _ := procCreateCompatBitmap.Call(wdc, uintptr(w), uintptr(ht))
	if bmp == 0 {
		return nil, errors.New("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bmp) //nolint:errcheck // cleanup
	old, _, _ := procSelectObject.Call(mdc, bmp)
	const pwRenderFullContent = 2
	ok, _, _ := procPrintWindow.Call(uintptr(h), mdc, pwRenderFullContent)
	_, _, _ = procSelectObject.Call(mdc, old)
	if ok == 0 {
		return nil, errors.New("PrintWindow failed")
	}
	hdr := bitmapInfoHeader{Width: int32(w), Height: -int32(ht), Planes: 1, BitCount: 32} //nolint:gosec // window sizes are small
	hdr.Size = uint32(unsafe.Sizeof(hdr))
	buf := make([]byte, w*ht*4)
	lines, _, _ := procGetDIBits.Call(wdc, bmp, 0, uintptr(ht), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hdr)), 0) //nolint:gosec // Win32 call
	if int(lines) != ht {
		return nil, errors.New("GetDIBits failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	for i := 0; i < w*ht; i++ { // BGRA to RGBA, opaque
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = buf[i*4+2], buf[i*4+1], buf[i*4], 255
	}
	return img, nil
}
