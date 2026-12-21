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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := LoadState(dir)
	if err != nil || !st.LastCheck.IsZero() || st.Latest != "" {
		t.Fatalf("missing file: %+v %v", st, err)
	}
	want := State{
		LastCheck: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC),
		ETag:      `W/"abc"`,
		Latest:    "v0.4.0",
		URL:       "https://github.com/a/b/releases/tag/v0.4.0",
		Assets: []Asset{
			{Name: SetupName, URL: "https://github.com/a/b/releases/download/v0.4.0/" + SetupName, Size: 10},
			{Name: SumsName, URL: "https://github.com/a/b/releases/download/v0.4.0/" + SumsName, Size: 10},
			{Name: SumsSigName, URL: "https://github.com/a/b/releases/download/v0.4.0/" + SumsSigName, Size: 10},
		},
		SkipVersion: "v0.4.0",
	}
	if err := SaveState(dir, want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, StateFile+".part")); !errors.Is(err, os.ErrNotExist) {
		t.Error(".part left behind")
	}
	got, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.LastCheck.Equal(want.LastCheck) || got.ETag != want.ETag || got.Latest != want.Latest || got.URL != want.URL || got.SkipVersion != want.SkipVersion || len(got.Assets) != 3 {
		t.Errorf("round trip: %+v", got)
	}
	if !got.Setup() {
		t.Error("Setup() false with all three files")
	}
	got.Assets = got.Assets[:2]
	if got.Setup() {
		t.Error("Setup() true without the signature")
	}
}

func TestSaveStateCreatesFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	if err := SaveState(dir, State{LastCheck: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, StateFile)); err != nil {
		t.Fatal(err)
	}
}

// A damaged or implausible state file is ignored, never trusted.
func TestParseStateRefuses(t *testing.T) {
	good := `{"lastCheck":"2026-12-21T09:00:00Z","latest":"v0.4.0","url":"https://github.com/a/b/releases/tag/v0.4.0"}`
	tests := []struct{ name, data string }{
		{"garbage", "{"},
		{"array", "[]"},
		{"too large", good + strings.Repeat(" ", MaxStateSize)},
		{"bad version", strings.Replace(good, "v0.4.0", "latest", 1)},
		{"http page", strings.Replace(good, "https://github.com", "http://github.com", 1)},
		{"foreign page", strings.Replace(good, "github.com", "evil.example", 1)},
		{"page without version", `{"url":"https://github.com/a/b"}`},
		{"bad skip", `{"skipVersion":"x"}`},
		{"long etag", `{"etag":"` + strings.Repeat("e", 1025) + `"}`},
		{"asset with slash", strings.TrimSuffix(good, "}") + `,"assets":[{"name":"../x","browser_download_url":"https://github.com/a/b/x","size":1}]}`},
		{"asset foreign", strings.TrimSuffix(good, "}") + `,"assets":[{"Name":"x","URL":"https://evil.example/x","Size":1}]}`},
		{"asset negative", strings.TrimSuffix(good, "}") + `,"assets":[{"Name":"x","URL":"https://github.com/a/b/x","Size":-1}]}`},
	}
	for _, tt := range tests {
		if _, err := ParseState([]byte(tt.data)); !errors.Is(err, ErrBadState) {
			t.Errorf("%s: err = %v", tt.name, err)
		}
	}
	if _, err := ParseState([]byte(good)); err != nil {
		t.Errorf("good state refused: %v", err)
	}
	if _, err := ParseState([]byte(`{}`)); err != nil {
		t.Errorf("empty state refused: %v", err)
	}
}

func TestLoadStateIgnoresDamaged(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, StateFile), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(dir)
	if !errors.Is(err, ErrBadState) || st.Latest != "" {
		t.Fatalf("damaged: %+v %v", st, err)
	}
	// A folder or a symlink in its place is not a regular file.
	if err := os.Remove(filepath.Join(dir, StateFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, StateFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(dir); !errors.Is(err, ErrBadState) {
		t.Fatalf("folder: %v", err)
	}
}

func TestEvaluate(t *testing.T) {
	when := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	full := State{LastCheck: when, Latest: "v0.4.0", URL: "https://github.com/a/b/releases/tag/v0.4.0", Assets: []Asset{
		{Name: SetupName, URL: "https://github.com/a/b/x", Size: 1},
		{Name: SumsName, URL: "https://github.com/a/b/y", Size: 1},
		{Name: SumsSigName, URL: "https://github.com/a/b/z", Size: 1},
	}}
	tests := []struct {
		name    string
		current string
		st      State
		want    Result
	}{
		{"newer", "v0.3.0", full, Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, URL: full.URL, Setup: true, Checked: when, Source: SourceCache}},
		{"same", "v0.4.0", full, Result{Current: "v0.4.0", Checked: when, Source: SourceCache}},
		{"older release page", "v0.5.0", full, Result{Current: "v0.5.0", Checked: when, Source: SourceCache}},
		{"no v prefix", "0.3.0", full, Result{Current: "0.3.0", Latest: "v0.4.0", Available: true, URL: full.URL, Setup: true, Checked: when, Source: SourceCache}},
		{"dev build", "dev", full, Result{Current: "dev", Checked: when, Source: SourceDev}},
		{"dirty build", "v0.3.0-2-gabc-dirty", full, Result{Current: "v0.3.0-2-gabc-dirty", Checked: when, Source: SourceDev}},
		{"e2e build", "e2e-test", full, Result{Current: "e2e-test", Checked: when, Source: SourceDev}},
		{"nothing known", "v0.3.0", State{}, Result{Current: "v0.3.0", Source: SourceCache}},
		{"skipped", "v0.3.0", func() State { s := full; s.SkipVersion = "v0.4.0"; return s }(), Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, Skipped: true, URL: full.URL, Setup: true, Checked: when, Source: SourceCache}},
		{"skip other", "v0.3.0", func() State { s := full; s.SkipVersion = "v0.3.5"; return s }(), Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, URL: full.URL, Setup: true, Checked: when, Source: SourceCache}},
		{"no setup", "v0.3.0", func() State { s := full; s.Assets = nil; return s }(), Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, URL: full.URL, Checked: when, Source: SourceCache}},
	}
	for _, tt := range tests {
		got := Evaluate(tt.current, tt.st, SourceCache)
		if got != tt.want {
			t.Errorf("%s:\n got %+v\nwant %+v", tt.name, got, tt.want)
		}
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		last time.Time
		want bool
	}{
		{"never", time.Time{}, true},
		{"just now", now.Add(-time.Minute), false},
		{"23 h", now.Add(-23 * time.Hour), false},
		{"24 h", now.Add(-AutoInterval), true},
		{"days", now.Add(-72 * time.Hour), true},
		{"clock went back", now.Add(48 * time.Hour), true},
		{"slightly ahead", now.Add(10 * time.Minute), false},
	}
	for _, tt := range tests {
		if got := Due(State{LastCheck: tt.last}, now); got != tt.want {
			t.Errorf("%s: Due = %v, want %v", tt.name, got, tt.want)
		}
	}
}
