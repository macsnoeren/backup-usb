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
	"reflect"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/volume"
)

func connected(mount, label, serial string) app.ConnectedVolume {
	return app.ConnectedVolume{State: app.DiskPlain, Volume: volume.Volume{Mount: mount, Label: label, VolumeSerial: serial, PartitionID: "p-" + serial}}
}

// A disk that is plugged in while the list shows is added, and what the
// operator chose stays chosen, but never for another disk that got the same
// drive letter.
func TestSelectionAfter(t *testing.T) {
	d, e, f := connected(`D:\`, "", "1"), connected(`E:\`, "USB", "2"), connected(`F:\`, "USB", "3")
	other, registered, fuller := connected(`E:\`, "USB", "9"), e, e
	registered.State, registered.Name = app.DiskRegistered, "BACKUP1"
	fuller.FreeBytes = 12
	noSerial := connected(`E:\`, "USB", "")
	list := func(v ...app.ConnectedVolume) []app.ConnectedVolume { return v }
	for _, tc := range []struct {
		name     string
		old, now []app.ConnectedVolume
		sel      int
		want     int
	}{
		{"nothing chosen", list(e), list(e, f), -1, -1},
		{"out of range", list(e), list(e), 1, -1},
		{"another disk came", list(e), list(d, e, f), 0, 1},
		{"another disk left", list(d, e), list(e), 1, 0},
		{"the chosen disk left", list(d, e), list(d), 1, -1},
		{"another disk on the same letter", list(e), list(other), 0, -1},
		{"the same disk on another letter", list(e), list(connected(`G:\`, "USB", "2")), 0, -1},
		{"registered meanwhile", list(e), list(registered), 0, -1},
		{"only the free space changed", list(e), list(fuller), 0, 0},
		{"no serial number, enroll refuses it", list(noSerial), list(noSerial), 0, 0},
		{"no serial number and then one", list(noSerial), list(e), 0, -1},
	} {
		if got := SelectionAfter(tc.old, tc.now, tc.sel); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestDiskNameAfter(t *testing.T) {
	for _, tc := range []struct{ typed, suggested, next, want string }{
		{"BACKUP1", "BACKUP1", "BACKUP2", "BACKUP2"}, // not touched: the new suggestion
		{"Office", "BACKUP1", "BACKUP2", "Office"},
		{"", "BACKUP1", "BACKUP1", ""}, // just emptied, to type another name
	} {
		if got := DiskNameAfter(tc.typed, tc.suggested, tc.next); got != tc.want {
			t.Errorf("%+v: %q", tc, got)
		}
	}
}

func TestParseDisks(t *testing.T) {
	rep, ok := ParseDisks(Event{Event: "result", Report: []byte(`{"registered":[],"connected":[{"mount":"E:\\","label":"USB","state":"plain"},{"mount":"F:\\","label":"","state":"registered","name":"BACKUP1"}]}`)})
	want := [][]string{{`E:\`, "USB", "plain"}, {`F:\`, "", "registered BACKUP1"}}
	if got := DiskRows(rep.Connected); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %q", ok, got)
	}
	// Without an answer the list on screen has to stay.
	for _, ev := range []Event{{Event: "error", Code: 11}, {Event: "result"}, {Event: "result", Report: []byte(`{"connected":`)}} {
		if _, ok := ParseDisks(ev); ok {
			t.Errorf("%+v taken as a list", ev)
		}
	}
}

// The list is only drawn again when there is something new to see.
func TestSameDisks(t *testing.T) {
	e, fuller, f := connected(`E:\`, "USB", "2"), connected(`E:\`, "USB", "2"), connected(`F:\`, "USB", "3")
	fuller.FreeBytes = 12
	report := func(name string, v ...app.ConnectedVolume) app.DisksReport {
		var r app.RegisteredDisk
		r.Name = name
		return app.DisksReport{Registered: []app.RegisteredDisk{r}, Connected: v}
	}
	was := report("BACKUP1", e)
	for _, tc := range []struct {
		name string
		now  app.DisksReport
		want bool
	}{
		{"the same", report("BACKUP1", e), true},
		{"free space", report("BACKUP1", fuller), true},
		{"one more", report("BACKUP1", e, f), false},
		{"another", report("BACKUP1", f), false},
		{"gone", report("BACKUP1"), false},
		{"another registration", report("BACKUP2", e), false},
	} {
		if got := SameDisks(was, tc.now); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	if fuller.FreeBytes != 12 || was.Connected[0] != e {
		t.Error("the reports were changed")
	}
}
