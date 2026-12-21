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

//go:build !fakes

package cli

// FakesEnabled reports whether this is a test build with fake disks and a
// fake clock.
const FakesEnabled = false

// applyFakes does nothing in production builds: USB_BACKUP_FAKE_DISKS,
// USB_BACKUP_FAKE_NOW, USB_BACKUP_FAKE_CONFIG and USB_BACKUP_FAKE_UPDATE_API
// are ignored.
func applyFakes(*Env) error { return nil }
