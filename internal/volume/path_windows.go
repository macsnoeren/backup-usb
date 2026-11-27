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

package volume

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const driveRemote = 4

// PathSpace returns the free and total bytes of the volume that holds path
// (a folder on this computer, such as the copy folder).
func PathSpace(path string) (free, total uint64, err error) { return diskSpace(path) }

// IsRemotePath reports whether path is on a network drive, also a drive
// letter that is mapped to a share.
func IsRemotePath(path string) bool {
	// \\?\C:\... is a local long path; \\?\UNC\... a share.
	if rest, ok := strings.CutPrefix(strings.ReplaceAll(path, "/", `\`), `\\?\`); ok {
		if len(rest) < 2 || rest[1] != ':' {
			return true
		}
		path = rest
	}
	vol := filepath.VolumeName(path)
	if vol == "" {
		return false
	}
	if len(vol) > 2 && (vol[0] == '\\' || vol[0] == '/') {
		return true // \\server\share
	}
	p, err := syscall.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false
	}
	t, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(p))) //nolint:gosec // Win32 call
	return t == driveRemote
}
