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

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/update"
)

type releaseServer struct {
	body   []byte
	status atomic.Int32
	hits   atomic.Int32
}

func (s *releaseServer) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.hits.Add(1)
	code := int(s.status.Load())
	if code == 0 {
		code = http.StatusOK
	}
	w.Header().Set("ETag", `"t1"`)
	w.WriteHeader(code)
	_, _ = w.Write(s.body)
}

func updateWorld(t *testing.T, version string) (*world, *releaseServer) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testutil.RepoRoot(), "internal", "update", "testdata", "release.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &releaseServer{body: data}
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)
	w := newWorld(t)
	w.updateAPI = hs.URL
	w.goos, w.goarch = "linux", "amd64" // the same hints on every runner
	old := Version
	Version = version
	t.Cleanup(func() { Version = old })
	return w, srv
}

func (w *world) checkJSON(t *testing.T, args ...string) update.Result {
	t.Helper()
	out, _ := w.mustRun(0, append([]string{"update", "check", "--json"}, args...)...)
	var r update.Result
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	return r
}

func TestUpdateCheckNewerAndState(t *testing.T) {
	w, srv := updateWorld(t, "v0.3.0")
	r := w.checkJSON(t)
	if !r.Available || r.Latest != "v0.4.0" || !r.Setup || r.Source != update.SourceNetwork {
		t.Fatalf("result: %+v", r)
	}
	st, err := update.LoadState(w.logDir()) // the state lives next to the log
	if err != nil || st.Latest != "v0.4.0" || st.ETag != `"t1"` {
		t.Fatalf("state: %+v %v", st, err)
	}
	// Text output names the version and the page.
	out, _ := w.mustRun(0, "update", "check")
	if !strings.Contains(out, "v0.4.0") || !strings.Contains(out, "releases/tag/v0.4.0") || !strings.Contains(out, "package manager") {
		t.Fatalf("text: %s", out)
	}
	w.goos, w.goarch = "windows", "amd64"
	if out, _ := w.mustRun(0, "update", "check"); !strings.Contains(out, "update download") {
		t.Fatalf("windows hint: %s", out)
	}
	w.goos, w.goarch = "windows", "arm64"
	if out, _ := w.mustRun(0, "update", "check"); !strings.Contains(out, "by hand") {
		t.Fatalf("arm64 hint: %s", out)
	}
	if srv.hits.Load() != 4 {
		t.Fatalf("hits = %d", srv.hits.Load())
	}
}

func TestUpdateCheckSameAndOlder(t *testing.T) {
	w, _ := updateWorld(t, "v0.4.0")
	if r := w.checkJSON(t); r.Available || r.Latest != "" {
		t.Fatalf("same: %+v", r)
	}
	if out, _ := w.mustRun(0, "update", "check"); !strings.Contains(out, "latest version") {
		t.Fatalf("text: %s", out)
	}
	Version = "v1.0.0"
	if r := w.checkJSON(t); r.Available {
		t.Fatalf("newer than the page: %+v", r)
	}
}

func TestUpdateCheckDevBuild(t *testing.T) {
	w, srv := updateWorld(t, "dev")
	r := w.checkJSON(t)
	if r.Available || r.Source != update.SourceDev {
		t.Fatalf("dev: %+v", r)
	}
	if out, _ := w.mustRun(0, "update", "check"); !strings.Contains(out, "development build") {
		t.Fatalf("text: %s", out)
	}
	// With --auto a development build never touches the network.
	before := srv.hits.Load()
	w.checkJSON(t, "--auto")
	if srv.hits.Load() != before {
		t.Fatal("dev build asked the network with --auto")
	}
}

func TestUpdateCheckAuto(t *testing.T) {
	w, srv := updateWorld(t, "v0.3.0")
	// Off: no network, no offer.
	w.cfgData["updateCheck"] = false
	w.writeConfig()
	r := w.checkJSON(t, "--auto")
	if r.Available || r.Source != update.SourceDisabled || srv.hits.Load() != 0 {
		t.Fatalf("disabled: %+v hits=%d", r, srv.hits.Load())
	}
	if out, _ := w.mustRun(0, "update", "check", "--auto"); !strings.Contains(out, "off") {
		t.Fatalf("text: %s", out)
	}

	// On: first check asks, the second within a day answers from memory.
	w.cfgData["updateCheck"] = true
	w.writeConfig()
	r = w.checkJSON(t, "--auto")
	if !r.Available || r.Source != update.SourceNetwork || srv.hits.Load() != 1 {
		t.Fatalf("first auto: %+v hits=%d", r, srv.hits.Load())
	}
	w.clock.Advance(23 * time.Hour)
	r = w.checkJSON(t, "--auto")
	if !r.Available || r.Source != update.SourceCache || srv.hits.Load() != 1 {
		t.Fatalf("cached auto: %+v hits=%d", r, srv.hits.Load())
	}
	w.clock.Advance(2 * time.Hour)
	r = w.checkJSON(t, "--auto")
	if r.Source != update.SourceNetwork || srv.hits.Load() != 2 {
		t.Fatalf("due auto: %+v hits=%d", r, srv.hits.Load())
	}
	// Without --auto a manual check always asks.
	w.checkJSON(t)
	if srv.hits.Load() != 3 {
		t.Fatalf("manual: hits=%d", srv.hits.Load())
	}
}

func TestUpdateCheckErrors(t *testing.T) {
	w, srv := updateWorld(t, "v0.3.0")
	// Rate limited: manual check fails with an I/O exit code, --auto is quiet.
	srv.status.Store(http.StatusForbidden)
	if code, _, errOut := w.run("update", "check"); code != ExitIO || !strings.Contains(errOut, "later") {
		t.Fatalf("403: exit %d %s", code, errOut)
	}
	r := w.checkJSON(t, "--auto")
	if r.Available || r.Source != update.SourceCache {
		t.Fatalf("quiet 403: %+v", r)
	}
	// A broken release page is an I/O error, like being offline.
	srv.status.Store(http.StatusInternalServerError)
	if code, _, errOut := w.run("update", "check"); code != ExitIO || !strings.Contains(errOut, "refused") {
		t.Fatalf("500: exit %d %s", code, errOut)
	}
	// A refused answer is a verification failure.
	srv.status.Store(http.StatusOK)
	srv.body = []byte(`{"tag_name":"v9.0.0","html_url":"https://evil.example/x"}`)
	if code, _, errOut := w.run("update", "check"); code != ExitVerify || !strings.Contains(errOut, "refused") {
		t.Fatalf("bad answer: exit %d %s", code, errOut)
	}
	// Offline: quiet with --auto and the remembered answer stays usable.
	srv.body, _ = os.ReadFile(filepath.Join(testutil.RepoRoot(), "internal", "update", "testdata", "release.json"))
	w.checkJSON(t)
	w.updateAPI = "http://127.0.0.1:1/closed"
	if code, _, _ := w.run("update", "check"); code != ExitIO {
		t.Fatalf("offline manual: exit %d", code)
	}
	w.clock.Advance(48 * time.Hour)
	r = w.checkJSON(t, "--auto")
	if !r.Available || r.Latest != "v0.4.0" || r.Source != update.SourceCache {
		t.Fatalf("offline auto: %+v", r)
	}
}

func TestUpdateCheckDamagedStateIgnored(t *testing.T) {
	w, _ := updateWorld(t, "v0.3.0")
	testutil.WriteFile(t, w.logDir(), update.StateFile, `{"latest":"v9.9.9","url":"https://evil.example/"}`)
	r := w.checkJSON(t, "--auto")
	if !r.Available || r.Latest != "v0.4.0" || r.URL != "https://github.com/macsnoeren/backup-usb/releases/tag/v0.4.0" {
		t.Fatalf("planted state used: %+v", r)
	}
}

func TestUpdateSkip(t *testing.T) {
	w, _ := updateWorld(t, "v0.3.0")
	if code, _, _ := w.run("update", "skip", "latest"); code != ExitUsage {
		t.Fatalf("bad version: exit %d", code)
	}
	if code, _, _ := w.run("update", "skip"); code != ExitUsage {
		t.Fatalf("no version: exit %d", code)
	}
	w.mustRun(0, "update", "skip", "0.4.0")
	r := w.checkJSON(t)
	if !r.Available || !r.Skipped {
		t.Fatalf("skipped: %+v", r)
	}
	if out, _ := w.mustRun(0, "update", "check"); !strings.Contains(out, "skipped") {
		t.Fatalf("text: %s", out)
	}
	w.mustRun(0, "update", "skip", "v0.3.5")
	if r := w.checkJSON(t); r.Skipped {
		t.Fatalf("other version skipped: %+v", r)
	}
}

func TestUpdateUsage(t *testing.T) {
	w, _ := updateWorld(t, "v0.3.0")
	if code, _, _ := w.run("update"); code != ExitUsage {
		t.Fatalf("no subcommand: exit %d", code)
	}
	if code, _, _ := w.run("update", "nope"); code != ExitUsage {
		t.Fatalf("unknown subcommand: exit %d", code)
	}
	if code, _, _ := w.run("update", "check", "extra"); code != ExitUsage {
		t.Fatalf("positional: exit %d", code)
	}
	if code, out, _ := w.run("help", "update"); code != 0 || !strings.Contains(out, "check") {
		t.Fatalf("help: %d %s", code, out)
	}
}

// --json-stream wraps the JSON result in a result event, like every
// command the window uses.
func TestUpdateCheckStream(t *testing.T) {
	w, _ := updateWorld(t, "v0.3.0")
	out, _ := w.mustRun(0, "update", "check", "--json-stream")
	var last StreamResult
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var r update.Result
	if last.Event != "result" || last.Code != 0 || json.Unmarshal(last.Report, &r) != nil || !r.Available {
		t.Fatalf("stream: %+v", last)
	}
}
