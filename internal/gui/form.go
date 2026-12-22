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
	"encoding/json"
	"strings"

	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/week"
)

// FieldKind is the control a setting gets on the General page.
type FieldKind int

// The kinds.
const (
	FieldText    FieldKind = iota // an edit
	FieldNumber                   // an edit with an up-down
	FieldBool                     // a check box
	FieldChoice                   // a drop-down list of Choices
	FieldList                     // an edit with comma separated items
	FieldFolder                   // a folder with Choose and Off buttons
	FieldSources                  // the sources list
)

// Field is one setting on a form: where it stands and what control it
// gets. Advanced fields stand only in the raw list of the Advanced page.
type Field struct {
	Key      string // the setting, or usbTask and loginTask for the two scheduled tasks
	Label    string // the message key of its label
	Group    string // the message key of its group
	Kind     FieldKind
	Min, Max int      // for FieldNumber
	Choices  []string // for FieldChoice: the values; the label is gui.choice.<key>.<value>
	Advanced bool
}

// The two scheduled tasks on the form, which are not settings: the backup
// on insert and the hidden start at login.
const (
	TaskUSB   = "usbTask"
	TaskLogin = "loginTask"
)

// The groups of the General page, in order.
var formGroups = []string{"gui.group.sources", "gui.group.schedule", "gui.group.notify", "gui.group.retention", "gui.group.disks", "gui.group.copy"}

// Fields lists every setting once: the ones of the General page with
// their group and control, the rest as Advanced.
func Fields() []Field {
	const noMax = 1_000_000
	form := []Field{
		{Key: "sources", Group: "gui.group.sources", Kind: FieldSources},
		{Key: "exclude", Group: "gui.group.sources", Kind: FieldList},
		{Key: "schedule", Group: "gui.group.schedule", Kind: FieldChoice, Choices: scheduleValues()},
		{Key: "rotation", Group: "gui.group.schedule", Kind: FieldChoice, Choices: []string{string(week.InTurn), string(week.Any)}},
		{Key: "minIntervalHours", Group: "gui.group.schedule", Kind: FieldNumber, Max: noMax},
		{Key: "duplicateGuardMinutes", Group: "gui.group.schedule", Kind: FieldNumber, Max: noMax},
		{Key: "notify", Group: "gui.group.notify", Kind: FieldChoice, Choices: []string{config.NotifyAlways, config.NotifyProblems, config.NotifyNever}},
		{Key: "trayIcon", Group: "gui.group.notify", Kind: FieldBool},
		{Key: TaskLogin, Label: "gui.startAtLogin", Group: "gui.group.notify", Kind: FieldBool},
		{Key: "keepPerDisk", Group: "gui.group.retention", Kind: FieldNumber, Max: noMax},
		{Key: "keepMinDays", Group: "gui.group.retention", Kind: FieldNumber, Max: noMax},
		{Key: "freeSpaceAction", Group: "gui.group.retention", Kind: FieldChoice, Choices: []string{config.FreeSpaceStop, config.FreeSpaceDeleteOldest}},
		{Key: "ejectAfter", Group: "gui.group.disks", Kind: FieldBool},
		{Key: TaskUSB, Label: "gui.usbTrigger", Group: "gui.group.disks", Kind: FieldBool},
		// requireHardwareSerial and waitSeconds are for experts: Advanced.
		{Key: "copyPath", Group: "gui.group.copy", Kind: FieldFolder},
		{Key: "copyKeep", Group: "gui.group.copy", Kind: FieldNumber, Max: noMax},
		{Key: "copyKeepMinDays", Group: "gui.group.copy", Kind: FieldNumber, Max: noMax},
	}
	onForm := map[string]bool{}
	for i, f := range form {
		onForm[f.Key] = true
		if f.Label == "" {
			form[i].Label = "gui.cfg." + f.Key
		}
	}
	for _, k := range config.Keys() {
		if !onForm[k] {
			form = append(form, Field{Key: k, Kind: FieldText, Advanced: true})
		}
	}
	return form
}

func scheduleValues() []string {
	var out []string
	for _, s := range week.Schedules() {
		out = append(out, string(s))
	}
	return out
}

// FormFields are the fields of the General page, by group in form order.
func FormFields() [][]Field {
	out := make([][]Field, len(formGroups))
	for _, f := range Fields() {
		if f.Advanced {
			continue
		}
		for i, g := range formGroups {
			if f.Group == g {
				out[i] = append(out[i], f)
			}
		}
	}
	return out
}

// AdvancedKeys are the settings of the raw list.
func AdvancedKeys() []string {
	var out []string
	for _, f := range Fields() {
		if f.Advanced {
			out = append(out, f.Key)
		}
	}
	return out
}

// FieldFor finds the setting a validation message is about: Validate
// writes "key: what is wrong", one per line; config set echoes that.
func FieldFor(message string) (key string, ok bool) {
	known := map[string]bool{}
	for _, k := range config.Keys() {
		known[k] = true
	}
	for _, line := range strings.Split(message, "\n") {
		k, _, found := strings.Cut(strings.TrimSpace(line), ":")
		k = strings.TrimSpace(k)
		if i := strings.Index(k, "["); i > 0 { // sources[2]
			k = k[:i]
		}
		if found && known[k] {
			return k, true
		}
	}
	return "", false
}

// SourcesWithExclude returns the sources as JSON for "config set sources"
// with the exclusions of one source replaced; ok is false when the tag is
// not there.
func SourcesWithExclude(sources []config.Source, tag string, exclude []string) (string, bool) {
	out := make([]config.Source, len(sources))
	found := false
	for i, s := range sources {
		out[i] = s
		if s.Tag == tag {
			out[i].Exclude = exclude
			found = true
		}
	}
	if !found {
		return "", false
	}
	data, err := json.Marshal(out)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// SplitList turns comma separated text into items, and ListText back.
func SplitList(text string) []string {
	var out []string
	for _, p := range strings.Split(text, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ListText is the comma separated form of a list.
func ListText(items []string) string { return strings.Join(items, ", ") }

// Sizes of the General form at 96 DPI.
const (
	formLabelWidth = 150
	formRowHeight  = 28
	formBoolHeight = 30 // a check box may wrap to two lines (BS_MULTILINE)
	formHeadHeight = 24
	formGap        = 12
	formSourcesH   = 96
)

// FormRow is one field: its label and its control.
type FormRow struct {
	Key         string
	Label, Ctrl Rect
}

// FormGroup is one group: a heading and its rows; the sources group has
// the list and its buttons, the copy group the folder's buttons.
type FormGroup struct {
	Title string
	Head  Rect
	Rows  []FormRow
	// Sources: the list and Add, Remove and Exclusions under it.
	List, Add, Remove, Exclusions Rect
	// Copy: the folder's name and the Choose and Off buttons.
	Pick, Off Rect
}

// GeneralLayout lays the General page out in two columns: sources,
// schedule and notifications left; retention, disks and copy right.
func GeneralLayout(w, h, dpi int) []FormGroup {
	px := func(v int) int { return theme.Px(v, dpi) }
	_ = h
	gap := px(formGap)
	colW := (w - gap) / 2
	groups := FormFields()
	out := make([]FormGroup, len(groups))
	// The source folders take the full width (long paths); the other
	// groups stand in two columns under them.
	top := 0
	for col, idx := range [][]int{{0}, {1, 2}, {3, 4, 5}} {
		x, y, width := 0, top, w
		if col > 0 {
			x, width = (col-1)*(colW+gap), colW
		}
		for _, gi := range idx {
			g := FormGroup{Title: formGroups[gi], Head: Rect{x, y, width, px(formHeadHeight)}}
			y += px(formHeadHeight) + px(4)
			for _, f := range groups[gi] {
				switch f.Kind {
				case FieldSources:
					g.List = Rect{x, y, width, px(formSourcesH)}
					y += px(formSourcesH) + px(6)
					bw := px(130)
					g.Add = Rect{x, y, bw, px(24)}
					g.Remove = Rect{x + bw + px(6), y, bw, px(24)}
					g.Exclusions = Rect{x + 2*(bw+px(6)), y, bw, px(24)}
					y += px(24) + px(6)
				case FieldFolder:
					row := FormRow{Key: f.Key, Label: Rect{x, y + px(4), width, px(20)}}
					y += px(24)
					bw := (width - px(6)) / 2
					g.Pick = Rect{x, y, bw, px(24)}
					g.Off = Rect{x + bw + px(6), y, bw, px(24)}
					g.Rows = append(g.Rows, row)
					y += px(24) + px(6)
				case FieldBool:
					g.Rows = append(g.Rows, FormRow{Key: f.Key, Ctrl: Rect{x, y, width, px(formBoolHeight)}})
					y += px(formBoolHeight) + px(2)
				default:
					lw := px(formLabelWidth)
					cw := width - lw - px(6)
					if f.Kind == FieldNumber {
						// A number field is narrow; its label, often long
						// ("Never delete younger than (days)"), gets the rest.
						cw = px(80)
						lw = width - cw - px(6)
					}
					g.Rows = append(g.Rows, FormRow{Key: f.Key, Label: Rect{x, y + px(4), lw, px(20)}, Ctrl: Rect{x + lw + px(6), y, cw, px(24)}})
					y += px(formRowHeight)
				}
			}
			y += gap
			out[gi] = g
		}
		if col == 0 {
			top = y
		}
	}
	return out
}

// formRects lists every rectangle of a layout, for the tests.
func formRects(groups []FormGroup) []Rect {
	var out []Rect
	for _, g := range groups {
		out = append(out, g.Head)
		for _, r := range g.Rows {
			if r.Label.W > 0 {
				out = append(out, r.Label)
			}
			if r.Ctrl.W > 0 {
				out = append(out, r.Ctrl)
			}
		}
		for _, r := range []Rect{g.List, g.Add, g.Remove, g.Exclusions, g.Pick, g.Off} {
			if r.W > 0 {
				out = append(out, r)
			}
		}
	}
	return out
}
