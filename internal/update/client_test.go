//go:build integration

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
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAPI serves a release description like api.github.com would.
type fakeAPI struct {
	t        *testing.T
	body     []byte
	status   int
	etag     string
	hits     atomic.Int32
	lastUA   atomic.Value
	lastINM  atomic.Value
	redirect string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.hits.Add(1)
	f.lastUA.Store(r.Header.Get("User-Agent"))
	f.lastINM.Store(r.Header.Get("If-None-Match"))
	if r.Header.Get("Accept") != "application/vnd.github+json" {
		f.t.Errorf("Accept = %q", r.Header.Get("Accept"))
	}
	if f.redirect != "" {
		http.Redirect(w, r, f.redirect, http.StatusFound)
		return
	}
	if f.etag != "" {
		w.Header().Set("ETag", f.etag)
		if r.Header.Get("If-None-Match") == f.etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(f.body)
}

func newFake(t *testing.T, body []byte) (*fakeAPI, *httptest.Server) {
	f := &fakeAPI{t: t, body: body}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func testClient(url string) *Client {
	insecureLoopback = true
	return &Client{APIURL: url, UserAgent: "usb-backup/v0.3.0", Now: func() time.Time {
		return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	}}
}

func golden(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/release.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCheckNewer(t *testing.T) {
	f, srv := newFake(t, golden(t))
	f.etag = `"e1"`
	c := testClient(srv.URL)
	var st State
	r, err := c.Check(context.Background(), "v0.3.0", &st)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Available || r.Latest != "v0.4.0" || !r.Setup || r.Source != SourceNetwork || r.URL != "https://github.com/macsnoeren/backup-usb/releases/tag/v0.4.0" {
		t.Errorf("result: %+v", r)
	}
	if st.ETag != `"e1"` || st.Latest != "v0.4.0" || len(st.Assets) != 5 || st.LastCheck.IsZero() {
		t.Errorf("state: %+v", st)
	}
	if ua := f.lastUA.Load(); ua != "usb-backup/v0.3.0" {
		t.Errorf("User-Agent = %v", ua)
	}

	// Second check with the ETag: 304, state kept, still available.
	r, err = c.Check(context.Background(), "v0.3.0", &st)
	if err != nil {
		t.Fatal(err)
	}
	if f.lastINM.Load() != `"e1"` || !r.Available || st.Latest != "v0.4.0" || f.hits.Load() != 2 {
		t.Errorf("conditional request: inm=%v result=%+v hits=%d", f.lastINM.Load(), r, f.hits.Load())
	}
}

func TestCheckSameOlderAndDev(t *testing.T) {
	_, srv := newFake(t, golden(t))
	c := testClient(srv.URL)
	for _, tt := range []struct {
		current string
		avail   bool
		source  string
	}{
		{"v0.4.0", false, SourceNetwork},
		{"v0.5.0", false, SourceNetwork},
		{"v0.4.0-rc1", false, SourceDev}, // prerelease build is not a release
		{"dev", false, SourceDev},
		{"v0.3.9", true, SourceNetwork},
	} {
		var st State
		r, err := c.Check(context.Background(), tt.current, &st)
		if err != nil {
			t.Fatal(err)
		}
		if r.Available != tt.avail || r.Source != tt.source {
			t.Errorf("%s: %+v", tt.current, r)
		}
	}
}

func TestCheckPrereleaseNotOffered(t *testing.T) {
	body := strings.Replace(string(golden(t)), `"prerelease": false`, `"prerelease": true`, 1)
	_, srv := newFake(t, []byte(body))
	var st State
	r, err := testClient(srv.URL).Check(context.Background(), "v0.3.0", &st)
	if err != nil || r.Available || st.Latest != "" {
		t.Fatalf("prerelease: %+v %+v %v", r, st, err)
	}
}

func TestCheckErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		err    error
	}{
		{"rate limited 403", 403, `{"message":"rate limit"}`, ErrRateLimited},
		{"rate limited 429", 429, ``, ErrRateLimited},
		{"no release", 404, `{"message":"Not Found"}`, ErrNoRelease},
		{"server error", 500, ``, ErrHTTP},
		{"malformed", 200, `{"tag_name": "v9.9.9", "html_url": "https://github.com/a/b", "assets": [{"name": "../x"}]}`, ErrBadRelease},
		{"not json", 200, `<html>`, ErrBadRelease},
		{"too large", 200, strings.Repeat(" ", MaxReleaseJSON+1), ErrTooLarge},
	}
	for _, tt := range tests {
		f, srv := newFake(t, []byte(tt.body))
		f.status = tt.status
		st := State{Latest: "v0.2.0", URL: "https://github.com/a/b/releases/tag/v0.2.0"}
		_, err := testClient(srv.URL).Check(context.Background(), "v0.3.0", &st)
		if !errors.Is(err, tt.err) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.err)
		}
		if len(err.Error()) > 300 {
			t.Errorf("%s: error repeats the answer: %d bytes", tt.name, len(err.Error()))
		}
		if st.Latest != "v0.2.0" || !st.LastCheck.IsZero() {
			t.Errorf("%s: state changed on error: %+v", tt.name, st)
		}
	}
}

func TestCheckRedirectToForeignHostRefused(t *testing.T) {
	_, evil := newFake(t, golden(t))
	f, srv := newFake(t, nil)
	f.redirect = "https://example.com/" + strings.TrimPrefix(evil.URL, "http://")
	var st State
	_, err := testClient(srv.URL).Check(context.Background(), "v0.3.0", &st)
	if !errors.Is(err, ErrBadHost) {
		t.Fatalf("redirect: %v", err)
	}
	// Without the test switch even a loopback URL is refused.
	f.redirect = ""
	c := testClient(srv.URL)
	insecureLoopback = false
	defer func() { insecureLoopback = true }()
	if _, err := c.Check(context.Background(), "v0.3.0", &st); !errors.Is(err, ErrBadHost) {
		t.Fatalf("http API without the test switch: %v", err)
	}
}

func TestCheckOfflineAndTimeout(t *testing.T) {
	_, srv := newFake(t, nil)
	srv.Close()
	var st State
	if _, err := testClient(srv.URL).Check(context.Background(), "v0.3.0", &st); err == nil {
		t.Fatal("offline: no error")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	_, err := testClient("https://api.github.com/repos/a/b/releases/latest").Check(ctx, "v0.3.0", &st)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	if !st.LastCheck.IsZero() {
		t.Fatal("state changed on error")
	}
}

// An ETag that would not fit the state file is forgotten; the check
// itself succeeds and the state can be saved.
func TestCheckLongETagForgotten(t *testing.T) {
	f, srv := newFake(t, golden(t))
	f.etag = `"` + strings.Repeat("e", MaxETag) + `"`
	var st State
	res, err := testClient(srv.URL).Check(context.Background(), "v0.3.0", &st)
	if err != nil || !res.Available {
		t.Fatalf("check: %+v %v", res, err)
	}
	if st.ETag != "" || st.Latest != "v0.4.0" {
		t.Fatalf("state: %+v", st)
	}
	if err := SaveState(t.TempDir(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	f.etag = `"short"`
	if _, err := testClient(srv.URL).Check(context.Background(), "v0.3.0", &st); err != nil || st.ETag != `"short"` {
		t.Fatalf("short etag: %q %v", st.ETag, err)
	}
}
