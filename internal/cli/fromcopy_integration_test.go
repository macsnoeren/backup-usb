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

	"github.com/macsnoeren/backup-usb/internal/app"
)

// The disk is gone; the copy still gives the files back.
func TestRestoreFromCopy(t *testing.T) {
	w, copyDir := copyWorld(t)
	w.runAt(week45, 0)
	w.set("copyPath", copyDir)
	w.runAt(week47, 0)
	w.unplug("BACKUP1")

	// Without --from-copy there is nothing to read.
	if code, _, _ := w.run("list"); code != 2 {
		t.Fatalf("list without a disk: %d", code)
	}
	out, _ := w.mustRun(0, "list", "--from-copy", "--json")
	var res app.ListResult
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res.Periods) != 2 || res.Periods[1].Folder != "2026/47" || !res.Periods[1].Encrypted || res.Periods[1].Disk != "BACKUP1" {
		t.Fatalf("list: %s %v", out, err)
	}
	w.stdin = testPassword + "\n"
	out, _ = w.mustRun(0, "list", "--from-copy", "--tag", "Data", "--path", "notes", "--password-stdin", "--vault", w.vaultPath())
	if !strings.Contains(out, "notes/todo.txt") {
		t.Fatalf("files: %s", out)
	}

	to := t.TempDir()
	out, _ = w.mustRun(0, "restore", "--from-copy", "--tag", "Data", "--week", "2026-45", "--file", "notes/todo.txt", "--to", to, "--identity", w.bgKey)
	if got, err := os.ReadFile(filepath.Join(to, "notes", "todo.txt")); err != nil || string(got) != "buy milk" {
		t.Fatalf("restored %q %v\n%s", got, err, out)
	}

	out, _ = w.mustRun(0, "verify", "--from-copy", "--all", "--json")
	var vr app.VerifyReport
	if err := json.Unmarshal([]byte(out), &vr); err != nil || len(vr.Archives) != 4 || vr.Archives[0].Mode != "hash" || len(vr.Disks) != 1 {
		t.Fatalf("verify: %s %v", out, err)
	}
	w.mustRun(0, "verify", "--from-copy", "--identity", w.bgKey)

	// A damaged copy is found.
	p := filepath.Join(copyDir, "2026", "47", "Data.zip.age")
	data, _ := os.ReadFile(p)
	data[len(data)/2] ^= 1
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := w.run("verify", "--from-copy"); code != 12 {
		t.Fatalf("damaged copy: exit %d", code)
	}

	// status shows the copy.
	out, _ = w.mustRun(0, "status", "--json")
	var st app.StatusReport
	if err := json.Unmarshal([]byte(out), &st); err != nil || st.Copy == nil || st.Copy.Folders != 2 || st.Copy.LastCopy == nil || st.Copy.Path != copyDir {
		t.Fatalf("status: %s %v", out, err)
	}
	out, _ = w.mustRun(0, "status")
	if !strings.Contains(out, copyDir) {
		t.Fatalf("status text: %s", out)
	}

	// --from-copy and --target do not go together; no copyPath is an error.
	if code, _, _ := w.run("list", "--from-copy", "--target", "BACKUP1"); code != 64 {
		t.Fatalf("both: %d", code)
	}
	w.set("copyPath", "")
	if code, _, errOut := w.run("list", "--from-copy"); code != 64 || !strings.Contains(errOut, "copyPath") {
		t.Fatalf("no copyPath: %d %s", code, errOut)
	}
}

// A folder that holds other files is not read as a copy.
func TestFromCopyRefusesOtherFolder(t *testing.T) {
	w, copyDir := copyWorld(t)
	w.set("copyPath", copyDir)
	if code, _, _ := w.run("list", "--from-copy"); code != 2 {
		t.Fatalf("missing copy: %d", code)
	}
	if err := os.MkdirAll(copyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(copyDir, "keys.json"), []byte(`{"version":1,"patterns":[],"folders":{}}`), 0o600)
	if code, _, _ := w.run("list", "--from-copy"); code != 12 {
		t.Fatalf("other folder: %d", code)
	}
}
