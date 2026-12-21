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

package gui

import (
	"strings"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/update"
)

func TestOfferUpdate(t *testing.T) {
	avail := update.Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, URL: "https://github.com/a/b/releases/tag/v0.4.0", Setup: true}
	skipped := avail
	skipped.Skipped = true
	none := update.Result{Current: "v0.4.0"}
	tests := []struct {
		name       string
		res        update.Result
		view       View
		busy, only bool
		shots      bool
		want       bool
	}{
		{"available, idle", avail, View{State: StateDone}, false, false, false, true},
		{"available, no disk", avail, View{State: StateNoDisk}, false, false, false, true},
		{"nothing newer", none, View{State: StateDone}, false, false, false, false},
		{"skipped", skipped, View{State: StateDone}, false, false, false, false},
		{"during backup", avail, View{State: StateBusy}, false, false, false, false},
		{"verifying", avail, View{State: StateVerifying}, false, false, false, false},
		{"job", avail, View{State: StateDone}, true, false, false, false},
		{"settings process", avail, View{State: StateDone}, false, true, false, false},
		{"screenshots", avail, View{State: StateDone}, false, false, true, false},
	}
	for _, tt := range tests {
		if got := OfferUpdate(tt.res, tt.view, tt.busy, tt.only, tt.shots); got != tt.want {
			t.Errorf("%s: OfferUpdate = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestBannerFor(t *testing.T) {
	p := msg.Printer{Lang: msg.EN}
	res := update.Result{Latest: "v0.4.0", Available: true, URL: "https://github.com/a/b/releases/tag/v0.4.0", Setup: true}
	b := BannerFor(p, res, true)
	if !strings.Contains(b.Text, "v0.4.0") || strings.Join(buttonNames(b), " ") != "install later skip whatsNew" {
		t.Errorf("install: %+v", b)
	}
	b = BannerFor(p, res, false)
	if strings.Join(buttonNames(b), " ") != "later skip whatsNew" || !strings.Contains(b.Text, "v0.4.0") {
		t.Errorf("manual: %+v", b)
	}
	res.URL = "http://github.com/a/b"
	if b := BannerFor(p, res, false); strings.Join(buttonNames(b), " ") != "later skip" {
		t.Errorf("bad page: %+v", b)
	}
	// Dutch texts exist too.
	if nl := BannerFor(msg.Printer{Lang: msg.NL}, res, true).Text; nl == b.Text || !strings.Contains(nl, "v0.4.0") {
		t.Errorf("nl: %q", nl)
	}
}

func buttonNames(b Banner) []string {
	var out []string
	for _, x := range b.Buttons {
		out = append(out, string(x))
	}
	return out
}

func TestReleasePageOK(t *testing.T) {
	for url, want := range map[string]bool{
		"https://github.com/a/b/releases/tag/v1":   true,
		"https://github.com/":                      true,
		"http://github.com/a":                      false,
		"https://api.github.com/x":                 false,
		"https://github.com.evil.example/x":        false,
		"https://evil.example/https://github.com/": false,
		"": false,
	} {
		if got := ReleasePageOK(url); got != want {
			t.Errorf("%q: %v", url, got)
		}
	}
}

func TestUpdateTexts(t *testing.T) {
	p := msg.Printer{Lang: msg.EN}
	if s := DownloadText(p, -1); !strings.Contains(s, "Downloading") {
		t.Error(s)
	}
	if s := DownloadText(p, 42); !strings.Contains(s, "42") {
		t.Error(s)
	}
	when := time.Date(2026, 12, 21, 9, 30, 0, 0, time.Local)
	if s := LastCheckText(p, update.Result{Current: "dev", Source: update.SourceDev}); !strings.Contains(s, "development") {
		t.Error(s)
	}
	if s := LastCheckText(p, update.Result{Current: "v0.3.0"}); !strings.Contains(s, "Not checked") {
		t.Error(s)
	}
	if s := LastCheckText(p, update.Result{Current: "v0.3.0", Checked: when}); !strings.Contains(s, "09:30") || !strings.Contains(s, "v0.3.0") {
		t.Error(s)
	}
	if s := LastCheckText(p, update.Result{Current: "v0.3.0", Latest: "v0.4.0", Available: true, Checked: when}); !strings.Contains(s, "v0.4.0") {
		t.Error(s)
	}
}
