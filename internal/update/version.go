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

// Package update checks the GitHub release page of the project for a newer
// version, verifies release signatures and downloads the Windows setup.
//
// Everything that arrives from the network is untrusted: sizes are bounded,
// hosts are fixed, signatures are checked before data is used.
package update

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Version is a semantic version vMAJOR.MINOR.PATCH[-PRERELEASE]. Build
// metadata (+...) is accepted when parsing and dropped.
type Version struct {
	Major, Minor, Patch int
	Pre                 string
}

// ErrNotSemver reports a string that is not a semantic version.
var ErrNotSemver = errors.New("not a semantic version")

// Parse reads a version like "v1.2.3", "1.2.3" or "v1.2.3-rc1". Leading
// zeros, missing parts and characters outside [0-9A-Za-z.-] are refused.
func Parse(s string) (Version, error) {
	var v Version
	orig := s
	s = strings.TrimPrefix(s, "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		v.Pre = s[i+1:]
		s = s[:i]
		if v.Pre == "" || !validPre(v.Pre) {
			return Version{}, fmt.Errorf("%w: %q", ErrNotSemver, orig)
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("%w: %q", ErrNotSemver, orig)
	}
	nums := [3]int{}
	for i, p := range parts {
		n, ok := parseNum(p)
		if !ok {
			return Version{}, fmt.Errorf("%w: %q", ErrNotSemver, orig)
		}
		nums[i] = n
	}
	v.Major, v.Minor, v.Patch = nums[0], nums[1], nums[2]
	return v, nil
}

// parseNum accepts a non-negative decimal without leading zeros (except
// "0" itself) and at most 9 digits.
func parseNum(p string) (int, bool) {
	if p == "" || len(p) > 9 || (len(p) > 1 && p[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < '0' || p[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func validPre(pre string) bool {
	for _, id := range strings.Split(pre, ".") {
		if id == "" {
			return false
		}
		for i := 0; i < len(id); i++ {
			c := id[i]
			ok := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-'
			if !ok {
				return false
			}
		}
	}
	return true
}

// String formats the version with a leading "v".
func (v Version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

// Compare returns -1, 0 or 1 following semantic versioning precedence: a
// prerelease sorts before the release it belongs to, prerelease identifiers
// compare numerically when both are numbers, otherwise as ASCII, and a
// numeric identifier is lower than an alphanumeric one.
func Compare(a, b Version) int {
	switch {
	case a.Major != b.Major:
		return cmpInt(a.Major, b.Major)
	case a.Minor != b.Minor:
		return cmpInt(a.Minor, b.Minor)
	case a.Patch != b.Patch:
		return cmpInt(a.Patch, b.Patch)
	case a.Pre == b.Pre:
		return 0
	case a.Pre == "":
		return 1
	case b.Pre == "":
		return -1
	}
	as, bs := strings.Split(a.Pre, "."), strings.Split(b.Pre, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aNum := parseNum(as[i])
		bn, bNum := parseNum(bs[i])
		switch {
		case aNum && bNum:
			if c := cmpInt(an, bn); c != 0 {
				return c
			}
		case aNum:
			return -1
		case bNum:
			return 1
		default:
			if c := strings.Compare(as[i], bs[i]); c != 0 {
				return c
			}
		}
	}
	return cmpInt(len(as), len(bs))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// IsRelease reports whether s names a released version: a plain semantic
// version without prerelease part. Development builds ("dev", "-dirty",
// "e2e-test", a describe string or a bare hash) are not releases and never
// get an update offered.
func IsRelease(s string) bool {
	v, err := Parse(s)
	return err == nil && v.Pre == ""
}
