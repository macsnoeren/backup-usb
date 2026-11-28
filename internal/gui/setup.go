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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/vault"
	"github.com/macsnoeren/backup-usb/internal/week"
)

// GearAction is what the gear button does.
type GearAction int

// Gear actions.
const (
	// GearLogin asks the vault password.
	GearLogin GearAction = iota
	// GearSetup starts the first-time setup: there are no keys at all, so
	// there is no password to ask.
	GearSetup
	// GearNeedAdmin explains that the first-time setup needs
	// administrator rights.
	GearNeedAdmin
	// GearLoginIncomplete warns that key files are missing, then asks the
	// vault password.
	GearLoginIncomplete
	// GearNoVault explains that keys exist but this user has no vault.
	GearNoVault
)

// ActionFor chooses the gear action. New keys are only offered when there
// are none; anything unexpected asks the password.
func ActionFor(st app.KeysState) GearAction {
	switch st.State {
	case app.KeysNone:
		if !st.Writable {
			return GearNeedAdmin
		}
		return GearSetup
	case app.KeysNoVault:
		return GearNoVault
	case app.KeysIncomplete:
		return GearLoginIncomplete
	default:
		return GearLogin
	}
}

// NeedsAdmin reports whether changing the settings needs administrator
// rights that this process does not have.
func NeedsAdmin(st app.KeysState) bool {
	return !st.Writable && ActionFor(st) != GearNoVault
}

// KeysState asks the CLI which key files exist (no password needed).
func (c CLI) KeysState(ctx context.Context) (app.KeysState, error) {
	ev := c.Call(ctx, nil, "keys", "check", "--json")
	if ev.Event != "result" {
		return app.KeysState{}, errors.New(ev.Message)
	}
	var st app.KeysState
	if err := json.Unmarshal([]byte(ev.Text()), &st); err != nil || st.State == "" {
		return app.KeysState{}, fmt.Errorf("unexpected answer from usb-backup-cli: %q", ev.Text())
	}
	return st, nil
}

// IsNewFile reports whether nothing exists at path. The break-glass key
// only goes to a new file: an existing one may be the only copy of the
// current key, so it is never removed or replaced.
func IsNewFile(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// Config reads the settings.
func (c CLI) Config(ctx context.Context) (*config.Config, error) {
	ev := c.Call(ctx, nil, "config", "show")
	if ev.Event != "result" {
		return nil, errors.New(ev.Message)
	}
	return config.Parse([]byte(ev.Text()))
}

// OperatorTimeout reads operatorTimeoutMinutes (5 minutes if unreadable).
func (c CLI) OperatorTimeout(ctx context.Context) time.Duration {
	if ev := c.Call(ctx, nil, "config", "show", "operatorTimeoutMinutes"); ev.Event == "result" {
		if n, err := strconv.Atoi(ev.Text()); err == nil && n > 0 {
			return time.Duration(n) * time.Minute
		}
	}
	return 5 * time.Minute
}

// Language reads the language setting.
func (c CLI) Language(ctx context.Context) msg.Lang {
	l := strings.Trim(c.Call(ctx, nil, "config", "show", "language").Text(), `"`)
	if l == "nl" || l == "en" {
		return msg.Lang(l)
	}
	return msg.Default
}

const homepage = "https://github.com/macsnoeren/backup-usb"

// AboutInfo is what the About box shows; nothing in it is secret.
type AboutInfo struct {
	Version, Go, Platform, Folder string
	Keys                          app.KeysState
	KeysErr                       error
}

// AboutText is the text of the About box.
func AboutText(p msg.Printer, a AboutInfo) string {
	keys := a.Keys.State
	switch {
	case a.KeysErr != nil:
		keys = a.KeysErr.Error()
	case keys == app.KeysNone, keys == app.KeysReady, keys == app.KeysNoVault, keys == app.KeysIncomplete:
		keys = p.T("gui.keys." + keys)
	}
	return p.T("gui.about", a.Version, a.Go, a.Platform, a.Folder, keys) + "\n\n" + p.T("license") + "\n\n" + p.T("gui.aboutMore", homepage)
}

// RestoreTo is the destination for restore; ok is false when no folder was
// chosen (the folder picker was cancelled): then nothing is restored.
func RestoreTo(dir string) (dest []string, ok bool) {
	if dir == "" {
		return nil, false
	}
	return []string{"--to", dir}, true
}

// StartsOnInsert asks whether a backup starts when a disk is plugged in.
func (c CLI) StartsOnInsert(ctx context.Context) bool { return c.starts(ctx).USB }

// StartsAtLogin asks whether the window starts when a user logs in.
func (c CLI) StartsAtLogin(ctx context.Context) bool { return c.starts(ctx).Login }

func (c CLI) starts(ctx context.Context) (r struct{ USB, Login bool }) {
	_ = json.Unmarshal([]byte(c.Call(ctx, nil, "install", "--check", "--json").Text()), &r) // unreadable: off
	return r
}

// DiskLastBackup describes the last backup on a registered disk and whether
// it is its turn.
func DiskLastBackup(p msg.Printer, r app.RegisteredDisk) string {
	last := p.T("status.never")
	if r.LastBackup != nil {
		last = r.LastBackup.Local().Format("2006-01-02 15:04")
	}
	if r.Due {
		last += ", " + p.T("gui.dueNow")
	}
	return last
}

// NextDiskName is the first free name BACKUP1, BACKUP2 and so on.
func NextDiskName(disks []app.RegisteredDisk) string {
	used := map[string]bool{}
	for _, d := range disks {
		used[strings.ToUpper(d.Name)] = true
	}
	for n := 1; ; n++ {
		if name := "BACKUP" + strconv.Itoa(n); !used[name] {
			return name
		}
	}
}

// ScheduleArgs returns the command that saves the frequency picked in the
// drop-down list (index i), or nil when nothing changes. The choice takes
// effect at once, like the check boxes: there is no second Save button.
func ScheduleArgs(i int, current week.Schedule) []string {
	all := week.Schedules()
	if i < 0 || i >= len(all) || all[i] == current {
		return nil
	}
	return []string{"config", "set", "schedule", string(all[i])}
}

// CopyPathArgs returns the command that sets the copy folder; an empty dir
// turns the copy off.
func CopyPathArgs(dir string) []string { return []string{"config", "set", "copyPath", dir} }

// SourceArgs returns the flag that makes list, restore and verify read the
// copy folder instead of the disks.
func SourceArgs(fromCopy bool) []string {
	if fromCopy {
		return []string{"--from-copy"}
	}
	return nil
}

// RewrapCalls returns the commands behind "Update disk now": the copy folder
// first when it still waits for a key change (it needs no disk), then the
// connected disk unless only the copy was waiting.
func RewrapCalls(keys []vault.Key) [][]string {
	copyWaits, diskWaits := false, false
	for _, k := range keys {
		for _, d := range k.PendingDisks {
			if strings.EqualFold(d, app.CopySourceName) {
				copyWaits = true
			} else {
				diskWaits = true
			}
		}
	}
	disk := []string{"keys", "rewrap", "--keep-old", "--json"}
	switch {
	case copyWaits && !diskWaits:
		return [][]string{{"keys", "rewrap", "--from-copy", "--keep-old", "--json"}}
	case copyWaits:
		return [][]string{{"keys", "rewrap", "--from-copy", "--keep-old", "--json"}, disk}
	}
	return [][]string{disk}
}
