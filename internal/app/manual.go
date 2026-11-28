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

import (
	"path"
	"path/filepath"
	"strings"
)

// ManualURL is the manual on GitHub, for when manual.html is not installed.
const ManualURL = "https://github.com/macsnoeren/backup-usb/blob/main/docs/manual/manual.md"

// ManualLocation returns where the manual is: manual.html next to the
// program (Windows, the .tar.gz), in the documentation folder of the Linux
// packages, or else the manual on GitHub. exe is the path of the running
// program; goos decides the kind of path.
func ManualLocation(exe, goos string, exists func(string) bool) string {
	var cands []string
	if goos == "windows" {
		dir := exe[:strings.LastIndexAny(exe, `\/`)+1]
		cands = append(cands, dir+"manual.html")
	} else {
		cands = append(cands, path.Join(path.Dir(filepath.ToSlash(exe)), "manual.html"),
			"/usr/share/doc/usb-backup/manual.html", "/usr/local/share/doc/usb-backup/manual.html")
	}
	for _, c := range cands {
		if exists(c) {
			return c
		}
	}
	return ManualURL
}
