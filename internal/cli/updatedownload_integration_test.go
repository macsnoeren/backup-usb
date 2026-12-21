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
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/sign"
	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/update"
)

// fullRelease serves the release description and its files from one
// local server, like api.github.com and github.com would.
type fullRelease struct {
	setup, sums, sig []byte
	url              string
	serveSetup       []byte
}

func (r *fullRelease) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch req.URL.Path {
	case "/latest":
		rel := map[string]any{
			"tag_name": "v0.4.0", "html_url": "https://github.com/a/b/releases/tag/v0.4.0",
			"assets": []map[string]any{
				{"name": update.SetupName, "size": len(r.setup), "browser_download_url": r.url + "/" + update.SetupName},
				{"name": update.SumsName, "size": len(r.sums), "browser_download_url": r.url + "/" + update.SumsName},
				{"name": update.SumsSigName, "size": len(r.sig), "browser_download_url": r.url + "/" + update.SumsSigName},
			},
		}
		_ = json.NewEncoder(w).Encode(rel)
	case "/" + update.SetupName:
		body := r.setup
		if r.serveSetup != nil {
			body = r.serveSetup
		}
		_, _ = w.Write(body)
	case "/" + update.SumsName:
		_, _ = w.Write(r.sums)
	case "/" + update.SumsSigName:
		_, _ = w.Write(r.sig)
	default:
		http.NotFound(w, req)
	}
}

func downloadWorld(t *testing.T) (*world, *fullRelease, string) {
	t.Helper()
	priv := ed25519.NewKeyFromSeed(testutil.TestSigningSeed(t, "signing"))
	pub := priv.Public().(ed25519.PublicKey)
	setup := []byte(strings.Repeat("MZ", 50000))
	sum := sha256.Sum256(setup)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + update.SetupName + "\n")
	sig, err := sign.SigFile(priv, sign.PurposeRelease, sums)
	if err != nil {
		t.Fatal(err)
	}
	r := &fullRelease{setup: setup, sums: sums, sig: sig}
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	r.url = srv.URL

	old := update.PublicKeys
	update.PublicKeys = []string{hex.EncodeToString(pub)}
	oldV := Version
	Version = "v0.3.0"
	t.Cleanup(func() { update.PublicKeys = old; Version = oldV })

	w := newWorld(t)
	w.updateAPI = srv.URL + "/latest"
	w.goos, w.goarch = "windows", "amd64"
	dir := filepath.Join(t.TempDir(), "updates")
	return w, r, dir
}

func TestUpdateDownloadGood(t *testing.T) {
	w, r, dir := downloadWorld(t)
	env := w.env()
	env.UpdateDir = dir
	code, out, errOut := run(t, env, "update", "download", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	var got update.Downloaded
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	want := filepath.Join(dir, "USB-Backup-Setup-v0.4.0.exe")
	if got.Version != "v0.4.0" || got.Path != want || got.Size != int64(len(r.setup)) {
		t.Fatalf("result: %+v", got)
	}
	data, err := os.ReadFile(want)
	if err != nil || string(data) != string(r.setup) {
		t.Fatalf("file: %v", err)
	}
	// Text form.
	env = w.env()
	env.UpdateDir = dir
	if code, out, _ := run(t, env, "update", "download"); code != 0 || !strings.Contains(out, want) {
		t.Fatalf("text: %d %s", code, out)
	}
}

func TestUpdateDownloadStream(t *testing.T) {
	w, _, dir := downloadWorld(t)
	env := w.env()
	env.UpdateDir = dir
	code, out, _ := run(t, env, "update", "download", "--json-stream")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var states, progress int
	var last StreamResult
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var ev struct {
			Event string `json:"event"`
			State string `json:"state"`
			Pct   int    `json:"pct"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		switch ev.Event {
		case "state":
			if ev.State == "downloading" {
				states++
			}
		case "progress":
			progress++
		case "result":
			_ = json.Unmarshal([]byte(line), &last)
		}
	}
	var got update.Downloaded
	if states != 1 || progress == 0 || last.Code != 0 || json.Unmarshal(last.Report, &got) != nil || got.SHA256 == "" {
		t.Fatalf("stream: states=%d progress=%d result=%+v\n%s", states, progress, last, out)
	}
}

func TestUpdateDownloadWrongHash(t *testing.T) {
	w, r, dir := downloadWorld(t)
	r.serveSetup = append([]byte("XX"), r.setup[2:]...)
	env := w.env()
	env.UpdateDir = dir
	code, _, errOut := run(t, env, "update", "download")
	if code != ExitVerify || !strings.Contains(errOut, "nothing was installed") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestUpdateDownloadBadSignature(t *testing.T) {
	w, r, dir := downloadWorld(t)
	r.sig = []byte("Zm9v\n")
	env := w.env()
	env.UpdateDir = dir
	if code, _, errOut := run(t, env, "update", "download"); code != ExitVerify || !strings.Contains(errOut, "release key") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
}

func TestUpdateDownloadManualPlatforms(t *testing.T) {
	w, _, dir := downloadWorld(t)
	for _, p := range [][2]string{{"linux", "amd64"}, {"windows", "arm64"}} {
		w.goos, w.goarch = p[0], p[1]
		env := w.env()
		env.UpdateDir = dir
		code, out, _ := run(t, env, "update", "download", "--json")
		if code != 0 || !strings.Contains(out, `"manual": true`) || !strings.Contains(out, "releases/tag/v0.4.0") {
			t.Fatalf("%v: %d %s", p, code, out)
		}
		if code, out, _ := run(t, env, "update", "download"); code != 0 || !strings.Contains(out, "yourself") {
			t.Fatalf("%v text: %d %s", p, code, out)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("something downloaded on an unsupported platform")
	}
}

func TestUpdateDownloadNothingNewer(t *testing.T) {
	w, _, dir := downloadWorld(t)
	Version = "v0.4.0"
	env := w.env()
	env.UpdateDir = dir
	code, out, _ := run(t, env, "update", "download", "--json")
	if code != 0 || !strings.Contains(out, `"available": false`) {
		t.Fatalf("%d %s", code, out)
	}
	Version = "dev"
	if code, out, _ := run(t, env, "update", "download"); code != 0 || !strings.Contains(out, "development build") {
		t.Fatalf("dev: %d %s", code, out)
	}
}

func TestUpdateDownloadNoSetupInRelease(t *testing.T) {
	w, _, dir := downloadWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(wr http.ResponseWriter, req *http.Request) {
		fmt.Fprint(wr, `{"tag_name":"v0.4.0","html_url":"https://github.com/a/b/releases/tag/v0.4.0","assets":[]}`)
	}))
	defer srv.Close()
	w.updateAPI = srv.URL
	env := w.env()
	env.UpdateDir = dir
	if code, out, _ := run(t, env, "update", "download", "--json"); code != 0 || !strings.Contains(out, `"manual": true`) {
		t.Fatalf("%d %s", code, out)
	}
}
