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

package app

import "testing"

func TestManualLocation(t *testing.T) {
	files := map[string]bool{}
	exists := func(p string) bool { return files[p] }
	win := `C:\Program Files\USB Backup\usb-backup.exe`
	if got := ManualLocation(win, "windows", exists); got != ManualURL {
		t.Fatalf("nothing installed: %s", got)
	}
	files[`C:\Program Files\USB Backup\manual.html`] = true
	if got := ManualLocation(win, "windows", exists); got != `C:\Program Files\USB Backup\manual.html` {
		t.Fatalf("windows: %s", got)
	}
	lin := "/usr/bin/usb-backup-cli"
	files["/usr/local/share/doc/usb-backup/manual.html"] = true
	if got := ManualLocation(lin, "linux", exists); got != "/usr/local/share/doc/usb-backup/manual.html" {
		t.Fatalf("linux tar.gz: %s", got)
	}
	files["/usr/share/doc/usb-backup/manual.html"] = true
	if got := ManualLocation(lin, "linux", exists); got != "/usr/share/doc/usb-backup/manual.html" {
		t.Fatalf("linux package: %s", got)
	}
	files["/opt/usb-backup/manual.html"] = true
	if got := ManualLocation("/opt/usb-backup/usb-backup-cli", "linux", exists); got != "/opt/usb-backup/manual.html" {
		t.Fatalf("next to the program: %s", got)
	}
	if ManualURL != "https://github.com/macsnoeren/backup-usb/blob/main/docs/manual/manual.md" {
		t.Fatal(ManualURL)
	}
}
