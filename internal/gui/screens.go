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
	"strings"
	"time"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/disk"
	"github.com/macsnoeren/backup-usb/internal/update"
	"github.com/macsnoeren/backup-usb/internal/volume"
)

// Screen is one screenshot for the manual (docs/manual/img/<Name>.png),
// made by the screenshot mode of a test build (build tag "fakes").
type Screen struct {
	Name string
	// Lines are the CLI events the status screen plays; empty for a
	// settings window.
	Lines []string
	// Window is the settings window to show: settings, general, disks,
	// keys, restore or updates; setup-1 to setup-5 are the steps of the
	// first-time setup.
	Window string
	// Update shows the update banner under the status screen.
	Update bool
}

// screenTime is the clock of every screenshot.
var screenTime = time.Date(2026, 11, 18, 10, 12, 0, 0, time.Local)

func reportLine(code int, r app.RunReport) string {
	data, _ := json.Marshal(r) // a fixed report always encodes
	b, _ := json.Marshal(map[string]any{"event": "result", "code": code, "report": json.RawMessage(data)})
	return string(b)
}

// Screens are all screenshots, in the order of the manual.
var Screens = []Screen{
	{Name: "status-insert", Lines: []string{`{"event":"error","code":2,"key":"err.noDisk","args":["BACKUP1"]}`}},
	{Name: "status-busy", Lines: []string{`{"event":"state","state":"backup","tag":"Accounts","index":2,"count":3}`, `{"event":"progress","tag":"Accounts","pct":42}`}},
	{Name: "status-copying", Lines: []string{`{"event":"state","state":"copying","disk":"BACKUP1","index":1,"count":1}`, `{"event":"progress","pct":64}`}},
	{Name: "status-done", Lines: []string{reportLine(0, app.RunReport{Status: app.StatusOK, Disk: "BACKUP1", Next: []string{"BACKUP2"}})}},
	{Name: "status-warning", Lines: []string{reportLine(1, app.RunReport{Status: app.StatusWarning, Disk: "BACKUP1", Sources: []app.SourceReport{{Tag: "Data", SkippedCount: 3}}})}},
	{Name: "status-failed", Lines: []string{`{"event":"error","code":10,"key":"err.space","message":"Not enough space on BACKUP1: 12.0 GiB needed, 3.1 GiB free."}`}},
	{Name: "status-update", Lines: []string{reportLine(0, app.RunReport{Status: app.StatusOK, Disk: "BACKUP1", Next: []string{"BACKUP2"}})}, Update: true},
	{Name: "settings", Window: "settings"},
	{Name: "settings-general", Window: "general"},
	{Name: "settings-disks", Window: "disks"},
	{Name: "settings-restore", Window: "restore"},
	{Name: "settings-keys", Window: "keys"},
	{Name: "settings-updates", Window: "updates"},
	{Name: "setup-1", Window: "setup-1"},
	{Name: "setup-2", Window: "setup-2"},
	{Name: "setup-3", Window: "setup-3"},
	{Name: "setup-4", Window: "setup-4"},
	{Name: "setup-5", Window: "setup-5"},
}

// ScreenUpdate is the update the screenshots show.
func ScreenUpdate() update.Result {
	return update.Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, URL: "https://github.com/macsnoeren/backup-usb/releases/tag/v0.4.0", Setup: true, Checked: screenTime.Add(-2 * time.Hour), Source: update.SourceCache}
}

// ScreenStatus is the footer of the status screenshots.
func ScreenStatus() *app.StatusReport {
	last, lastCopy := screenTime.Add(-7*24*time.Hour), screenTime.Add(-7*24*time.Hour+5*time.Minute)
	return &app.StatusReport{
		Period: "2026-W47", Due: []string{"BACKUP1"}, Next: []string{"BACKUP2"}, Encrypted: true,
		Disks: []app.DiskStatus{{Name: "BACKUP1", Mount: `E:\`, Health: "Healthy", FreeBytes: 412 << 30, TotalBytes: 931 << 30, Folders: 12, LastBackup: &last, Due: true}},
		Copy:  &app.CopyStatus{Path: `D:\USB Backup copy`, Available: true, Folders: 24, LastCopy: &lastCopy, FreeBytes: 380 << 30},
	}
}

// FakeAnswer is the result line the screenshot mode's stand-in for the CLI
// prints for a command, so every window shows believable content. Commands
// it does not know get a plain empty result.
func FakeAnswer(args []string) string {
	cmd := ""
	for _, a := range args {
		if a == "--json-stream" || a == "--password-stdin" || a == "--json" {
			continue
		}
		if cmd != "" {
			cmd += " "
		}
		cmd += a
	}
	var report any
	switch cmd {
	case "config show":
		c := config.Defaults()
		c.Sources = []config.Source{{Tag: "Data", Path: `C:\Data`}, {Tag: "Accounts", Path: `C:\Users\anna\Documents\Accounts`, Exclude: []string{"*.bak"}}, {Tag: "Photos", Path: `C:\Users\anna\Pictures`}}
		c.CopyPath = `D:\USB Backup copy`
		report = c
	case "config show operatorTimeoutMinutes":
		report = 5
	case "config show language":
		report = "en"
	case "install --check":
		report = map[string]bool{"usb": true, "login": false}
	case "keys check":
		report = app.KeysState{State: app.KeysReady, Vault: `C:\Users\anna\AppData\Roaming\USB Backup\recovery.vault`, Writable: true}
	case "keys status":
		report = []map[string]any{{"id": "k1", "fingerprint": "age1-3f9c", "status": "active", "created": "2026-03-02", "pendingDisks": []string{}}}
	case "status":
		report = ScreenStatus()
	case "update check", "update check --auto":
		report = ScreenUpdate()
	case "disks":
		last := screenTime.Add(-7 * 24 * time.Hour)
		older := screenTime.Add(-14 * 24 * time.Hour)
		report = app.DisksReport{
			Registered: []app.RegisteredDisk{
				{Registration: disk.Registration{Name: "BACKUP1", Enrolled: "2026-03-02"}, Connected: true, Mount: `E:\`, LastBackup: &older, Due: true},
				{Registration: disk.Registration{Name: "BACKUP2", Enrolled: "2026-03-02"}, LastBackup: &last},
			},
			Connected: []app.ConnectedVolume{
				{Volume: volume.Volume{Mount: `E:\`, Label: "BACKUP1"}, State: "registered", Name: "BACKUP1"},
				{Volume: volume.Volume{Mount: `F:\`, Label: "STICK"}, State: "unknown"},
			},
		}
	case "list":
		report = app.ListResult{Periods: []app.ListPeriod{
			{Disk: "BACKUP1", Period: "2026-W45", Folder: "2026/45", Tags: []string{"Data", "Accounts", "Photos"}, Encrypted: true},
			{Disk: "BACKUP2", Period: "2026-W46", Folder: "2026/46", Tags: []string{"Data", "Accounts", "Photos"}, Encrypted: true},
			{Disk: "BACKUP1", Period: "2026-W47", Folder: "2026/47", Tags: []string{"Data", "Accounts", "Photos"}, Encrypted: true},
		}}
	case "config show updateCheck":
		report = true
	default:
		report = map[string]any{}
		if strings.HasPrefix(cmd, "list --week") {
			report = app.ListResult{Disk: "BACKUP1", Period: "2026-W47", Tag: "Data", FromIndex: true, Entries: []app.ListEntry{
				{Path: "Documents", Dir: true, Size: 734_003_200, Files: 1284, Modified: screenTime.Add(-9 * 24 * time.Hour)},
				{Path: "Pictures", Dir: true, Size: 9_878_424_780, Files: 3120, Modified: screenTime.Add(-30 * 24 * time.Hour)},
				{Path: "budget-2026.xlsx", Size: 48_213, Modified: screenTime.Add(-8 * 24 * time.Hour)},
				{Path: "letter-insurance.docx", Size: 21_904, Modified: screenTime.Add(-12 * 24 * time.Hour)},
				{Path: "notes.txt", Size: 1_302, Modified: screenTime.Add(-7 * 24 * time.Hour)},
			}}
		}
	}
	data, _ := json.Marshal(report) // fixed values always encode
	line, _ := json.Marshal(map[string]any{"event": "result", "code": 0, "report": json.RawMessage(data)})
	return string(line)
}
