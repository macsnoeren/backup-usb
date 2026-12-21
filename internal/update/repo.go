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

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Repo is a GitHub repository, the only source of releases the program
// accepts. It comes from the signed setting updateRepo.
type Repo struct {
	Owner, Name string
}

// ErrRepo reports a repository setting that is not
// https://github.com/<owner>/<repo>.
var ErrRepo = errors.New("must be https://github.com/<owner>/<repo>")

const repoPrefix = "https://github.com/"

// repoPartRe allows the characters GitHub allows in owner and repository
// names. "." and ".." are refused separately.
var repoPartRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// ParseRepo accepts exactly https://github.com/<owner>/<repo>, with an
// optional trailing "/" or ".git". Anything else (other scheme or host,
// credentials, port, query, fragment, extra path, "..") is refused, so the
// setting can never point the program at an arbitrary URL.
func ParseRepo(s string) (Repo, error) {
	rest, ok := strings.CutPrefix(s, repoPrefix)
	if !ok {
		return Repo{}, fmt.Errorf("%w: %q", ErrRepo, s)
	}
	rest = strings.TrimSuffix(rest, "/")
	rest = strings.TrimSuffix(rest, ".git")
	owner, name, ok := strings.Cut(rest, "/")
	if !ok || !validRepoPart(owner) || !validRepoPart(name) {
		return Repo{}, fmt.Errorf("%w: %q", ErrRepo, s)
	}
	return Repo{Owner: owner, Name: name}, nil
}

func validRepoPart(p string) bool {
	return p != "." && p != ".." && repoPartRe.MatchString(p)
}

// String returns the canonical https://github.com/<owner>/<repo>.
func (r Repo) String() string { return repoPrefix + r.Owner + "/" + r.Name }

// APIURL returns the GitHub API endpoint for the latest full release.
func (r Repo) APIURL() string {
	return "https://api.github.com/repos/" + r.Owner + "/" + r.Name + "/releases/latest"
}

// ReleasesURL returns the human release page.
func (r Repo) ReleasesURL() string { return r.String() + "/releases" }

// APIURL derives the API URL from a repository setting.
func APIURL(repo string) (string, error) {
	r, err := ParseRepo(repo)
	if err != nil {
		return "", err
	}
	return r.APIURL(), nil
}
