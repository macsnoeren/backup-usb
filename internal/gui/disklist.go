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
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"github.com/macsnoeren/backup-usb/internal/app"
)

// ParseDisks reads the answer of the disks command; false when there is
// none, so a list on screen can stay as it is.
func ParseDisks(ev Event) (app.DisksReport, bool) {
	var rep app.DisksReport
	if ev.Event == "error" || len(ev.Report) == 0 || json.Unmarshal(ev.Report, &rep) != nil {
		return app.DisksReport{}, false
	}
	return rep, true
}

// DiskRows are the rows of the list to register a disk from: the drive,
// its label and what it is.
func DiskRows(vols []app.ConnectedVolume) [][]string {
	var rows [][]string
	for _, v := range vols {
		rows = append(rows, []string{v.Mount, v.Label, strings.TrimSpace(v.State + " " + v.Name)})
	}
	return rows
}

// SelectionAfter is the row to select in the new list when row sel was
// selected in the old one, or -1. Register works on the drive letter, so
// the choice only stays for the very same disk on the same letter: another
// disk that got the letter has to be chosen again.
func SelectionAfter(old, now []app.ConnectedVolume, sel int) int {
	if sel < 0 || sel >= len(old) {
		return -1
	}
	return slices.IndexFunc(now, func(v app.ConnectedVolume) bool { return sameVolume(old[sel], v) })
}

// sameVolume compares everything but the space on the disk. Two disks
// without serial numbers can look the same; enroll refuses those.
func sameVolume(a, b app.ConnectedVolume) bool {
	a.FreeBytes, b.FreeBytes = 0, 0
	return a == b
}

// SameDisks reports whether there is nothing new to show.
func SameDisks(a, b app.DisksReport) bool {
	return slices.EqualFunc(a.Connected, b.Connected, sameVolume) && reflect.DeepEqual(a.Registered, b.Registered)
}

// DiskNameAfter is the name to show when the suggestion changes: a name
// the operator typed stays.
func DiskNameAfter(typed, suggested, next string) string {
	if typed != suggested {
		return typed
	}
	return next
}
