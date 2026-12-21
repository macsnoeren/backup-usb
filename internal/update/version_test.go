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

func TestParse(t *testing.T) {
	tests := []struct {
		in      string
		want    Version
		wantErr bool
	}{
		{"v1.2.3", Version{1, 2, 3, ""}, false},
		{"1.2.3", Version{1, 2, 3, ""}, false},
		{"v0.3.0", Version{0, 3, 0, ""}, false},
		{"v1.2.3-rc1", Version{1, 2, 3, "rc1"}, false},
		{"v1.2.3-rc.1+build.5", Version{1, 2, 3, "rc.1"}, false},
		{"v10.20.30", Version{10, 20, 30, ""}, false},
		{"", Version{}, true},
		{"dev", Version{}, true},
		{"e2e-test", Version{}, true},
		{"v0.3.0-3-gabcdef0-dirty", Version{0, 3, 0, "3-gabcdef0-dirty"}, false},
		{"v1.2", Version{}, true},
		{"v1.2.3.4", Version{}, true},
		{"v1.a.3", Version{}, true},
		{"v01.2.3", Version{}, true},
		{"v-1.2.3", Version{}, true},
		{"v1.2.3-", Version{}, true},
		{"v1.2.3-rc_1", Version{}, true},
		{"v99999999999999999999.0.0", Version{}, true},
		{" v1.2.3", Version{}, true},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("Parse(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "v1.2.3", 0},
		{"1.2.3", "v1.2.3", 0},
		{"v1.2.3", "v1.2.4", -1},
		{"v1.2.4", "v1.2.3", 1},
		{"v1.2.3", "v1.3.0", -1},
		{"v1.9.9", "v2.0.0", -1},
		{"v2.0.0", "v1.9.9", 1},
		{"v1.2.3-rc1", "v1.2.3", -1},
		{"v1.2.3", "v1.2.3-rc1", 1},
		{"v1.2.3-rc1", "v1.2.3-rc2", -1},
		{"v1.2.3-rc.2", "v1.2.3-rc.10", -1},
		{"v1.2.3-alpha", "v1.2.3-beta", -1},
		{"v1.2.3-alpha", "v1.2.3-alpha.1", -1},
		{"v1.2.3-1", "v1.2.3-a", -1},
		{"v1.2.3-rc1", "v1.2.3-rc1", 0},
		{"v1.2.3+a", "v1.2.3+b", 0},
	}
	for _, tt := range tests {
		a, err := Parse(tt.a)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tt.a, err)
		}
		b, err := Parse(tt.b)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tt.b, err)
		}
		if got := Compare(a, b); got != tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestIsRelease(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"v1.2.3", true},
		{"1.2.3", true},
		{"v0.3.0", true},
		{"v1.2.3-rc1", false},
		{"dev", false},
		{"", false},
		{"e2e-test", false},
		{"v0.3.0-dirty", false},
		{"v0.3.0-3-gabcdef0", false},
		{"v0.3.0-3-gabcdef0-dirty", false},
		{"abcdef0", false},
	}
	for _, tt := range tests {
		if got := IsRelease(tt.in); got != tt.want {
			t.Errorf("IsRelease(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestVersionString(t *testing.T) {
	for _, in := range []string{"v1.2.3", "v1.2.3-rc1", "v0.3.0"} {
		v, err := Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.String(); got != in {
			t.Errorf("String() = %q, want %q", got, in)
		}
	}
}
