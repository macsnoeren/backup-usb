//go:build e2e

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

package e2e

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/update"
)

// The real binary (version e2e-test, a development build) checks a local
// release server through USB_BACKUP_FAKE_UPDATE_API and never offers an
// update to a development build; the JSON is well-formed.
func TestUpdateCheck(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(testutil.RepoRoot(), "internal", "update", "testdata", "release.json"))
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "usb-backup/e2e-test") {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	m := newMachine(t)
	env := append(m.env, "USB_BACKUP_FAKE_UPDATE_API="+srv.URL)

	r := cli(t, env, "", "update", "check", "--json")
	if r.code != 0 {
		t.Fatalf("update check: %+v", r)
	}
	var res struct {
		Current   string `json:"current"`
		Available bool   `json:"available"`
		Source    string `json:"source"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, r.stdout)
	}
	if res.Current != "e2e-test" || res.Available || res.Source != "dev" || hits != 1 {
		t.Fatalf("result: %+v hits=%d", res, hits)
	}
	// The state lives next to the log: on Windows in "logs" under the
	// settings folder, on Linux in the settings folder itself.
	if _, err := os.Stat(filepath.Join(config.Defaults().LogDir(m.cfgDir), update.StateFile)); err != nil {
		t.Fatalf("state file: %v", err)
	}

	r = cli(t, env, "", "update", "check")
	if r.code != 0 || !strings.Contains(r.stdout, "development build") || hits != 2 {
		t.Fatalf("text: %+v hits=%d", r, hits)
	}
	// Without the override the development build does not ask with --auto.
	r = cli(t, m.env, "", "update", "check", "--auto", "--json")
	if r.code != 0 || hits != 2 {
		t.Fatalf("auto: %+v hits=%d", r, hits)
	}
}
