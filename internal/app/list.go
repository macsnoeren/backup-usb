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

package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/macsnoeren/backup-usb/internal/archive"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/disk"
	"github.com/macsnoeren/backup-usb/internal/fsx"
	"github.com/macsnoeren/backup-usb/internal/rotate"
)

// ListOptions are the flags of the list command.
type ListOptions struct {
	Target     string
	Week       string
	Tag        string
	Path       string
	Search     string
	Identities []age.Identity
	// FromCopy reads the copy folder (copyPath) instead of the disks.
	FromCopy bool
}

// ListPeriod is one period folder with its sources.
type ListPeriod struct {
	Disk      string   `json:"disk"`
	Period    string   `json:"period"`
	Folder    string   `json:"folder"`
	Tags      []string `json:"tags"`
	Encrypted bool     `json:"encrypted"`
}

// ListEntry is one file or folder in a backup.
type ListEntry struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir,omitempty"`
	// Size of a folder is that of all Files below it.
	Size     uint64    `json:"size"`
	Files    int       `json:"files,omitempty"`
	Modified time.Time `json:"modified"`
}

// ListResult is what list shows: periods, or the entries of one source.
type ListResult struct {
	Periods []ListPeriod `json:"periods,omitempty"`
	Disk    string       `json:"disk,omitempty"`
	Period  string       `json:"period,omitempty"`
	Tag     string       `json:"tag,omitempty"`
	Entries []ListEntry  `json:"entries,omitempty"`
	// FromIndex is false when the index was missing and the archive
	// itself was read (slower).
	FromIndex bool `json:"fromIndex"`
}

// openedDisk is a connected disk with its backup folder opened.
type openedDisk struct {
	Candidate
	root    *os.Root
	folders []rotate.Folder
	// copy is set for the copy folder: the disk of each folder is in it.
	copy *CopyState
}

// diskOf returns the disk a folder belongs to: the disk itself, or for the
// copy the disk it was copied from.
func (d *openedDisk) diskOf(rel string) string {
	if d.copy != nil {
		// keys.json of the copy is untrusted: only a valid disk name is
		// shown.
		if f, ok := d.copy.Folders[rel]; ok && disk.ValidName(f.Disk) {
			return f.Disk
		}
	}
	return d.Reg.Name
}

// CopySourceName is the name of the copy folder where a disk name is shown.
const CopySourceName = "copy"

// openSources opens the connected disks, or with fromCopy the copy folder.
func openSources(ctx context.Context, deps *Deps, cfg *config.Config, target string, fromCopy bool) ([]openedDisk, error) {
	if !fromCopy {
		return openDisks(ctx, deps, cfg, target)
	}
	d, err := openCopySource(cfg)
	if err != nil {
		return nil, err
	}
	return []openedDisk{*d}, nil
}

// openCopySource opens the copy folder for reading: only a folder with the
// keys.json of a copy, and only the folders recorded in it.
func openCopySource(cfg *config.Config) (*openedDisk, error) {
	if cfg.CopyPath == "" {
		return nil, Errorf(KindUsage, nil, "err.noCopyPath")
	}
	st, err := os.Stat(cfg.CopyPath)
	if err != nil || !st.IsDir() {
		return nil, Errorf(KindNoDisk, err, "err.copyMissing", cfg.CopyPath)
	}
	root, err := os.OpenRoot(cfg.CopyPath)
	if err != nil {
		return nil, Errorf(KindNoDisk, err, "err.copyMissing", cfg.CopyPath)
	}
	state, err := ReadCopyState(root)
	if err != nil {
		_ = root.Close()
		return nil, Errorf(KindVerify, err, "err.notACopy", cfg.CopyPath)
	}
	folders, err := copyFolders(root, state, cfg)
	if err != nil {
		_ = root.Close()
		return nil, Errorf(KindIO, err, "err.read")
	}
	d := &openedDisk{root: root, folders: folders, copy: state}
	d.Reg.Name = CopySourceName
	return d, nil
}

func openDisks(ctx context.Context, deps *Deps, cfg *config.Config, target string) ([]openedDisk, error) {
	disks, err := connectedDisks(ctx, deps, cfg, target)
	if err != nil {
		return nil, err
	}
	var out []openedDisk
	for _, c := range disks {
		root, err := fsx.OpenDiskRoot(c.Vol.Mount, cfg.TargetFolder, false)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			closeDisks(out)
			return nil, Errorf(KindIO, err, "err.read")
		}
		folders, err := periodFolders(root, cfg)
		if err != nil {
			_ = root.Close()
			closeDisks(out)
			return nil, Errorf(KindIO, err, "err.read")
		}
		out = append(out, openedDisk{Candidate: c, root: root, folders: folders})
	}
	if len(out) == 0 {
		return nil, Errorf(KindVerify, nil, "err.noBackups")
	}
	return out, nil
}

func closeDisks(ds []openedDisk) {
	for _, d := range ds {
		_ = d.root.Close()
	}
}

// findPeriod returns the disk and folder holding the period label (the
// newest one when label is empty).
func findPeriod(disks []openedDisk, cfg *config.Config, label string, now time.Time) (*openedDisk, rotate.Folder, error) {
	var best *openedDisk
	var bestF rotate.Folder
	for i := range disks {
		sel, err := selectFolders(disks[i].folders, cfg, label, false, now)
		if err != nil {
			continue
		}
		f := sel[0]
		if best == nil || f.When.After(bestF.When) {
			best, bestF = &disks[i], f
		}
	}
	if best == nil {
		if label != "" {
			return nil, rotate.Folder{}, Errorf(KindVerify, nil, "err.noSuchPeriod", label)
		}
		return nil, rotate.Folder{}, Errorf(KindVerify, nil, "err.noBackups")
	}
	return best, bestF, nil
}

// List shows the periods, or the files of one source from its index.
func List(ctx context.Context, deps *Deps, cfg *config.Config, opts ListOptions) (*ListResult, error) {
	disks, err := openSources(ctx, deps, cfg, opts.Target, opts.FromCopy)
	if err != nil {
		return nil, err
	}
	defer closeDisks(disks)
	if opts.Tag == "" {
		res := &ListResult{}
		for _, d := range disks {
			folders := d.folders
			if opts.Week != "" {
				if folders, err = selectFolders(d.folders, cfg, opts.Week, false, deps.Now()); err != nil {
					continue
				}
			}
			for _, f := range folders {
				names, err := archivesIn(d.root, f.Rel, "")
				if err != nil {
					return nil, Errorf(KindIO, err, "err.read")
				}
				if f.Shared && len(names) == 0 {
					continue // only holds other backups
				}
				p := ListPeriod{Disk: d.diskOf(f.Rel), Period: f.Period.Label(), Folder: f.Rel, Tags: []string{}}
				for _, n := range names {
					m := archiveFileRe.FindStringSubmatch(n)
					p.Tags = append(p.Tags, m[1])
					p.Encrypted = p.Encrypted || m[2] != ""
				}
				res.Periods = append(res.Periods, p)
			}
		}
		if opts.Week != "" && len(res.Periods) == 0 {
			return nil, Errorf(KindVerify, nil, "err.noSuchPeriod", opts.Week)
		}
		return res, nil
	}
	d, f, err := findPeriod(disks, cfg, opts.Week, deps.Now())
	if err != nil {
		return nil, err
	}
	src, err := openSource(d.root, f.Rel, opts.Tag, opts.Identities)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	res := &ListResult{Disk: d.diskOf(f.Rel), Period: f.Period.Label(), Tag: opts.Tag, FromIndex: src.fromIndex}
	res.Entries = filterEntries(src.index.Entries, opts.Path, opts.Search)
	return res, nil
}

// filterEntries returns the direct children of dir, or with search every
// entry whose path contains it (case-insensitive).
func filterEntries(entries []archive.Entry, dir, search string) []ListEntry {
	dir = strings.Trim(strings.ReplaceAll(dir, `\`, "/"), "/")
	search = strings.ToLower(search)
	at := map[string]int{} // where each child of dir is in out
	var out []ListEntry
	folders := false // a search found folders
	for _, e := range entries {
		p := strings.TrimSuffix(e.Path, "/")
		if search != "" {
			if strings.Contains(strings.ToLower(p), search) && (dir == "" || strings.HasPrefix(p, dir+"/")) {
				out = append(out, ListEntry{Path: p, Dir: e.Dir, Size: e.Size, Modified: e.Modified})
				folders = folders || e.Dir
			}
			continue
		}
		rest := p
		if dir != "" {
			var ok bool
			if rest, ok = strings.CutPrefix(p, dir+"/"); !ok {
				continue
			}
		}
		child, _, deeper := strings.Cut(rest, "/")
		full := path.Join(dir, child)
		i, ok := at[full]
		if !ok {
			i = len(out)
			at[full] = i
			out = append(out, ListEntry{Path: full})
		}
		le := &out[i]
		switch {
		case deeper:
			le.Dir = true
			if !e.Dir {
				le.Size += e.Size
				le.Files++
			}
		case e.Dir:
			le.Dir, le.Modified = true, e.Modified
		default:
			le.Size, le.Modified = e.Size, e.Modified
		}
	}
	if folders {
		addFolderSizes(out, entries)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// addFolderSizes fills in the folders a search found. The files below a
// folder are next to each other in a sorted list, so two lookups and a
// running total are enough, however deep the paths are.
func addFolderSizes(out []ListEntry, entries []archive.Entry) {
	files := make([]archive.Entry, 0, len(entries))
	for _, e := range entries {
		if !e.Dir {
			files = append(files, e)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	total := make([]uint64, len(files)+1)
	for i, e := range files {
		total[i+1] = total[i] + e.Size
	}
	from := func(p string) int {
		return sort.Search(len(files), func(i int) bool { return files[i].Path >= p })
	}
	for i := range out {
		if out[i].Dir {
			a, b := from(out[i].Path+"/"), from(out[i].Path+"0") // "0" comes right after "/"
			out[i].Size, out[i].Files = total[b]-total[a], b-a
		}
	}
}
