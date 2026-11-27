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

package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var driveRe = regexp.MustCompile(`^[A-Za-z]:\\`)

// CheckCopyPath checks the folder for the copy of all backups (copyPath)
// for the given GOOS, so Windows paths are tested on Linux too. Empty means
// off and is fine. It refuses a relative path, a network path (\\server,
// \\?\UNC\, device paths), a folder that is, lies in or contains a source
// folder (the next backup would take the copies along), and one that is,
// lies in or contains one of others (the configuration and log folders).
// It only looks at the text; Validate also resolves symlinks.
func CheckCopyPath(p, goos string, sources []Source, others ...string) error {
	if p == "" {
		return nil
	}
	cp, err := pathParts(p, goos)
	if err != nil {
		return err
	}
	for _, s := range sources {
		sp, err := pathParts(s.Path, goos)
		if err != nil {
			continue // reported for the source itself
		}
		if overlaps(cp, sp) {
			return fmt.Errorf("%q is, lies in or contains the source folder %s", p, s.Tag)
		}
	}
	for _, o := range others {
		op, err := pathParts(o, goos)
		if err == nil && overlaps(cp, op) {
			return fmt.Errorf("%q is, lies in or contains the configuration or log folder", p)
		}
	}
	return nil
}

// pathParts splits an absolute path into cleaned components: on Windows the
// first one is the drive ("c:") and everything is lower case, on Linux the
// first one is "".
func pathParts(p, goos string) ([]string, error) {
	for _, r := range p {
		if r == 0 || unicode.IsControl(r) {
			return nil, fmt.Errorf("%q contains an invalid character", p)
		}
	}
	if goos != "windows" {
		if !strings.HasPrefix(p, "/") {
			return nil, fmt.Errorf("%q is not an absolute path", p)
		}
		return clean(strings.Split(p, "/")[1:], ""), nil
	}
	w := strings.ReplaceAll(p, "/", `\`)
	if rest, ok := strings.CutPrefix(w, `\\?\`); ok {
		if !driveRe.MatchString(rest) {
			return nil, fmt.Errorf("%q is a network or device path; use a local folder", p)
		}
		w = rest
	}
	if strings.HasPrefix(w, `\\`) {
		return nil, fmt.Errorf("%q is a network or device path; use a local folder", p)
	}
	if !driveRe.MatchString(w) {
		return nil, fmt.Errorf("%q is not an absolute path (use for example E:\\Copies)", p)
	}
	if strings.ContainsAny(w[2:], `:*?"<>|`) {
		return nil, fmt.Errorf("%q contains an invalid character", p)
	}
	w = strings.ToLower(w)
	return clean(strings.Split(w[3:], `\`), w[:2]), nil
}

// clean removes empty and "." components and resolves ".." without going
// above the root.
func clean(comps []string, root string) []string {
	out := []string{root}
	for _, c := range comps {
		switch c {
		case "", ".":
		case "..":
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, strings.TrimRight(c, " ."))
		}
	}
	return out
}

// overlaps reports whether a and b are the same folder or one lies in the
// other.
func overlaps(a, b []string) bool {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// checkCopyPathResolved repeats the check with symlinks resolved, as far as
// the folders exist, so a link cannot hide a source folder.
func checkCopyPathResolved(p, goos string, sources []Source, others ...string) error {
	rp := resolve(p)
	if rp == p {
		var changed bool
		for _, s := range sources {
			changed = changed || resolve(s.Path) != s.Path
		}
		for _, o := range others {
			changed = changed || resolve(o) != o
		}
		if !changed {
			return nil
		}
	}
	rs := make([]Source, len(sources))
	for i, s := range sources {
		rs[i] = Source{Tag: s.Tag, Path: resolve(s.Path)}
	}
	ro := make([]string, len(others))
	for i, o := range others {
		ro[i] = resolve(o)
	}
	err := CheckCopyPath(rp, goos, rs, ro...)
	if err != nil {
		// Name the path the operator typed.
		return errors.New(strings.Replace(err.Error(), fmt.Sprintf("%q", rp), fmt.Sprintf("%q", p), 1))
	}
	return nil
}

// resolve resolves symlinks in the longest existing part of p.
func resolve(p string) string {
	rest := ""
	cur := filepath.Clean(p)
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// PathWithin reports whether child is parent or lies in it, looking only at
// the text of the paths (for goos). Invalid paths give false.
func PathWithin(child, parent, goos string) bool {
	c, err := pathParts(child, goos)
	if err != nil {
		return false
	}
	p, err := pathParts(parent, goos)
	if err != nil {
		return false
	}
	return len(c) >= len(p) && overlaps(c, p)
}

// ResolvePath resolves symlinks in the longest existing part of p.
func ResolvePath(p string) string { return resolve(p) }
