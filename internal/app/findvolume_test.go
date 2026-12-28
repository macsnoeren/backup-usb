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
	"testing"

	"github.com/macsnoeren/backup-usb/internal/volume"
)

type listFinder struct {
	volume.Finder
	vols []volume.Volume
}

func (f listFinder) Volumes(context.Context) ([]volume.Volume, error) { return f.vols, nil }

// The label is chosen by whoever made the disk: the label of a disk that is
// listed first must not take the place of the drive the operator chose.
func TestFindVolumeLabelIsNoDrive(t *testing.T) {
	deps := &Deps{Finder: listFinder{vols: []volume.Volume{
		{Mount: `C:\x`, Device: "sda1", Label: "OTHER"},
		{Mount: `D:\`, Device: "D:", Label: `E:\`},
		{Mount: `E:\`, Device: "E:", Label: "D:"},
	}}}
	for target, want := range map[string]string{`E:\`: `E:\`, "e:": `E:\`, `D:\`: `D:\`, "D:": `D:\`, "other": `C:\x`} {
		if v, err := findVolume(context.Background(), deps, target); err != nil || v.Mount != want {
			t.Errorf("%s: %q %v, want %q", target, v.Mount, err, want)
		}
	}
	for _, target := range []string{"F:", ""} {
		if v, err := findVolume(context.Background(), deps, target); err == nil {
			t.Errorf("%q: %+v", target, v)
		}
	}
}
