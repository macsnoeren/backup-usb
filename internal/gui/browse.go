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
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/macsnoeren/backup-usb/internal/app"
	"github.com/macsnoeren/backup-usb/internal/archive"
	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/msg"
)

// Crumb is one step of the breadcrumb: the source tag, then each folder.
type Crumb struct {
	Name string
	Path string // the folder in the backup; "" is the top
}

// Breadcrumb splits a folder in a backup into crumbs, the tag first.
func Breadcrumb(tag, folder string) []Crumb {
	out := []Crumb{{Name: tag}}
	folder = strings.Trim(strings.ReplaceAll(folder, `\`, "/"), "/")
	if folder == "" {
		return out
	}
	full := ""
	for _, part := range strings.Split(folder, "/") {
		if part == "" {
			continue
		}
		if full != "" {
			full += "/"
		}
		full += part
		out = append(out, Crumb{Name: part, Path: full})
	}
	return out
}

// maxCrumbs is how many crumbs the page shows; deeper paths start with "…".
const maxCrumbs = 6

// VisibleCrumbs keeps the last n crumbs; when some are cut the first
// shown is "…" for the one before it.
func VisibleCrumbs(crumbs []Crumb, n int) []Crumb {
	if n <= 0 || len(crumbs) <= n {
		return crumbs
	}
	out := append([]Crumb{}, crumbs[len(crumbs)-n:]...)
	out[0] = Crumb{Name: "…", Path: out[0].Path}
	return out
}

// TreeNode is a folder in the tree.
type TreeNode struct{ Name, Path string }

// TreeFrom lists the folders among the entries of one folder, by name.
func TreeFrom(entries []app.ListEntry) []TreeNode {
	var out []TreeNode
	for _, e := range entries {
		if !e.Dir {
			continue
		}
		p := strings.TrimSuffix(e.Path, "/")
		name := p
		if i := strings.LastIndex(p, "/"); i >= 0 {
			name = p[i+1:]
		}
		out = append(out, TreeNode{Name: name, Path: p})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// ListItem is a row of the files list as the window sees it.
type ListItem struct {
	Path     string
	Dir      bool
	Checked  bool
	Selected bool
}

// Selection is what Restore takes: the ticked rows, or, when nothing is
// ticked, the highlighted rows.
func Selection(items []ListItem) []string {
	var checked, selected []string
	for _, it := range items {
		if it.Checked {
			checked = append(checked, it.Path)
		}
		if it.Selected {
			selected = append(selected, it.Path)
		}
	}
	if len(checked) > 0 {
		return checked
	}
	return selected
}

// RestoreScope is how much Restore takes; the order is that of the list
// in the window.
type RestoreScope int

// Scopes.
const (
	ScopeSelected RestoreScope = iota // the ticked or highlighted rows
	ScopeFolder                       // the open folder with everything in it
	ScopeAll                          // the whole backup of the source
)

// ScopeKeys are the texts of the scopes.
var ScopeKeys = []string{"gui.scope.selected", "gui.scope.folder", "gui.scope.all"}

// RestoreFiles are the --file arguments for a scope; none means the whole
// backup. ok is false when nothing is chosen.
func RestoreFiles(scope RestoreScope, folder string, items []ListItem) (args []string, ok bool) {
	var paths []string
	switch scope {
	case ScopeAll:
		return nil, true
	case ScopeFolder:
		if folder == "" {
			return nil, true // the top folder is everything
		}
		paths = []string{folder}
	default:
		if paths = Selection(items); len(paths) == 0 {
			return nil, false
		}
	}
	for _, p := range paths {
		args = append(args, "--file", p)
	}
	return args, true
}

// AskOriginal reports whether to ask before restoring to the original
// place: a whole folder puts a second copy next to every file that is
// still there.
func AskOriginal(scope RestoreScope, items []ListItem) bool {
	if scope != ScopeSelected {
		return true
	}
	chosen := Selection(items)
	return slices.ContainsFunc(items, func(it ListItem) bool { return it.Dir && slices.Contains(chosen, it.Path) })
}

// OnlyDamaged reports whether a restore went on to the end and its error
// is only that some files are damaged in the backup (exit codes 12 and 13:
// the check or the decryption failed).
func OnlyDamaged(ev Event, rep app.RestoreReport) bool {
	return ev.Event == "error" && (ev.Code == 12 || ev.Code == 13) && rep.FailedCount > 0
}

// How many files the result names per list, and how much of each path.
const (
	maxSkippedShown = 5
	maxPathShown    = 100
)

// RestoredText is the result of a restore in words, with what was damaged,
// not restored or got another name.
func RestoredText(p msg.Printer, rep app.RestoreReport) string {
	lines := []string{p.T("gui.restored", rep.Files, rep.Destination), p.T("gui.restoredChecked")}
	if rep.RenamedCount > 0 {
		lines = append(lines, p.T("gui.restoredRenamed", rep.RenamedCount))
	}
	list := func(key string, n int, items []archive.Skipped, line func(s archive.Skipped) string) {
		if n == 0 {
			return
		}
		lines = append(lines, "", p.T(key, n))
		shown := min(len(items), maxSkippedShown)
		for _, s := range items[:shown] {
			lines = append(lines, line(s))
		}
		if n > shown {
			lines = append(lines, "…")
		}
	}
	list("gui.restoredFailed", rep.FailedCount, rep.Failed, func(s archive.Skipped) string { return showPath(s.Path) })
	list("gui.restoredSkipped", rep.SkippedCount, rep.Skipped, func(s archive.Skipped) string { return showPath(s.Path) + " (" + s.Reason + ")" })
	return strings.Join(lines, "\n")
}

// showPath makes a path from the disk safe to show in a message: no line
// breaks or invisible characters that could fake other text, and not
// longer than maxPathShown; the end, with the name, stays.
func showPath(path string) string {
	r := []rune(strings.Map(func(c rune) rune {
		if !unicode.IsPrint(c) {
			return '\uFFFD'
		}
		return c
	}, path))
	if len(r) > maxPathShown {
		return "…" + string(r[len(r)-maxPathShown+1:])
	}
	return string(r)
}

// FilterEntries keeps the entries whose name contains the text, case
// ignored; empty text keeps all.
func FilterEntries(entries []app.ListEntry, text string) []app.ListEntry {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return entries
	}
	var out []app.ListEntry
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Path), text) {
			out = append(out, e)
		}
	}
	return out
}

// SizeText is the size column: a folder shows what is in it, and empty
// ones say so, because "0 B" looks like a backup that failed.
func SizeText(p msg.Printer, e app.ListEntry) string {
	switch {
	case e.Dir && e.Files == 0:
		return p.T("gui.emptyFolder")
	case e.Dir && e.Files == 1:
		return p.T("gui.folderSizeOne", app.HumanBytes(e.Size))
	case e.Dir:
		return p.T("gui.folderSize", app.HumanBytes(e.Size), e.Files)
	case e.Size == 0:
		return p.T("gui.emptyFile")
	}
	return app.HumanBytes(e.Size)
}

// fileColumns are the widths of name, size and date in the files list,
// with room left for the scroll bar.
func fileColumns(w, dpi int) []int {
	size, date := theme.Px(130, dpi), theme.Px(110, dpi)
	return []int{w - size - date - theme.Px(22, dpi), size, date}
}

// RestoreRects places the controls of the Browse and restore page.
type RestoreRects struct {
	Source, Periods, Tree, Breakglass Rect // the left column
	Crumbs                            []Rect
	Search, Find, Files, Note         Rect
	ScopeLabel, Scope                 Rect // how much to restore ...
	ToFolder, Original                Rect // ... and where to
}

// RestoreLayout: source, periods and the folder tree on the left; the
// breadcrumb, the search field, the files and what to restore where on
// the right.
func RestoreLayout(w, h, dpi int) RestoreRects {
	px := func(v int) int { return theme.Px(v, dpi) }
	left, gap, btn := px(260), px(12), px(24)
	rx := left + gap
	rw := w - rx
	var r RestoreRects
	r.Source = Rect{0, 0, left, btn}
	r.Periods = Rect{0, btn + px(8), left, px(150)}
	r.Breakglass = Rect{0, h - btn, left, btn}
	r.Tree = Rect{0, r.Periods.Bottom() + px(8), left, r.Breakglass.Y - px(8) - r.Periods.Bottom() - px(8)}
	cw := (rw - (maxCrumbs-1)*px(4)) / maxCrumbs
	for i := 0; i < maxCrumbs; i++ {
		r.Crumbs = append(r.Crumbs, Rect{rx + i*(cw+px(4)), 0, cw, btn})
	}
	findW := px(90)
	r.Search = Rect{rx, btn + px(8), rw - findW - px(6), btn}
	r.Find = Rect{rx + rw - findW, btn + px(8), findW, btn}
	y := h - btn
	half := (rw - px(6)) / 2
	r.ToFolder = Rect{rx, y, half, btn}
	r.Original = Rect{rx + rw - half, y, half, btn}
	y -= btn + px(8)
	r.ScopeLabel = Rect{rx, y + px(3), px(84), px(20)}
	r.Scope = Rect{rx + px(90), y, rw - px(90), btn}
	r.Note = Rect{rx, y - px(6) - px(20), rw, px(20)}
	r.Files = Rect{rx, r.Search.Bottom() + px(8), rw, r.Note.Y - px(6) - r.Search.Bottom() - px(8)}
	return r
}

// all lists the rectangles, for the tests.
func (r RestoreRects) all() []Rect {
	out := []Rect{r.Source, r.Periods, r.Tree, r.Breakglass, r.Search, r.Find, r.Files, r.Note, r.ScopeLabel, r.Scope, r.ToFolder, r.Original}
	return append(out, r.Crumbs...)
}
