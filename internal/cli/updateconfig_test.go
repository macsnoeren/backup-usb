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

	"github.com/macsnoeren/backup-usb/internal/config"
)

// The update settings are signed like every other setting, and the
// repository accepts only https://github.com/<owner>/<repo>.
func TestConfigSetUpdateSettings(t *testing.T) {
	w := newWorld(t)
	w.keysInit()

	for _, bad := range []string{"https://example.com/a/b", "http://github.com/a/b", "https://github.com/a/b/c", "https://github.com/a/..", ""} {
		w.stdin = testPassword + "\n"
		if code, _, errOut := w.run("config", "set", "updateRepo", bad, "--password-stdin", "--vault", w.vaultPath()); code != 64 || !strings.Contains(errOut, "updateRepo") {
			t.Fatalf("%q: exit %d %s", bad, code, errOut)
		}
	}

	w.stdin = testPassword + "\n"
	w.mustRun(0, "config", "set", "updateRepo", "https://github.com/someone/fork.git", "--password-stdin", "--vault", w.vaultPath())
	w.stdin = testPassword + "\n"
	w.mustRun(0, "config", "set", "updateCheck", "false", "--password-stdin", "--vault", w.vaultPath())

	cfg, err := config.Load(w.cfgDir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UpdateCheck || cfg.UpdateRepo != "https://github.com/someone/fork.git" {
		t.Fatalf("saved: check=%v repo=%q", cfg.UpdateCheck, cfg.UpdateRepo)
	}
	sig, err := os.ReadFile(filepath.Join(w.cfgDir, config.FileName+config.SignatureSuffix))
	if err != nil || len(sig) == 0 {
		t.Fatalf("signature: %v", err)
	}
}
