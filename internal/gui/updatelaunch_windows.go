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
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/rodrigocfd/windigo/win"
)

// openShared opens the downloaded setup for reading with only
// FILE_SHARE_READ: while the handle is open nobody can write to, rename or
// delete the file, so the bytes that are hashed are the bytes that run.
// A link at the path is opened as the link itself (not followed) and then
// refused as not a regular file, because ShellExecuteEx would resolve the
// path again and could be sent elsewhere.
func openShared(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("the downloaded setup is not a regular file")
	}
	return f, nil
}

// launchSetup starts the setup with ShellExecuteEx, the path as the only
// argument and no shell. The setup asks for administrator rights itself
// (its manifest); a refused UAC prompt is errDeclined. It returns once the
// process exists, so the caller may close its handle on the file after.
func launchSetup(owner uintptr, path string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	_ = win.AllowSetForegroundWindow(asfwAny) // the setup window may come to the front
	info := shellExecuteInfo{mask: seeMaskNoCloseProcess, owner: owner, verb: verb, file: file, show: swShowNormal}
	info.size = uint32(unsafe.Sizeof(info))
	r, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))) //nolint:gosec // Win32 call
	if r == 0 {
		if errors.Is(err, syscall.Errno(errorCancelled)) {
			return errDeclined
		}
		return err
	}
	if info.process != 0 {
		_ = syscall.CloseHandle(syscall.Handle(info.process))
	}
	return nil
}

// startDownloadedSetup opens the file the download report named, checks
// its hash on the open handle and starts it. The file stays open until the
// process exists.
func startDownloadedSetup(owner uintptr, path, sha256Hex string) error {
	if filepath.Ext(path) != ".exe" || !filepath.IsAbs(path) {
		return errors.New("the download report names an unexpected file")
	}
	f, err := openShared(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // read-only
	if err := VerifyFile(f, sha256Hex); err != nil {
		return err
	}
	return launchSetup(owner, path)
}
