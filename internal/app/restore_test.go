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
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/archive"
)

func TestTrimReport(t *testing.T) {
	rep := RestoreReport{}
	for range 5000 {
		rep.Renamed = append(rep.Renamed, Renamed{Path: "a", As: "b"})
		rep.Skipped = append(rep.Skipped, archive.Skipped{Path: "c", Reason: "d"})
	}
	rep.Failed = []archive.Skipped{{Path: "e"}}
	rep.count()
	rep.Trim()
	if len(rep.Renamed) != trimItems || len(rep.Skipped) != trimItems || len(rep.Failed) != 1 {
		t.Errorf("%d %d %d", len(rep.Renamed), len(rep.Skipped), len(rep.Failed))
	}
	if rep.RenamedCount != 5000 || rep.SkippedCount != 5000 || rep.FailedCount != 1 {
		t.Errorf("counts %+v", rep)
	}
	long := RestoreReport{Skipped: []archive.Skipped{{Path: "ok"}, {Path: strings.Repeat("x", trimBytes)}, {Path: "after"}}}
	if long.Trim(); len(long.Skipped) != 1 {
		t.Errorf("long path kept: %d", len(long.Skipped))
	}
	empty := RestoreReport{}
	empty.Trim()
}

type memSource struct{ data []byte }

func (m memSource) ReadAt(p []byte, off int64) (int, error) { return copy(p, m.data[off:]), nil }

// A destination that cannot be written stops the restore; it must not look
// like a damaged file, or every other file would be tried too.
func TestRestoreFileWriteError(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("no /dev/full")
	}
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer full.Close()
	w := &errWriter{w: full}
	if _, err := w.Write([]byte("x")); err == nil || !errors.Is(w.err, err) {
		t.Errorf("error not kept: %v, %v", err, w.err)
	}
	// Without a destination error a wrong hash is a damaged file.
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	src := &openedSource{zip: memSource{[]byte("data")}, zipSize: 4}
	e := archive.Entry{Path: "f", Size: 4, CompressedSize: 4, SHA256: strings.Repeat("0", 64)}
	if err := restoreFile(context.Background(), root, src, e, "f", func(uint64) {}); KindOf(err) != KindVerify {
		t.Errorf("wrong hash: %v", err)
	}
	if list, _ := root.Open("."); list != nil {
		defer list.Close()
		if names, _ := list.Readdirnames(-1); len(names) != 0 {
			t.Errorf("left behind: %v", names)
		}
	}
}
