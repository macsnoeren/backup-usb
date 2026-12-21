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
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/macsnoeren/backup-usb/internal/update"
)

// ErrSetupChanged means the downloaded setup is not the file the download
// report described.
var ErrSetupChanged = errors.New("the downloaded setup has changed since it was checked")

// CanInstall says whether the window may start the setup now: only on
// Windows amd64, only when the release has a setup with signed checksums,
// never during a backup or another job, and never in the settings process
// that runs as administrator.
func CanInstall(view View, busy, settingsOnly bool, goos, goarch string, hasSetup bool) bool {
	if settingsOnly || busy || view.State.Running() {
		return false
	}
	return goos == "windows" && goarch == "amd64" && hasSetup
}

// VerifyFile hashes an open file and compares it with the SHA-256 (hex)
// from the download report. Hashing the open handle, not the path, closes
// the gap between checking and starting the file.
func VerifyFile(f *os.File, sha256Hex string) error {
	want, err := hex.DecodeString(sha256Hex)
	if err != nil || len(want) != sha256.Size {
		return fmt.Errorf("%w: bad hash in the report", ErrSetupChanged)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek: %w", err)
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, update.MaxSetup+1)); err != nil {
		return fmt.Errorf("read setup: %w", err)
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), want) != 1 {
		return ErrSetupChanged
	}
	return nil
}
