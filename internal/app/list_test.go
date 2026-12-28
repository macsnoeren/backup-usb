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
	"reflect"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/archive"
)

func TestFilterEntriesFolderSizes(t *testing.T) {
	day := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	all := []archive.Entry{
		{Path: "docs/", Dir: true, Modified: day},
		{Path: "docs/a.txt", Size: 10, Modified: day},
		{Path: "docs/old/", Dir: true, Modified: day},
		{Path: "docs/old/b.txt", Size: 5, Modified: day},
		{Path: "docs/old/zero.txt", Modified: day},
		{Path: "docs-more/c.txt", Size: 7, Modified: day}, // no entry of its own for the folder
		{Path: "empty/", Dir: true, Modified: day},
		{Path: "readme.txt", Size: 3, Modified: day},
	}
	for _, tc := range []struct {
		name, dir, search string
		want              []ListEntry
	}{
		{"top", "", "", []ListEntry{
			{Path: "docs", Dir: true, Size: 15, Files: 3, Modified: day},
			{Path: "docs-more", Dir: true, Size: 7, Files: 1},
			{Path: "empty", Dir: true, Modified: day},
			{Path: "readme.txt", Size: 3, Modified: day},
		}},
		{"folder", "docs", "", []ListEntry{
			{Path: "docs/old", Dir: true, Size: 5, Files: 2, Modified: day},
			{Path: "docs/a.txt", Size: 10, Modified: day},
		}},
		{"search", "", "DOCS", []ListEntry{
			{Path: "docs", Dir: true, Size: 15, Files: 3, Modified: day},
			{Path: "docs/old", Dir: true, Size: 5, Files: 2, Modified: day},
			{Path: "docs-more/c.txt", Size: 7, Modified: day},
			{Path: "docs/a.txt", Size: 10, Modified: day},
			{Path: "docs/old/b.txt", Size: 5, Modified: day},
			{Path: "docs/old/zero.txt", Modified: day},
		}},
		{"search an empty folder", "", "empty", []ListEntry{{Path: "empty", Dir: true, Modified: day}}},
	} {
		if got := filterEntries(all, tc.dir, tc.search); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, got, tc.want)
		}
	}
}
