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
//go:build integration

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/week"
)

// Weeks around the clock of newWorld (ISO week 47 of 2026).
var (
	week43 = time.Date(2026, 10, 21, 10, 0, 0, 0, time.Local)
	week45 = time.Date(2026, 11, 4, 10, 0, 0, 0, time.Local)
	week47 = time.Date(2026, 11, 18, 10, 0, 0, 0, time.Local)
	week49 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	week51 = time.Date(2026, 12, 16, 10, 0, 0, 0, time.Local)
)

// copyWorld has keys, only BACKUP1 connected, any disk accepted, and a
// copy folder that is not set yet.
func copyWorld(t *testing.T) (*world, string) {
	w := newWorld(t)
	w.enrollUnsigned("BACKUP1", "BACKUP2")
	w.keysInit()
	w.unplug("BACKUP2")
	w.set("rotation", "any")
	return w, filepath.Join(t.TempDir(), "copies")
}

func (w *world) runAt(at time.Time, code int, args ...string) app.RunReport {
	w.t.Helper()
	w.clock.Set(at)
	out, _ := w.mustRun(code, append([]string{"run", "--json"}, args...)...)
	var rep app.RunReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		w.t.Fatalf("%v: %s", err, out)
	}
	return rep
}

func TestCopyAfterBackup(t *testing.T) {
	w, copyDir := copyWorld(t)
	w.runAt(week43, 0)
	w.runAt(week45, 0)
	w.set("copyPath", copyDir)

	// First copy: the new folder, then the older ones of the disk.
	rep := w.runAt(week47, 0)
	if rep.Copy == nil || rep.Copy.Status != app.StatusOK || strings.Join(rep.Copy.Copied, " ") != "2026/47 2026/45 2026/43" {
		t.Fatalf("copy %+v", rep.Copy)
	}
	tree := testutil.Tree(t, copyDir)
	for _, f := range []string{"keys.json", "2026/47/Data.zip.age", "2026/47/Data.zip.age.sha256", "2026/47/Data.index.age", "2026/47/Books.zip.age", "2026/47/report.txt", "2026/43/Data.zip.age"} {
		if _, ok := tree[f]; !ok {
			t.Fatalf("%s missing in the copy: %v", f, keysOf(tree))
		}
	}
	for name, content := range tree {
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".zip") || strings.Contains(name, "disk-id") || strings.Contains(name, "last-backup") {
			t.Fatalf("%s in the copy", name)
		}
		for _, leak := range []string{"todo.txt", "buy milk", "PK\x03\x04"} {
			if strings.Contains(content, leak) {
				t.Fatalf("%q readable in %s", leak, name)
			}
		}
	}
	// Same files as on the disk.
	for _, f := range []string{"2026/47/Data.zip.age", "2026/43/Books.zip.age.sha256"} {
		a, _ := os.ReadFile(w.diskFile("BACKUP1", "Backup/"+f))
		if string(a) != tree[f] {
			t.Fatalf("%s differs from the disk", f)
		}
	}
	var st app.CopyState
	if err := json.Unmarshal([]byte(tree["keys.json"]), &st); err != nil || st.Kind != "copy" || st.Folders["2026/45"].Disk != "BACKUP1" || len(st.Folders["2026/45"].Keys) != 2 ||
		len(st.Patterns) != 1 || st.Patterns[0].Pattern != `{year}\{week}` {
		t.Fatalf("keys.json %+v %v", st, err)
	}
	if !strings.Contains(tree["2026/47/report.txt"], copyDir) {
		t.Fatalf("report.txt in the copy has no copy line:\n%s", tree["2026/47/report.txt"])
	}
	if runtime := os.Getenv("GOOS"); runtime != "windows" && !isWindows() {
		if fi, _ := os.Stat(filepath.Join(copyDir, "2026", "47", "Data.zip.age")); fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", fi.Mode())
		}
		if fi, _ := os.Stat(filepath.Join(copyDir, "2026")); fi.Mode().Perm() != 0o700 {
			t.Fatalf("folder mode %v", fi.Mode())
		}
	}

	// The next run copies only what is new.
	rep = w.runAt(week49, 0)
	if strings.Join(rep.Copy.Copied, " ") != "2026/49" {
		t.Fatalf("second copy %+v", rep.Copy)
	}

	// A .sha256 in the copy that differs from the disk: copied again.
	testutil.WriteFile(t, copyDir, "2026/45/Data.zip.age.sha256", strings.Repeat("0", 64)+"  Data.zip.age\n")
	w.clock.Set(week51)
	out, _ := w.mustRun(0, "run", "--dry-run")
	if !strings.Contains(out, "2026/51, 2026/45") {
		t.Fatalf("dry run:\n%s", out)
	}
	rep = w.runAt(week51, 0)
	if strings.Join(rep.Copy.Copied, " ") != "2026/51 2026/45" {
		t.Fatalf("re-copy %+v", rep.Copy)
	}
	if got, _ := os.ReadFile(filepath.Join(copyDir, "2026", "45", "Data.zip.age.sha256")); strings.HasPrefix(string(got), "0000") {
		t.Fatal("the .sha256 was not copied again")
	}

	// Rotation on a copy that only runs made: 6 folders, keep 2.
	w.set("copyKeep", 2)
	rep = w.runAt(week51.Add(14*24*time.Hour), 0)
	if strings.Join(rep.Copy.Removed, " ") != "2026/43 2026/45 2026/47 2026/49" {
		t.Fatalf("rotation: %+v", rep.Copy)
	}
	if exists(filepath.Join(copyDir, "2026", "43")) || !exists(filepath.Join(copyDir, "2026", "51", "Data.zip.age")) {
		t.Fatal("wrong folders left in the copy")
	}
}

func keysOf(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Problems with the copy never make the backup fail: exit code 1, the
// backup is on the disk, and nothing is written in the wrong place.
func TestCopyProblemsAreWarnings(t *testing.T) {
	tests := []struct {
		name  string
		setup func(w *world, dir string) string // returns copyPath
		space uint64
		key   string
		plain bool
	}{
		{"folder above missing", func(w *world, dir string) string { return filepath.Join(dir, "gone", "copies") }, 0, "err.copyMissing", false},
		{"other files", func(w *world, dir string) string {
			testutil.WriteFile(w.t, dir, "copies/holiday.jpg", "photo")
			return filepath.Join(dir, "copies")
		}, 0, "err.copyForeign", false},
		{"backup folder of a disk", func(w *world, dir string) string {
			testutil.WriteFile(w.t, dir, "copies/keys.json", `{"version":1,"patterns":[],"folders":{}}`)
			return filepath.Join(dir, "copies")
		}, 0, "err.copyForeign", false},
		{"too little space", func(w *world, dir string) string { return filepath.Join(dir, "copies") }, 50 << 20, "err.copySpace", false},
		{"on the backup disk", func(w *world, dir string) string { return filepath.Join(w.disks.Disk("BACKUP1").Mount, "copies") }, 0, "err.copyOnDisk", false},
		{"not encrypted", func(w *world, dir string) string { return filepath.Join(dir, "copies") }, 0, "msg.copyNotEncrypted", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var w *world
			if tt.plain {
				w = newWorld(t)
				w.enrollUnsigned("BACKUP1", "BACKUP2")
			} else {
				w, _ = copyWorld(t)
			}
			dir := t.TempDir()
			copyDir := tt.setup(w, dir)
			w.set("copyPath", copyDir)
			before := testutil.Tree(t, dir)
			env := w.env()
			if tt.space > 0 {
				env.CopySpace = func(string) (uint64, uint64, error) { return tt.space, 1 << 40, nil }
			}
			code, out, errOut := run(t, env, "run", "--json")
			if code != 1 {
				t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
			}
			var rep app.RunReport
			if err := json.Unmarshal([]byte(out), &rep); err != nil {
				t.Fatal(err)
			}
			if rep.Copy == nil || rep.Copy.Key != tt.key || rep.Copy.Status == app.StatusOK || len(rep.Copy.Copied) != 0 {
				t.Fatalf("copy %+v", rep.Copy)
			}
			archive := "Backup/2026/47/Data.zip.age"
			if tt.plain {
				archive = "Backup/2026/47/Data.zip"
			}
			if !exists(w.diskFile("BACKUP1", archive)) {
				t.Fatal("the backup on the disk is missing")
			}
			if after := testutil.Tree(t, dir); len(after) != len(before) {
				t.Fatalf("files written next to the copy: %v", keysOf(after))
			}
			if tt.key == "err.copyOnDisk" && exists(copyDir) {
				t.Fatal("copy made on the backup disk")
			}
		})
	}
}

// --json-stream shows the copy as its own state, before the end.
func TestCopyStream(t *testing.T) {
	w, copyDir := copyWorld(t)
	w.set("copyPath", copyDir)
	code, out, _ := w.run("run", "--json-stream")
	if code != 0 {
		t.Fatal(code, out)
	}
	var states []string
	var result map[string]any
	for _, l := range streamLines(t, out) {
		if l["event"] == "state" {
			states = append(states, l["state"].(string))
		}
		if l["event"] == "result" {
			result = l
		}
	}
	got := strings.Join(states, " ")
	if !strings.Contains(got, "verifying copying done") {
		t.Fatalf("states: %s", got)
	}
	rep, _ := result["report"].(map[string]any)
	if c, _ := rep["copy"].(map[string]any); c == nil || c["status"] != "ok" {
		t.Fatalf("result: %v", result)
	}
}

// The copy keeps copyKeep folders: the oldest go, but only folders that
// the copy itself made (in its keys.json) and that match a pattern.
func TestCopyRotation(t *testing.T) {
	w, copyDir := copyWorld(t)
	w.set("copyPath", copyDir)
	w.set("copyKeep", 50)
	// 52 older folders in the copy, as earlier runs made them, and one
	// that is not in keys.json.
	st := app.CopyState{Version: 1, Kind: "copy", Patterns: []app.PatternRecord{{Pattern: `{year}\{week}`, Schedule: week.ISOWeek}}, Folders: map[string]app.CopyFolder{}}
	pat, _ := week.ParsePattern(`{year}\{week}`, week.ISOWeek)
	per := week.For(week47, week.ISOWeek)
	var rels []string
	for i := 0; i < 53; i++ {
		per = week.For(per.Start.Add(-time.Hour), week.ISOWeek)
		rel := pat.Folder(per)
		testutil.WriteFile(t, copyDir, rel+"/Data.zip.age", "old")
		if i < 52 {
			st.Folders[rel] = app.CopyFolder{Disk: "BACKUP2", Time: per.Start.Add(time.Hour)}
		}
		rels = append(rels, rel)
	}
	data, _ := json.Marshal(st)
	testutil.WriteFile(t, copyDir, "keys.json", string(data))
	testutil.WriteFile(t, copyDir, "notes/2026/47.txt", "mine")
	// A failed copy rotates nothing.
	env := w.env()
	env.CopySpace = func(string) (uint64, uint64, error) { return 1 << 20, 1 << 40, nil }
	w.clock.Set(week47)
	if code, out, _ := run(t, env, "run", "--json"); code != 1 || !strings.Contains(out, "err.copySpace") {
		t.Fatalf("exit %d %s", code, out)
	}
	for _, r := range rels {
		if !exists(filepath.Join(copyDir, filepath.FromSlash(r))) {
			t.Fatalf("%s removed after a failed copy", r)
		}
	}
	// The dry run says what goes.
	out, _ := w.mustRun(0, "run", "--dry-run", "--force")
	if !strings.Contains(out, "Would remove from the copy: "+rels[51]+", "+rels[50]+", "+rels[49]+".") {
		t.Fatalf("dry run:\n%s", out)
	}
	// 52 + the new one = 53: the three oldest recorded folders go; the one
	// that is not in keys.json stays.
	rep := w.runAt(week47, 0, "--force")
	if len(rep.Copy.Removed) != 3 {
		t.Fatalf("removed %v", rep.Copy.Removed)
	}
	for i, r := range rels {
		gone := !exists(filepath.Join(copyDir, filepath.FromSlash(r)))
		if gone != (i >= 49 && i < 52) {
			t.Fatalf("%s (%d): gone=%v", r, i, gone)
		}
	}
	if !exists(filepath.Join(copyDir, "notes", "2026", "47.txt")) {
		t.Fatal("a file of someone else was removed")
	}
	var after app.CopyState
	data, _ = os.ReadFile(filepath.Join(copyDir, "keys.json"))
	if err := json.Unmarshal(data, &after); err != nil || len(after.Folders) != 50 {
		t.Fatalf("keys.json has %d folders: %v", len(after.Folders), err)
	}
	// copyKeepMinDays protects young folders; 0 keeps everything.
	w.set("copyKeep", 0)
	rep = w.runAt(week49, 0)
	if len(rep.Copy.Removed) != 0 {
		t.Fatalf("copyKeep 0 removed %v", rep.Copy.Removed)
	}
	w.set("copyKeep", 2)
	w.set("copyKeepMinDays", 400)
	rep = w.runAt(week51, 0)
	if len(rep.Copy.Removed) != 0 {
		t.Fatalf("copyKeepMinDays removed %v", rep.Copy.Removed)
	}
	w.set("copyKeepMinDays", 0)
	rep = w.runAt(week51.Add(14*24*time.Hour), 0)
	data, _ = os.ReadFile(filepath.Join(copyDir, "keys.json"))
	after = app.CopyState{}
	if err := json.Unmarshal(data, &after); err != nil || len(after.Folders) != 2 || len(rep.Copy.Removed) != 51 {
		t.Fatalf("copyKeep 2: %d left, %d removed, %v", len(after.Folders), len(rep.Copy.Removed), err)
	}
}
