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
	"reflect"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
)

func TestFields(t *testing.T) {
	fields := Fields()
	seen := map[string]int{}
	for _, f := range fields {
		seen[f.Key]++
	}
	for _, k := range config.Keys() {
		if seen[k] != 1 {
			t.Errorf("%s: %d fields", k, seen[k])
		}
	}
	if len(seen) != len(config.Keys())+2 {
		t.Errorf("%d fields for %d keys and two tasks", len(seen), len(config.Keys()))
	}
	// The kind fits the type of the setting.
	ct := reflect.TypeOf(config.Config{})
	byJSON := map[string]reflect.Kind{}
	for i := 0; i < ct.NumField(); i++ {
		name, _, _ := strings.Cut(ct.Field(i).Tag.Get("json"), ",")
		byJSON[name] = ct.Field(i).Type.Kind()
	}
	p := msg.Printer{Lang: msg.EN}
	defaults := config.Defaults()
	for _, f := range fields {
		if f.Key == TaskUSB || f.Key == TaskLogin {
			if f.Kind != FieldBool || p.T(f.Label) == f.Label {
				t.Errorf("%s: %+v", f.Key, f)
			}
			continue
		}
		want := map[FieldKind][]reflect.Kind{
			FieldText: {reflect.String, reflect.Int, reflect.Bool, reflect.Slice}, FieldNumber: {reflect.Int}, FieldBool: {reflect.Bool},
			FieldChoice: {reflect.String}, FieldList: {reflect.Slice}, FieldFolder: {reflect.String}, FieldSources: {reflect.Slice},
		}[f.Kind]
		if f.Advanced && f.Kind != FieldText {
			t.Errorf("%s: advanced fields are text", f.Key)
		}
		ok := false
		for _, k := range want {
			ok = ok || k == byJSON[f.Key]
		}
		if !ok {
			t.Errorf("%s: kind %d does not fit %v", f.Key, f.Kind, byJSON[f.Key])
		}
		if f.Advanced {
			continue
		}
		if f.Label != "gui.cfg."+f.Key || p.T(f.Label) == f.Label {
			t.Errorf("%s: label %q", f.Key, f.Label)
		}
		if f.Kind == FieldNumber && f.Max <= f.Min {
			t.Errorf("%s: range %d..%d", f.Key, f.Min, f.Max)
		}
		// Every choice is a valid value with a label.
		for _, c := range f.Choices {
			cfg := *defaults
			if _, _, err := cfg.Set(f.Key, c); err != nil {
				t.Errorf("%s = %s: %v", f.Key, c, err)
			}
			if err := cfg.Validate(config.ValidateOptions{SkipPathCheck: true}); err != nil && strings.Contains(err.Error(), f.Key+":") {
				t.Errorf("%s = %s: %v", f.Key, c, err)
			}
			if key := "gui.choice." + f.Key + "." + c; p.T(key) == key && !strings.HasPrefix(f.Key, "schedule") {
				t.Errorf("%s = %s: no label", f.Key, c)
			}
		}
	}
	groups := FormFields()
	if len(groups) != len(formGroups) {
		t.Fatalf("%d groups", len(groups))
	}
	for i, g := range groups {
		if len(g) == 0 {
			t.Errorf("group %s is empty", formGroups[i])
		}
		if p.T(formGroups[i]) == formGroups[i] {
			t.Errorf("group %s has no title", formGroups[i])
		}
	}
	adv := AdvancedKeys()
	for _, k := range []string{"targetFolder", "compressionLevel", "logLevel", "updateRepo", "language"} {
		found := false
		for _, a := range adv {
			found = found || a == k
		}
		if !found {
			t.Errorf("%s should be advanced", k)
		}
	}
}

func TestFieldFor(t *testing.T) {
	for _, tc := range []struct {
		msg string
		key string
		ok  bool
	}{
		{"keepPerDisk: must be 0 or more, not -1", "keepPerDisk", true},
		{"waitSeconds: 5000 is not between 0 and 3600\nlogKeep: 200 is not between 0 and 100", "waitSeconds", true},
		{"sources[1]: folder C:\\Nope does not exist", "sources", true},
		{"  copyPath: the copy folder is inside a source", "copyPath", true},
		{"unknown setting \"foo\"", "", false},
		{"nothing to do with settings: at all", "", false},
		{"", "", false},
	} {
		key, ok := FieldFor(tc.msg)
		if key != tc.key || ok != tc.ok {
			t.Errorf("%q: %q %v", tc.msg, key, ok)
		}
	}
}

func TestSourcesWithExclude(t *testing.T) {
	src := []config.Source{{Tag: "Data", Path: `C:\Data`}, {Tag: "Photos", Path: `C:\Photos`, Exclude: []string{"*.tmp"}}}
	got, ok := SourcesWithExclude(src, "Photos", []string{"*.raw", "cache/"})
	if !ok || got != `[{"tag":"Data","path":"C:\\Data"},{"tag":"Photos","path":"C:\\Photos","exclude":["*.raw","cache/"]}]` {
		t.Errorf("%v %s", ok, got)
	}
	if src[1].Exclude[0] != "*.tmp" {
		t.Error("the input changed")
	}
	if _, ok := SourcesWithExclude(src, "Nope", nil); ok {
		t.Error("unknown tag accepted")
	}
	if got, _ := SourcesWithExclude(src, "Photos", nil); !strings.HasSuffix(got, `"path":"C:\\Photos"}]`) {
		t.Errorf("cleared: %s", got)
	}
	if l := SplitList(" *.tmp, ,~$* ,"); len(l) != 2 || l[1] != "~$*" || ListText(l) != "*.tmp, ~$*" {
		t.Errorf("list: %q", l)
	}
	if SplitList("") != nil {
		t.Error("empty list")
	}
}

func TestGeneralLayout(t *testing.T) {
	for _, dpi := range []int{96, 144, 192} {
		w, h := SettingsLayout(theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi), dpi).Page.W, SettingsLayout(theme.Px(settingsWidth, dpi), theme.Px(settingsHeight, dpi), dpi).Page.H
		groups := GeneralLayout(w, h, dpi)
		if len(groups) != len(formGroups) {
			t.Fatalf("dpi %d: %d groups", dpi, len(groups))
		}
		rects := formRects(groups)
		for i, r := range rects {
			if r.X < 0 || r.Y < 0 || r.Right() > w || r.Bottom() > h || r.W <= 0 || r.H <= 0 {
				t.Errorf("dpi %d: rect %d %+v outside %dx%d", dpi, i, r, w, h)
			}
			for j := 0; j < i; j++ {
				if r.Overlaps(rects[j]) {
					t.Errorf("dpi %d: rects %d %+v and %d %+v overlap", dpi, i, r, j, rects[j])
				}
			}
		}
		// Every field of the form has a row with a control, except sources
		// (the list) and the folder (the buttons).
		fields := FormFields()
		for gi, g := range groups {
			keys := map[string]bool{}
			for _, r := range g.Rows {
				keys[r.Key] = true
			}
			for _, f := range fields[gi] {
				switch f.Kind {
				case FieldSources:
					if g.List.W == 0 || g.Add.W == 0 || g.Remove.W == 0 || g.Exclusions.W == 0 {
						t.Errorf("dpi %d: sources without list or buttons", dpi)
					}
				case FieldFolder:
					if !keys[f.Key] || g.Pick.W == 0 || g.Off.W == 0 {
						t.Errorf("dpi %d: folder without buttons", dpi)
					}
				default:
					if !keys[f.Key] {
						t.Errorf("dpi %d: %s has no row", dpi, f.Key)
					}
				}
			}
		}
		// The sources take the full width; the other groups stand in two
		// columns under them.
		if groups[0].Head.W != w || groups[1].Head.Y < groups[0].Exclusions.Bottom() {
			t.Errorf("dpi %d: sources not over the full width at the top", dpi)
		}
		if groups[3].Head.X <= groups[1].Head.Right() || groups[3].Head.Y != groups[1].Head.Y {
			t.Errorf("dpi %d: two columns expected under the sources", dpi)
		}
	}
}
