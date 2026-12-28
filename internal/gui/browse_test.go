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
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/archive"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
)

func TestBreadcrumb(t *testing.T) {
	for _, tc := range []struct {
		folder string
		want   []Crumb
	}{
		{"", []Crumb{{Name: "Data"}}},
		{"/", []Crumb{{Name: "Data"}}},
		{"a", []Crumb{{Name: "Data"}, {"a", "a"}}},
		{"a/b/c", []Crumb{{Name: "Data"}, {"a", "a"}, {"b", "a/b"}, {"c", "a/b/c"}}},
		{`a\b/`, []Crumb{{Name: "Data"}, {"a", "a"}, {"b", "a/b"}}},
	} {
		if got := Breadcrumb("Data", tc.folder); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %+v", tc.folder, got)
		}
	}
}

func TestPlaceCrumbs(t *testing.T) {
	measure := func(s string) int { return 7 * len([]rune(s)) }
	const gap, pad = 4, 10
	area := Rect{272, 0, 448, 24}
	long := strings.Repeat("x", 100)
	for _, tc := range []struct {
		folder string
		names  []string
		dots   string // the folder "…" opens
	}{
		{"", []string{"Data"}, ""},
		{"Boekhouding/Facturen 2026", []string{"Data", "Boekhouding", "Facturen 2026"}, ""},
		{"Persoonlijke documenten/Verzekeringen/Woonhuis/Correspondentie 2026", []string{"Data", "…", "Verzekeringen", "Woonhuis", "Correspondentie 2026"}, "Persoonlijke documenten"},
		{"Persoonlijke documenten/Verzekeringen en hypotheken/Woonhuis/Correspondentie 2026", []string{"Data", "…", "Woonhuis", "Correspondentie 2026"}, "Persoonlijke documenten/Verzekeringen en hypotheken"},
		{"1/2/3/4/5/6/7/8", []string{"Data", "…", "3", "4", "5", "6", "7", "8"}, "1/2"},
		{"a/" + long, []string{"…", ""}, "a"},
		{long, []string{"…", ""}, ""},
	} {
		crumbs := Breadcrumb("Data", tc.folder)
		got := PlaceCrumbs(crumbs, area, gap, pad, maxCrumbs, measure)
		if len(got) != len(tc.names) || len(got) > maxCrumbs {
			t.Errorf("%.40q: %+v", tc.folder, got)
			continue
		}
		x := area.X
		for i, c := range got {
			if tc.names[i] != "" && c.Name != tc.names[i] {
				t.Errorf("%.40q: crumb %d is %q", tc.folder, i, c.Name)
			}
			if c.Name == "…" && c.Path != tc.dots {
				t.Errorf("%.40q: … opens %q", tc.folder, c.Path)
			}
			if c.Rect.W < measure(c.Name)+2*pad || c.Rect.X != x || c.Rect.Right() > area.Right() {
				t.Errorf("%.40q: text %q does not fit %+v", tc.folder, c.Name, c.Rect)
			}
			x = c.Rect.Right() + gap
		}
		if last := got[len(got)-1]; last.Path != tc.folder {
			t.Errorf("%.40q: the last crumb opens %q", tc.folder, last.Path)
		}
	}
	if PlaceCrumbs(nil, area, gap, pad, maxCrumbs, measure) != nil {
		t.Error("crumbs of nothing")
	}
}

func TestRowName(t *testing.T) {
	for _, tc := range []struct {
		e      app.ListEntry
		folder string
		search bool
		want   string
	}{
		{app.ListEntry{Path: "a/b/c.txt"}, "a/b", false, "c.txt"},
		{app.ListEntry{Path: "a/b/sub", Dir: true}, "a/b", false, "sub/"},
		{app.ListEntry{Path: "top.txt"}, "", false, "top.txt"},
		{app.ListEntry{Path: "a/b/c.txt"}, "a/b", true, "a/b/c.txt"},
	} {
		if got := RowName(tc.e, tc.folder, tc.search); got != tc.want {
			t.Errorf("%+v: %q", tc, got)
		}
	}
}

func TestTreeFromAndSelection(t *testing.T) {
	entries := []app.ListEntry{
		{Path: "readme.txt", Size: 3},
		{Path: "Zeta", Dir: true},
		{Path: "alpha/", Dir: true},
		{Path: "docs/Beta", Dir: true},
	}
	want := []TreeNode{{"alpha", "alpha"}, {"Beta", "docs/Beta"}, {"Zeta", "Zeta"}}
	if got := TreeFrom(entries); !reflect.DeepEqual(got, want) {
		t.Errorf("tree: %+v", got)
	}
	if TreeFrom(nil) != nil {
		t.Error("tree of nothing")
	}
	items := []ListItem{{Path: "a", Selected: true}, {Path: "b", Checked: true}, {Path: "c", Checked: true, Selected: true}, {Path: "d"}}
	if got := Selection(items); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Errorf("checked: %v", got)
	}
	if got := Selection(items[:1]); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("selected: %v", got)
	}
	if Selection(nil) != nil || Selection([]ListItem{{Path: "d"}}) != nil {
		t.Error("nothing chosen")
	}
	if got := FilterEntries(entries, " BET", "", false); len(got) != 1 || got[0].Path != "docs/Beta" {
		t.Errorf("filter: %+v", got)
	}
	if got := FilterEntries(entries, "", "", false); len(got) != len(entries) {
		t.Errorf("empty filter: %d", len(got))
	}
	// The name of the open folder itself does not count: every row has it.
	inDocs := []app.ListEntry{{Path: "docs/a.txt"}, {Path: "docs/docs.txt"}}
	if got := FilterEntries(inDocs, "docs", "docs", false); len(got) != 1 || got[0].Path != "docs/docs.txt" {
		t.Errorf("filter in a folder: %+v", got)
	}
}

func TestRestoreFiles(t *testing.T) {
	items := []ListItem{{Path: "docs", Dir: true, Checked: true}, {Path: "a.txt", Checked: true}, {Path: "b.txt", Selected: true}}
	for _, tc := range []struct {
		name   string
		scope  RestoreScope
		folder string
		items  []ListItem
		want   []string
		ok     bool
		ask    bool
	}{
		{"ticked", ScopeSelected, "", items, []string{"--file", "docs", "--file", "a.txt"}, true, true},
		{"one file", ScopeSelected, "x", items[2:], []string{"--file", "b.txt"}, true, false},
		{"nothing ticked", ScopeSelected, "x", []ListItem{{Path: "docs", Dir: true}}, nil, false, false},
		{"open folder", ScopeFolder, "docs/2026", items, []string{"--file", "docs/2026"}, true, true},
		{"top folder", ScopeFolder, "", nil, nil, true, true},
		{"everything", ScopeAll, "docs/2026", items, nil, true, true},
	} {
		got, ok := RestoreFiles(tc.scope, tc.folder, tc.items)
		if !reflect.DeepEqual(got, tc.want) || ok != tc.ok {
			t.Errorf("%s: %v %v", tc.name, got, ok)
		}
		if ask := AskOriginal(tc.scope, tc.items); ask != tc.ask {
			t.Errorf("%s: ask %v", tc.name, ask)
		}
	}
	if len(ScopeKeys) != int(ScopeAll)+1 {
		t.Errorf("texts: %v", ScopeKeys)
	}
}

func TestRestoredText(t *testing.T) {
	p := msg.Printer{Lang: msg.EN}
	rep := app.RestoreReport{Files: 12, Destination: `D:\Test`}
	plain := RestoredText(p, rep)
	if !strings.Contains(plain, "12 files restored to D:\\Test") || !strings.Contains(plain, "SHA-256") || strings.Count(plain, "\n") != 1 {
		t.Errorf("plain: %q", plain)
	}
	rep.RenamedCount, rep.SkippedCount, rep.FailedCount = 1, maxSkippedShown+2, 1
	rep.Failed = []archive.Skipped{{Path: "bad\n\u202Egpj.exe", Reason: "why"}}
	for i := 0; i < maxSkippedShown+2; i++ {
		rep.Skipped = append(rep.Skipped, archive.Skipped{Path: fmt.Sprintf("link%d", i), Reason: "why"})
	}
	full := RestoredText(p, rep)
	if !strings.Contains(full, "1 of them already existed") || !strings.Contains(full, "7 could not be restored") || !strings.Contains(full, "link4 (why)") || strings.Contains(full, "link5") || !strings.HasSuffix(full, "…") {
		t.Errorf("full: %q", full)
	}
	if !strings.Contains(full, "1 are damaged") || !strings.Contains(full, "\nbad\uFFFD\uFFFDgpj.exe\n") {
		t.Errorf("damaged: %q", full)
	}
	if got := []rune(showPath(strings.Repeat("x", 5000) + "/name.txt")); len(got) != maxPathShown || !strings.HasSuffix(string(got), "/name.txt") {
		t.Errorf("long path: %q", string(got))
	}
}

func TestOnlyDamaged(t *testing.T) {
	for _, tc := range []struct {
		ev     Event
		failed int
		want   bool
	}{
		{Event{Event: "error", Code: 12}, 2, true},
		{Event{Event: "error", Code: 13}, 1, true},
		{Event{Event: "error", Code: 13}, 0, false}, // the password
		{Event{Event: "error", Code: 11}, 3, false}, // stopped, for example a full disk
		{Event{Event: "result"}, 0, false},
	} {
		if got := OnlyDamaged(tc.ev, app.RestoreReport{FailedCount: tc.failed}); got != tc.want {
			t.Errorf("%+v with %d: %v", tc.ev, tc.failed, got)
		}
	}
}

func TestSizeText(t *testing.T) {
	en, nl := msg.Printer{Lang: msg.EN}, msg.Printer{Lang: msg.NL}
	for _, tc := range []struct {
		e      app.ListEntry
		en, nl string
	}{
		{app.ListEntry{Dir: true, Size: 2048, Files: 12}, "2.0 KiB, 12 files", "2.0 KiB, 12 bestanden"},
		{app.ListEntry{Dir: true, Size: 5, Files: 1}, "5 B, 1 file", "5 B, 1 bestand"},
		{app.ListEntry{Dir: true}, "empty folder", "lege map"},
		{app.ListEntry{}, "empty file", "leeg bestand"},
		{app.ListEntry{Size: 1536}, "1.5 KiB", "1.5 KiB"},
	} {
		if a, b := SizeText(en, tc.e), SizeText(nl, tc.e); a != tc.en || b != tc.nl {
			t.Errorf("%+v: %q, %q", tc.e, a, b)
		}
	}
	for _, dpi := range []int{96, 144, 192} {
		w := theme.Px(448, dpi)
		c := fileColumns(w, dpi)
		// The widths that the screenshots need for "letter-insurance.docx",
		// "700.0 MiB, 1284 files" and a date with the time.
		if len(c) != 3 || c[0] < theme.Px(160, dpi) || c[1] < theme.Px(138, dpi) || c[2] < theme.Px(118, dpi) || c[0]+c[1]+c[2] >= w {
			t.Errorf("dpi %d: columns %v of %d", dpi, c, w)
		}
	}
}

func TestRestoreLayout(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		page := SettingsLayout(theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi), dpi).Page
		r := RestoreLayout(page.W, page.H, dpi)
		rects := r.all()
		for i, rc := range rects {
			if rc.X < 0 || rc.Y < 0 || rc.Right() > page.W || rc.Bottom() > page.H || rc.W <= 0 || rc.H <= 0 {
				t.Errorf("dpi %d: rect %d %+v outside %dx%d", dpi, i, rc, page.W, page.H)
			}
			for j := 0; j < i; j++ {
				if rc.Overlaps(rects[j]) {
					t.Errorf("dpi %d: %d %+v overlaps %d %+v", dpi, i, rc, j, rects[j])
				}
			}
		}
		if r.Crumbs.W < theme.Px(440, dpi) || r.Tree.H < theme.Px(150, dpi) || r.Files.H < theme.Px(300, dpi) {
			t.Errorf("dpi %d: crumbs %+v, tree %+v, files %+v", dpi, r.Crumbs, r.Tree, r.Files)
		}
	}
}
