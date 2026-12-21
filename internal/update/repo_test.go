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

package update

import "testing"

func TestParseRepo(t *testing.T) {
	tests := []struct {
		in          string
		owner, name string
		wantErr     bool
	}{
		{"https://github.com/macsnoeren/backup-usb", "macsnoeren", "backup-usb", false},
		{"https://github.com/macsnoeren/backup-usb/", "macsnoeren", "backup-usb", false},
		{"https://github.com/macsnoeren/backup-usb.git", "macsnoeren", "backup-usb", false},
		{"https://github.com/My-Org_1/repo.name", "My-Org_1", "repo.name", false},
		{"http://github.com/macsnoeren/backup-usb", "", "", true},
		{"https://GitHub.com/macsnoeren/backup-usb", "", "", true},
		{"https://gitlab.com/macsnoeren/backup-usb", "", "", true},
		{"https://github.com/macsnoeren", "", "", true},
		{"https://github.com/macsnoeren/backup-usb/releases", "", "", true},
		{"https://github.com/macsnoeren/../backup-usb", "", "", true},
		{"https://github.com/macsnoeren/./backup-usb", "", "", true},
		{"https://github.com/macsnoeren/backup-usb?x=1", "", "", true},
		{"https://github.com/macsnoeren/backup-usb#frag", "", "", true},
		{"https://user@github.com/macsnoeren/backup-usb", "", "", true},
		{"https://github.com:443/macsnoeren/backup-usb", "", "", true},
		{"https://github.com/mac snoeren/backup-usb", "", "", true},
		{"https://github.com/macsnoeren/backup%2Fusb", "", "", true},
		{"https://github.com//backup-usb", "", "", true},
		{"https://github.com/macsnoeren/.", "", "", true},
		{"https://github.com/macsnoeren/..", "", "", true},
		{"github.com/macsnoeren/backup-usb", "", "", true},
		{"", "", "", true},
		{"https://github.com/" + string(make([]byte, 101)) + "/x", "", "", true},
	}
	for _, tt := range tests {
		r, err := ParseRepo(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseRepo(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && (r.Owner != tt.owner || r.Name != tt.name) {
			t.Errorf("ParseRepo(%q) = %+v, want %s/%s", tt.in, r, tt.owner, tt.name)
		}
	}
}

func TestRepoURLs(t *testing.T) {
	r, err := ParseRepo("https://github.com/macsnoeren/backup-usb.git")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := r.APIURL(), "https://api.github.com/repos/macsnoeren/backup-usb/releases/latest"; got != want {
		t.Errorf("APIURL = %q, want %q", got, want)
	}
	if got, want := r.String(), "https://github.com/macsnoeren/backup-usb"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
	if got, want := r.ReleasesURL(), "https://github.com/macsnoeren/backup-usb/releases"; got != want {
		t.Errorf("ReleasesURL = %q, want %q", got, want)
	}
}

func TestAPIURL(t *testing.T) {
	if _, err := APIURL("https://example.com/a/b"); err == nil {
		t.Fatal("foreign host accepted")
	}
	u, err := APIURL("https://github.com/a/b")
	if err != nil || u != "https://api.github.com/repos/a/b/releases/latest" {
		t.Fatalf("APIURL = %q, %v", u, err)
	}
}
