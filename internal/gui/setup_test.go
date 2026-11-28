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
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/vault"
	"github.com/macsnoeren/backup-usb/internal/week"
)

func TestGearAction(t *testing.T) {
	for _, tc := range []struct {
		st   app.KeysState
		want GearAction
	}{
		{app.KeysState{State: app.KeysNone, Writable: true}, GearSetup},
		{app.KeysState{State: app.KeysNone}, GearNeedAdmin},
		{app.KeysState{State: app.KeysReady}, GearLogin},
		{app.KeysState{State: app.KeysReady, Writable: true}, GearLogin},
		{app.KeysState{State: app.KeysIncomplete, Writable: true}, GearLoginIncomplete},
		// Keys exist: never offer to make new ones.
		{app.KeysState{State: app.KeysNoVault, Writable: true}, GearNoVault},
		{app.KeysState{State: "something new", Writable: true}, GearLogin},
	} {
		if got := ActionFor(tc.st); got != tc.want {
			t.Errorf("%+v: %v, want %v", tc.st, got, tc.want)
		}
	}
}

func TestKeysStateCall(t *testing.T) {
	c := fakeCLI(t, "stream", `FAKE_LINES={"event":"result","code":0,"report":{"state":"none","vault":"v","writable":true}}`)
	st, err := c.KeysState(context.Background())
	if err != nil || st.State != app.KeysNone || !st.Writable || st.Vault != "v" {
		t.Fatalf("%+v %v", st, err)
	}
	c = fakeCLI(t, "stream", `FAKE_LINES={"event":"error","code":7,"message":"settings changed"}`)
	if _, err := c.KeysState(context.Background()); err == nil || err.Error() != "settings changed" {
		t.Fatalf("err = %v", err)
	}
	c = fakeCLI(t, "stream", `FAKE_LINES={"event":"result","code":0,"output":"nonsense"}`)
	if _, err := c.KeysState(context.Background()); err == nil {
		t.Fatal("nonsense accepted as a key state")
	}
}

// The break-glass file is never an existing file: it could be the only
// copy of the current break-glass key.
func TestIsNewFile(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.txt")
	if err := os.WriteFile(old, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if IsNewFile(old) || !IsNewFile(filepath.Join(dir, "new.txt")) {
		t.Fatal("IsNewFile")
	}
}

// TestRealCLI drives the real usb-backup-cli like the window does on a
// fresh installation, so the two cannot disagree about the format.
func TestRealCLI(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("would use the settings folder of the machine")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_RUNTIME_DIR", home)
	ctx := context.Background()
	c := fakeCLI(t, "real")

	st, err := c.KeysState(ctx)
	if err != nil || ActionFor(st) != GearSetup {
		t.Fatalf("fresh installation: %+v %v", st, err)
	}
	pw := []byte("correct horse battery")
	bg := filepath.Join(home, "breakglass.txt")
	if ev := c.Call(ctx, [][]byte{pw, pw}, "keys", "init", "--breakglass-out", bg); ev.Event != "result" {
		t.Fatalf("keys init: %+v", ev)
	}
	if st, err = c.KeysState(ctx); err != nil || ActionFor(st) != GearLogin {
		t.Fatalf("after setup: %+v %v", st, err)
	}
	if ev := c.Call(ctx, [][]byte{[]byte("wrong password!")}, "keys", "status"); ev.Event != "error" || ev.Key != "err.vaultPassword" {
		t.Fatalf("wrong password: %+v", ev)
	}
	src := filepath.Join(home, "Documents")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"keys", "status"},
		{"config", "add-source", "--tag", "Data", "--path", src},
		{"config", "set", "operatorTimeoutMinutes", "7"},
		{"config", "set", "language", "nl"},
	} {
		if ev := c.Call(ctx, [][]byte{pw}, args...); ev.Event != "result" {
			t.Fatalf("%v: %+v", args, ev)
		}
	}
	cfg, err := c.Config(ctx)
	if err != nil || len(cfg.Sources) != 1 || cfg.Sources[0].Tag != "Data" {
		t.Fatalf("settings: %+v %v", cfg, err)
	}
	if d := c.OperatorTimeout(ctx); d != 7*time.Minute {
		t.Fatalf("timeout %v", d)
	}
	if l := c.Language(ctx); l != "nl" {
		t.Fatalf("language %q", l)
	}
	if ev := c.Call(ctx, nil, "install", "--check", "--json"); ev.Event != "result" || !strings.Contains(ev.Text(), `"usb"`) {
		t.Fatalf("install --check: %+v", ev)
	}
	ev := c.Call(ctx, [][]byte{pw}, "keys", "rotate")
	if ev.Event != "result" || ev.Text() == "" {
		t.Fatalf("keys rotate: %+v", ev)
	}
}

func TestAboutText(t *testing.T) {
	a := AboutInfo{Version: "1.2.3", Go: "go1.99", Platform: "windows/amd64", Folder: `C:\ProgramData\USB Backup`}
	for _, tc := range []struct {
		state string
		err   error
		en    string
		nl    string
	}{
		{app.KeysNone, nil, "Keys: not set up yet", "Sleutels: nog niet ingesteld"},
		{app.KeysReady, nil, "Keys: set up\n", "Sleutels: ingesteld\n"},
		{app.KeysNoVault, nil, "this user has no vault", "geen vault"},
		{app.KeysIncomplete, nil, "Keys: incomplete", "Sleutels: onvolledig"},
		{"", errors.New("settings changed"), "Keys: settings changed", "Sleutels: settings changed"},
	} {
		a.Keys.State, a.KeysErr = tc.state, tc.err
		en, nl := AboutText(msg.Printer{Lang: msg.EN}, a), AboutText(msg.Printer{Lang: msg.NL}, a)
		if !strings.Contains(en, tc.en) || !strings.Contains(nl, tc.nl) {
			t.Errorf("%q:\n%s\n%s", tc.state, en, nl)
		}
		for _, want := range []string{"USB Backup 1.2.3", "go1.99", "windows/amd64", a.Folder, "Maurice Snoeren", "GPLv3+", "THIRD-PARTY-NOTICES.txt", homepage} {
			if !strings.Contains(en, want) || !strings.Contains(nl, want) {
				t.Errorf("no %q in the About box", want)
			}
		}
	}
}

// Cancelling the folder picker must not restore anything, anywhere.
func TestRestoreToCancelled(t *testing.T) {
	if dest, ok := RestoreTo(""); ok || dest != nil {
		t.Fatalf("%v %v", dest, ok)
	}
	if dest, ok := RestoreTo(`C:\Temp`); !ok || len(dest) != 2 || dest[0] != "--to" || dest[1] != `C:\Temp` {
		t.Fatalf("%v %v", dest, ok)
	}
}

func TestStartsOnInsert(t *testing.T) {
	for line, want := range map[string]bool{
		`{"event":"result","code":0,"report":{"usb":true}}`:  true,
		`{"event":"result","code":0,"report":{"usb":false}}`: false,
		`{"event":"error","code":11,"message":"x"}`:          false,
	} {
		if got := fakeCLI(t, "stream", "FAKE_LINES="+line).StartsOnInsert(context.Background()); got != want {
			t.Errorf("%s: %v", line, got)
		}
	}
}

func TestNextDiskName(t *testing.T) {
	disk := func(names ...string) (out []app.RegisteredDisk) {
		for _, n := range names {
			var d app.RegisteredDisk
			d.Name = n
			out = append(out, d)
		}
		return out
	}
	for _, tc := range []struct {
		have []string
		want string
	}{
		{nil, "BACKUP1"},
		{[]string{"BACKUP1", "backup2", "BACKUP4"}, "BACKUP3"},
		{[]string{"BACKUP1", "BACKUP2", "BACKUP3"}, "BACKUP4"},
		{[]string{"Office"}, "BACKUP1"},
	} {
		if got := NextDiskName(disk(tc.have...)); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.have, got, tc.want)
		}
	}
}

func TestDiskLastBackup(t *testing.T) {
	p := msg.Printer{Lang: msg.EN}
	last := time.Date(2026, 11, 18, 9, 5, 0, 0, time.Local)
	if got := DiskLastBackup(p, app.RegisteredDisk{Due: true}); got != "never, its turn now" {
		t.Error(got)
	}
	if got := DiskLastBackup(p, app.RegisteredDisk{LastBackup: &last}); got != "2026-11-18 09:05" {
		t.Error(got)
	}
}

// Every frequency has a text in the settings window.
func TestScheduleTexts(t *testing.T) {
	for _, s := range week.Schedules() {
		if !msg.Has("gui.schedule." + string(s)) {
			t.Errorf("no text for %s", s)
		}
	}
}

func TestNeedsAdmin(t *testing.T) {
	for _, tc := range []struct {
		st   app.KeysState
		want bool
	}{
		{app.KeysState{State: app.KeysReady}, true},
		{app.KeysState{State: app.KeysIncomplete}, true},
		{app.KeysState{State: app.KeysNone}, true},
		{app.KeysState{State: app.KeysNoVault}, false}, // another account's vault: rights do not help
		{app.KeysState{State: app.KeysReady, Writable: true}, false},
		{app.KeysState{State: app.KeysNone, Writable: true}, false},
	} {
		if got := NeedsAdmin(tc.st); got != tc.want {
			t.Errorf("%+v: %v", tc.st, got)
		}
	}
}

func TestScheduleArgs(t *testing.T) {
	all := week.Schedules()
	for _, tc := range []struct {
		name    string
		i       int
		current week.Schedule
		want    []string
	}{
		{"change", indexOf(all, week.Month), week.ISOWeek, []string{"config", "set", "schedule", string(week.Month)}},
		{"same as now", indexOf(all, week.ISOWeek), week.ISOWeek, nil},
		{"nothing selected", -1, week.ISOWeek, nil},
		{"out of range", len(all), week.ISOWeek, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ScheduleArgs(tc.i, tc.current)
			if strings.Join(got, " ") != strings.Join(tc.want, " ") || (got == nil) != (tc.want == nil) {
				t.Fatalf("ScheduleArgs(%d, %s) = %q, want %q", tc.i, tc.current, got, tc.want)
			}
		})
	}
}

func indexOf(list []week.Schedule, s week.Schedule) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func TestCopyArgs(t *testing.T) {
	if got := strings.Join(CopyPathArgs(`D:\USB Backup copy`), "|"); got != `config|set|copyPath|D:\USB Backup copy` {
		t.Fatal(got)
	}
	if got := CopyPathArgs(""); len(got) != 4 || got[3] != "" {
		t.Fatalf("off: %q", got)
	}
	if SourceArgs(false) != nil || strings.Join(SourceArgs(true), " ") != "--from-copy" {
		t.Fatal("source args")
	}
}

func TestRewrapCalls(t *testing.T) {
	join := func(calls [][]string) string {
		var out []string
		for _, c := range calls {
			out = append(out, strings.Join(c, " "))
		}
		return strings.Join(out, "; ")
	}
	disk := "keys rewrap --keep-old --json"
	cp := "keys rewrap --from-copy --keep-old --json"
	for _, tc := range []struct {
		pending [][]string
		want    string
	}{
		{nil, disk},
		{[][]string{{"BACKUP1"}}, disk},
		{[][]string{{"copy"}}, cp},
		{[][]string{{"BACKUP1", "copy"}, {"BACKUP2"}}, cp + "; " + disk},
	} {
		var keys []vault.Key
		for _, p := range tc.pending {
			keys = append(keys, vault.Key{PendingDisks: p})
		}
		if got := join(RewrapCalls(keys)); got != tc.want {
			t.Errorf("%v: %s", tc.pending, got)
		}
	}
}
