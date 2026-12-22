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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Limits for data that comes from the network.
const (
	// MaxReleaseJSON bounds the release description from the API.
	MaxReleaseJSON = 1 << 20
	// MaxAssets bounds the number of files in one release.
	MaxAssets = 100
	// maxAssetName bounds a file name in a release.
	maxAssetName = 255
	// maxNotes bounds the release notes kept from the description.
	maxNotes = 64 << 10
)

// Errors from parsing network data.
var (
	ErrBadRelease = errors.New("release description is not valid")
	ErrTooLarge   = errors.New("response is larger than allowed")
	ErrBadHost    = errors.New("URL is not https on an allowed GitHub host")
)

// allowedHosts are the only hosts the program ever talks to, exactly as
// written (lower case, no port).
var allowedHosts = map[string]bool{
	"github.com":                           true,
	"api.github.com":                       true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

// Release is what the program keeps from the GitHub description of a
// release: the parts it needs, checked.
type Release struct {
	Tag        string
	Version    Version
	URL        string // the human release page, https on github.com
	Prerelease bool
	Draft      bool
	Notes      string
	Assets     []Asset
}

// Asset is one downloadable file of a release.
type Asset struct {
	Name string
	URL  string
	Size int64
}

// Asset returns the asset with that exact name.
func (r Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// ghRelease is the subset of the GitHub API object the program reads.
type ghRelease struct {
	TagName    string    `json:"tag_name"`
	HTMLURL    string    `json:"html_url"`
	Prerelease bool      `json:"prerelease"`
	Draft      bool      `json:"draft"`
	Body       string    `json:"body"`
	Assets     []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// ParseRelease reads the JSON of GET /repos/{owner}/{repo}/releases/latest.
// The data is untrusted: it is bounded in size, the tag must be a semantic
// version, every URL must be https on an allowed host, asset names must be
// plain file names, and sizes must not be negative.
func ParseRelease(data []byte) (Release, error) {
	if len(data) > MaxReleaseJSON {
		return Release{}, fmt.Errorf("%w: %d bytes", ErrTooLarge, len(data))
	}
	var g ghRelease
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&g); err != nil {
		return Release{}, fmt.Errorf("%w: %w", ErrBadRelease, err)
	}
	if dec.More() {
		return Release{}, fmt.Errorf("%w: data after the object", ErrBadRelease)
	}
	v, err := Parse(g.TagName)
	if err != nil {
		return Release{}, fmt.Errorf("%w: tag %q", ErrBadRelease, truncate(g.TagName, maxEcho))
	}
	if err := CheckURL(g.HTMLURL); err != nil {
		return Release{}, fmt.Errorf("release page: %w", err)
	}
	if len(g.Assets) > MaxAssets {
		return Release{}, fmt.Errorf("%w: %d assets", ErrBadRelease, len(g.Assets))
	}
	r := Release{
		Tag:        g.TagName,
		Version:    v,
		URL:        g.HTMLURL,
		Prerelease: g.Prerelease,
		Draft:      g.Draft,
		Notes:      truncate(g.Body, maxNotes),
	}
	seen := make(map[string]bool, len(g.Assets))
	for _, a := range g.Assets {
		if !validAssetName(a.Name) {
			return Release{}, fmt.Errorf("%w: asset name %q", ErrBadRelease, truncate(a.Name, maxEcho))
		}
		if seen[a.Name] {
			return Release{}, fmt.Errorf("%w: asset %q twice", ErrBadRelease, a.Name)
		}
		seen[a.Name] = true
		if a.Size < 0 {
			return Release{}, fmt.Errorf("%w: asset %q has a negative size", ErrBadRelease, a.Name)
		}
		if err := CheckURL(a.URL); err != nil {
			return Release{}, fmt.Errorf("asset %q: %w", a.Name, err)
		}
		r.Assets = append(r.Assets, Asset(a))
	}
	return r, nil
}

func validAssetName(name string) bool {
	if name == "" || len(name) > maxAssetName || name == "." || name == ".." {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 || name[i] == 0x7f {
			return false
		}
	}
	return !strings.ContainsAny(name, `/\:*?"<>|`)
}

// maxEcho bounds how much of an untrusted string an error message or log
// line repeats.
const maxEcho = 64

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// insecureLoopback allows plain http to a loopback address, for a local
// test server. Only AllowInsecureLoopback sets it, which only a fakes build
// and tests call.
var insecureLoopback bool

// AllowInsecureLoopback lets CheckURL accept http://127.0.0.1:<port>/...
// (any loopback address) for the rest of the process. Test builds only.
func AllowInsecureLoopback() { insecureLoopback = true }

// CheckURL accepts only an absolute https URL on one of the allowed GitHub
// hosts, without credentials or port. Every URL the program follows passes
// through here: the API, release pages, asset downloads, redirects and
// the remembered state.
func CheckURL(raw string) error {
	for i := 0; i < len(raw); i++ {
		if raw[i] <= 0x20 || raw[i] >= 0x7f || strings.IndexByte(urlRefused, raw[i]) >= 0 {
			return fmt.Errorf("%w: %q", ErrBadHost, truncate(raw, maxEcho))
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadHost, err)
	}
	if insecureLoopback && u.Scheme == "http" && u.User == nil {
		if ip := net.ParseIP(u.Hostname()); ip != nil && ip.IsLoopback() {
			return nil
		}
	}
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Host == "" || u.Host != u.Hostname() {
		return fmt.Errorf("%w: %q", ErrBadHost, truncate(raw, maxEcho))
	}
	if !allowedHosts[u.Host] {
		return fmt.Errorf("%w: %q", ErrBadHost, truncate(raw, maxEcho))
	}
	return nil
}

// urlRefused are printable characters that never occur in a GitHub URL
// and could confuse a program the URL is handed to (the browser command).
const urlRefused = "\"'<>\\^`{|}"
