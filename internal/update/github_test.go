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
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func goldenRelease(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/release.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseReleaseGolden(t *testing.T) {
	r, err := ParseRelease(goldenRelease(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Tag != "v0.4.0" || r.Version != (Version{0, 4, 0, ""}) {
		t.Errorf("tag/version: %q %+v", r.Tag, r.Version)
	}
	if r.URL != "https://github.com/macsnoeren/backup-usb/releases/tag/v0.4.0" {
		t.Errorf("URL = %q", r.URL)
	}
	if r.Prerelease || r.Draft {
		t.Error("golden release marked prerelease or draft")
	}
	if len(r.Assets) != 5 {
		t.Fatalf("assets = %d", len(r.Assets))
	}
	a, ok := r.Asset("USB-Backup-Setup.exe")
	if !ok || a.Size != 14680064 || !strings.HasPrefix(a.URL, "https://github.com/macsnoeren/backup-usb/releases/download/v0.4.0/") {
		t.Errorf("setup asset: %+v %v", a, ok)
	}
	if _, ok := r.Asset("nope"); ok {
		t.Error("missing asset found")
	}
	if !strings.Contains(r.Notes, "Automatic update check") {
		t.Errorf("notes = %q", r.Notes)
	}
}

func TestParseReleaseFlags(t *testing.T) {
	data := bytes.Replace(goldenRelease(t), []byte(`"prerelease": false`), []byte(`"prerelease": true`), 1)
	data = bytes.Replace(data, []byte(`"draft": false`), []byte(`"draft": true`), 1)
	r, err := ParseRelease(data)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Prerelease || !r.Draft {
		t.Errorf("flags not read: %+v", r)
	}
}

func TestParseReleaseRefuses(t *testing.T) {
	gold := string(goldenRelease(t))
	tests := []struct {
		name string
		data string
		err  error
	}{
		{"empty", "", ErrBadRelease},
		{"not json", "<html>", ErrBadRelease},
		{"array", "[]", ErrBadRelease},
		{"trailing data", gold + "{}", ErrBadRelease},
		{"too large", gold + strings.Repeat(" ", MaxReleaseJSON), ErrTooLarge},
		{"no tag", strings.Replace(gold, `"tag_name": "v0.4.0"`, `"tag_name": ""`, 1), ErrBadRelease},
		{"bad tag", strings.Replace(gold, `"tag_name": "v0.4.0"`, `"tag_name": "latest"`, 1), ErrBadRelease},
		{"http page", strings.Replace(gold, `"html_url": "https://github.com/`, `"html_url": "http://github.com/`, 1), ErrBadHost},
		{"foreign page", strings.Replace(gold, `"html_url": "https://github.com/`, `"html_url": "https://github.com.evil.example/`, 1), ErrBadHost},
		{"foreign asset", strings.Replace(gold, `"browser_download_url": "https://github.com/macsnoeren/backup-usb/releases/download/v0.4.0/SHA256SUMS"`, `"browser_download_url": "https://evil.example/SHA256SUMS"`, 1), ErrBadHost},
		{"asset with slash", strings.Replace(gold, `"name": "SHA256SUMS.sig"`, `"name": "../SHA256SUMS.sig"`, 1), ErrBadRelease},
		{"asset with backslash", strings.Replace(gold, `"name": "SHA256SUMS.sig"`, `"name": "a\\b"`, 1), ErrBadRelease},
		{"asset empty name", strings.Replace(gold, `"name": "SHA256SUMS.sig"`, `"name": ""`, 1), ErrBadRelease},
		{"asset negative size", strings.Replace(gold, `"size": 96`, `"size": -1`, 1), ErrBadRelease},
		{"duplicate asset", strings.Replace(gold, `"name": "SHA256SUMS.sig"`, `"name": "SHA256SUMS"`, 1), ErrBadRelease},
		{"userinfo in url", strings.Replace(gold, `"browser_download_url": "https://github.com/`, `"browser_download_url": "https://a@github.com/`, 1), ErrBadHost},
		{"port in url", strings.Replace(gold, `"browser_download_url": "https://github.com/`, `"browser_download_url": "https://github.com:8443/`, 1), ErrBadHost},
	}
	for _, tt := range tests {
		_, err := ParseRelease([]byte(tt.data))
		if err == nil {
			t.Errorf("%s: accepted", tt.name)
			continue
		}
		if !errors.Is(err, tt.err) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.err)
		}
	}
}

func TestParseReleaseTooManyAssets(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"tag_name":"v1.0.0","html_url":"https://github.com/a/b/releases/tag/v1.0.0","assets":[`)
	for i := 0; i <= MaxAssets; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"name":"f` + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26)) + string(rune('a'+(i/676)%26)) + `","size":1,"browser_download_url":"https://github.com/a/b/releases/download/v1.0.0/f"}`)
	}
	b.WriteString(`]}`)
	if _, err := ParseRelease([]byte(b.String())); !errors.Is(err, ErrBadRelease) {
		t.Errorf("err = %v", err)
	}
}

func TestParseReleaseMinimal(t *testing.T) {
	r, err := ParseRelease([]byte(`{"tag_name":"1.2.3","html_url":"https://github.com/a/b/releases/tag/1.2.3"}`))
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != (Version{1, 2, 3, ""}) || len(r.Assets) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestAllowedHost(t *testing.T) {
	good := []string{
		"https://github.com/a/b",
		"https://api.github.com/repos/a/b",
		"https://objects.githubusercontent.com/x",
		"https://release-assets.githubusercontent.com/x",
	}
	bad := []string{
		"http://github.com/a",
		"https://GITHUB.com/a",
		"https://raw.githubusercontent.com/a",
		"https://github.com:443/a",
		"https://u@github.com/a",
		"https://github.com.evil.example/a",
		"ftp://github.com/a",
		"github.com/a",
		"https://",
		"",
		"https://github.com/a b",
		"https://github.com/\x00",
		`https://github.com/a/b" --evil`,
		"https://github.com/a/b'",
		"https://github.com/<a>",
		"https://github.com/a\\b",
		"https://github.com/a^b",
		"https://github.com/a`b",
		"https://github.com/{a}",
		"https://github.com/a|b",
	}
	for _, u := range good {
		if err := CheckURL(u); err != nil {
			t.Errorf("%q refused: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := CheckURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}

// Errors repeat at most a little of an untrusted string.
func TestErrorsAreShort(t *testing.T) {
	long := strings.Repeat("x", 100000)
	for name, err := range map[string]error{
		"tag":   must(ParseRelease([]byte(`{"tag_name":"` + long + `"}`))),
		"asset": must(ParseRelease([]byte(`{"tag_name":"v1.0.0","html_url":"https://github.com/a/b","assets":[{"name":"` + long + `/"}]}`))),
		"url":   CheckURL("https://github.com/" + long + " "),
		"host":  CheckURL("https://" + long + ".example"),
		"state": must(ParseState([]byte(`{"latest":"` + long + `"}`))),
		"skip":  must(ParseState([]byte(`{"skipVersion":"` + long + `"}`))),
	} {
		if err == nil || len(err.Error()) > 300 {
			t.Errorf("%s: %d bytes: %v", name, len(fmt.Sprint(err)), err)
		}
	}
}

func must[T any](_ T, err error) error { return err }

func FuzzParseRelease(f *testing.F) {
	data, err := os.ReadFile("testdata/release.json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte(`{"tag_name":"v1.0.0","html_url":"https://github.com/a/b"}`))
	f.Add([]byte(`{"assets":[{"name":"x"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := ParseRelease(data)
		if err != nil {
			return
		}
		if r.Tag == "" || !strings.HasPrefix(r.URL, "https://") {
			t.Fatalf("accepted release without tag or https page: %+v", r)
		}
		for _, a := range r.Assets {
			if a.Name == "" || strings.ContainsAny(a.Name, `/\`) || a.Size < 0 || !strings.HasPrefix(a.URL, "https://") {
				t.Fatalf("bad asset accepted: %+v", a)
			}
		}
	})
}
