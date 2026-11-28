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

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigSetCopyPath(t *testing.T) {
	w := newWorld(t)
	copyDir := filepath.Join(t.TempDir(), "copies")

	// Refused: in a source folder, relative, the configuration folder.
	for _, bad := range []string{filepath.Join(w.srcDir, "Data", "copies"), "copies", w.cfgDir} {
		if code, _, errOut := w.run("config", "set", "copyPath", bad); code != 64 || !strings.Contains(errOut, "copyPath") {
			t.Fatalf("%s: exit %d %s", bad, code, errOut)
		}
	}

	// Without encryption: saved, with a warning and exit code 1.
	code, _, errOut := w.run("config", "set", "copyPath", copyDir)
	if code != 1 || !strings.Contains(errOut, "not encrypted") {
		t.Fatalf("unencrypted: exit %d %s", code, errOut)
	}
	if out, _ := w.mustRun(0, "config", "show", "copyPath"); !strings.Contains(out, "copies") {
		t.Fatalf("not saved: %s", out)
	}

	// With keys: no warning.
	w.keysInit()
	w.stdin = testPassword + "\n"
	out, errOut := w.mustRun(0, "config", "set", "copyKeep", "10", "--password-stdin", "--vault", w.vaultPath())
	if strings.Contains(errOut, "not encrypted") || !strings.Contains(out, "copyKeep") {
		t.Fatalf("encrypted: %s %s", out, errOut)
	}
	w.stdin = testPassword + "\n"
	if _, errOut := w.mustRun(0, "config", "set", "copyPath", copyDir, "--password-stdin", "--vault", w.vaultPath()); strings.Contains(errOut, "not encrypted") {
		t.Fatalf("warning with keys: %s", errOut)
	}
	// Turning encryption off while a copy is set: the same warning.
	w.stdin = testPassword + "\n"
	if code, _, errOut := w.run("config", "set", "encryption", "none", "--password-stdin", "--vault", w.vaultPath()); code != 1 || !strings.Contains(errOut, "not encrypted") {
		t.Fatalf("encryption none: exit %d %s", code, errOut)
	}
}

// help says where the manual is: next to the program when it is there,
// otherwise on GitHub.
func TestHelpNamesManual(t *testing.T) {
	w := newWorld(t)
	dir := t.TempDir()
	env := w.env()
	env.Executable = filepath.Join(dir, "usb-backup-cli")
	if _, out, _ := run(t, env, "help"); !strings.Contains(out, "The manual: https://github.com/") {
		t.Fatalf("without manual.html: %s", out)
	}
	if err := os.WriteFile(filepath.Join(dir, "manual.html"), []byte("<html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := run(t, env, "help"); !strings.Contains(out, "The manual: "+filepath.Join(dir, "manual.html")) {
		t.Fatalf("with manual.html: %s", out)
	}
}
