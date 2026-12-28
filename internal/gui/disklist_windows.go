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
	"time"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"

	"github.com/macsnoeren/backup-usb/internal/app"
)

const timerDisks = 12

// diskList is the list of connected disks with the name for a new one, in
// the first-time setup and on the Disks page. It follows the disks that are
// plugged in and removed while it shows.
type diskList struct {
	o         *operator
	list      *ui.ListView
	name      *ui.Edit
	shown     func(app.DisksReport) // optional: more to show from the same answer
	rep       app.DisksReport
	suggested string
	asked     int // the last question; the answer to an older one is dropped
	event     int // the last disk that came or went
}

// lookAgain: reading a disk can take a while after it was plugged in, and
// until then it is left out of the answer. The waits between the looks, the
// first one right after the drive letter settled.
var lookAgain = []time.Duration{0, 2 * time.Second, 4 * time.Second, 8 * time.Second}

// fill reads the disks now and suggests a name for the next one. Without an
// answer the disks on screen stay.
func (d *diskList) fill() {
	d.asked++
	rep, ok := ParseDisks(d.o.plain("disks"))
	if !ok {
		rep = d.rep
	}
	d.show(rep, false)
}

// show puts an answer on screen; keep leaves what the operator chose and
// typed.
func (d *diskList) show(rep app.DisksReport, keep bool) {
	sel, typed := -1, d.suggested
	if keep {
		sel, typed = SelectionAfter(d.rep.Connected, rep.Connected, d.selected()), d.name.Text()
	}
	next := NextDiskName(rep.Registered)
	if name := DiskNameAfter(typed, d.suggested, next); name != d.name.Text() {
		d.name.SetText(name)
	}
	d.rep, d.suggested = rep, next
	d.list.DeleteAllItems()
	for i, row := range DiskRows(rep.Connected) {
		if item := d.list.AddItem(row...); i == sel {
			item.Select(true)
		}
	}
	if d.shown != nil {
		d.shown(rep)
	}
}

// selected is the chosen row, or -1.
func (d *diskList) selected() int {
	if items := d.list.SelectedItems(); len(items) == 1 {
		return items[0].Index()
	}
	return -1
}

// register registers the chosen disk under the name. It looks first whether
// that disk is still there: enroll takes the drive letter, and another disk
// can have it by now.
func (d *diskList) register(parent ui.Parent) {
	o, sel := d.o, d.selected()
	if sel < 0 || sel >= len(d.rep.Connected) {
		return
	}
	d.asked++
	ev := o.plain("disks")
	if !o.report(parent, ev, "") {
		return
	}
	if rep, ok := ParseDisks(ev); !ok {
		sel = -1
	} else if !SameDisks(d.rep, rep) {
		d.show(rep, true) // also a new name, when the suggested one is taken by now
		sel = d.selected()
	}
	if sel < 0 {
		toast(parent, o.t("gui.title"), o.t("gui.diskChanged"), ToastWarning)
		return
	}
	if o.report(parent, o.call("enroll", d.rep.Connected[sel].Mount, "--name", d.name.Text(), "--force"), o.t("gui.saved")) {
		d.fill()
	}
}

// follow reads the disks again when one is plugged in or removed, once its
// drive letter settled. Windows tells only top-level windows, so wnd is the
// window and not the page in it. active reports whether the list is in use.
func (d *diskList) follow(wnd *ui.Modal, active func() bool) {
	wnd.On().WmDeviceChange(func(p ui.WmDeviceChange) co.BROADCAST_QUERY {
		if ev := p.Event(); ev == co.DBT_DEVICEARRIVAL || ev == co.DBT_DEVICEREMOVECOMPLETE {
			_ = wnd.Hwnd().SetTimer(timerDisks, deviceSettleMs)
		}
		return co.BROADCAST_QUERY_OK
	})
	wnd.On().WmTimer(timerDisks, func() {
		_ = wnd.Hwnd().KillTimer(timerDisks)
		d.event++
		go d.look(wnd, active, d.event)
	})
}

// look reads the disks in the background, a few times: a slow disk does not
// hold up the window. It ends when the window closes or another disk comes
// or goes. That is not the operator at work, so the session is not touched.
func (d *diskList) look(wnd *ui.Modal, active func() bool, event int) {
	main := d.o.main
	for _, wait := range lookAgain {
		time.Sleep(wait)
		stop, ask, asked := true, false, 0
		main.wnd.UiThread(func() {
			if stop = wnd.Hwnd() == 0 || event != d.event; stop {
				return
			}
			if ask = active(); ask {
				d.asked++
				asked = d.asked
			}
		})
		if stop {
			return
		}
		if !ask {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), disksTimeout)
		rep, ok := ParseDisks(main.cli.Call(ctx, nil, "disks"))
		cancel()
		main.wnd.UiThread(func() {
			if ok && asked == d.asked && wnd.Hwnd() != 0 && !SameDisks(d.rep, rep) {
				d.show(rep, true)
			}
		})
	}
}
