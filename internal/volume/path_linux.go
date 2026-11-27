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

import "syscall"

// PathSpace returns the free and total bytes of the file system that holds
// path (a folder on this computer, such as the copy folder).
func PathSpace(path string) (free, total uint64, err error) { return statfs(path) }

// Magic numbers of network file systems (statfs f_type).
var remoteFS = map[int64]bool{
	0x6969:     true, // NFS
	0x517B:     true, // SMB
	0xFF534D42: true, // CIFS
	0xFE534D42: true, // SMB2
	0x73757245: true, // Coda
	0x5346414F: true, // AFS
	0x01021997: true, // 9P
	0x00C36400: true, // Ceph
}

// IsRemotePath reports whether path is on a network file system. It is
// false when that cannot be determined.
func IsRemotePath(path string) bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return false
	}
	return remoteFS[int64(st.Type)] //nolint:unconvert // the type differs per architecture
}
