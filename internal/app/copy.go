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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/disk"
	"github.com/macsnoeren/backup-usb/internal/fsx"
	"github.com/macsnoeren/backup-usb/internal/msg"
	"github.com/macsnoeren/backup-usb/internal/rotate"
	"github.com/macsnoeren/backup-usb/internal/volume"
	"github.com/macsnoeren/backup-usb/internal/week"
)

// The copy in a local folder (copyPath) holds the same period folders as
// the disks, flat below copyPath, and a keys.json of its own. Only
// encrypted files are ever copied.

// copyKind marks the keys.json of a copy, so a backup folder of a disk or
// a file someone else made is never taken for one.
const copyKind = "copy"

// Copy statuses besides ok, warning and failed.
const (
	CopySkipped = "skipped"
)

// CopyFolder describes one period folder in the copy.
type CopyFolder struct {
	// Disk is the disk the folder was copied from.
	Disk string `json:"disk"`
	// Time is when the backup was made, as on the disk.
	Time time.Time `json:"time"`
	// Keys are the fingerprints the backup is encrypted for.
	Keys []string `json:"keys,omitempty"`
	// Copied is when the folder was copied.
	Copied time.Time `json:"copied"`
}

// CopyState is keys.json in the copy folder.
type CopyState struct {
	Version  int                   `json:"version"`
	Kind     string                `json:"kind"`
	Patterns []PatternRecord       `json:"patterns"`
	Folders  map[string]CopyFolder `json:"folders"`
}

func newCopyState() *CopyState {
	return &CopyState{Version: 1, Kind: copyKind, Patterns: []PatternRecord{}, Folders: map[string]CopyFolder{}}
}

// errNotCopy is returned for a keys.json that is not the one of a copy.
var errNotCopy = errors.New("keys.json does not belong to a copy")

// ReadCopyState reads keys.json of a copy folder. A missing file gives
// fs.ErrNotExist; any other file errNotCopy.
func ReadCopyState(root *os.Root) (*CopyState, error) {
	data, err := readLimited(root, DiskStateFile, maxStateFile)
	if err != nil {
		return nil, err
	}
	st := &CopyState{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(st); err != nil {
		return nil, fmt.Errorf("%w: %w", errNotCopy, err)
	}
	if st.Kind != copyKind {
		return nil, errNotCopy
	}
	if st.Folders == nil {
		st.Folders = map[string]CopyFolder{}
	}
	if st.Patterns == nil {
		st.Patterns = []PatternRecord{}
	}
	return st, nil
}

// Write saves keys.json of the copy.
func (s *CopyState) Write(root *os.Root) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", DiskStateFile, err)
	}
	return fsx.RootWriteFileAtomic(root, DiskStateFile, append(data, '\n'), 0o600)
}

// RotationPatterns returns the patterns of the folders in the copy.
func (s *CopyState) RotationPatterns() []*week.Pattern { return parsePatterns(s.Patterns) }

// copyFolders lists the period folders in the copy, oldest first: only
// folders that match a pattern exactly and are in keys.json, so the copy
// only ever touches what it made itself. keys.json of the copy may have
// been changed by anyone who can write the (synced) folder, so the pattern
// of the signed settings always counts too: a folder that holds another
// period folder is then seen as shared and never deleted.
func copyFolders(root *os.Root, st *CopyState, cfg *config.Config) ([]rotate.Folder, error) {
	pats := st.RotationPatterns()
	if p, err := week.ParsePattern(cfg.FolderPattern, cfg.Schedule); err == nil {
		pats = append([]*week.Pattern{p}, pats...)
	}
	if len(pats) == 0 {
		return nil, nil
	}
	all, err := rotate.Find(root, pats, func(rel string) (time.Time, bool) {
		r, ok := st.Folders[rel]
		return r.Time, ok
	})
	if err != nil {
		return nil, err
	}
	out := all[:0:0]
	for _, f := range all {
		if _, ok := st.Folders[f.Rel]; ok {
			out = append(out, f)
		}
	}
	return out, nil
}

// related reports whether two slash paths are the same folder or one lies
// in the other, ignoring case (Windows ignores it as well).
func related(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// rotateCopy deletes the oldest folders in the copy until copyKeep are
// left (copyKeep 0 keeps everything), never one younger than
// copyKeepMinDays, never the current folder or one in or around it, and
// never one around another folder of keys.json. Only folders in keys.json
// of the copy that match a pattern exactly are candidates, and of those
// only the files the copy writes are removed: a folder with anything else
// in it stays. The caller only calls it after the current folder was copied
// in this run, or was already the same.
func rotateCopy(ctx context.Context, deps *Deps, cfg *config.Config, t *copyTarget, current string, now time.Time) (removed []string, err error) {
	folders, err := copyFolders(t.root, t.state, cfg)
	if err != nil {
		return nil, err
	}
	defer func() {
		if len(removed) > 0 {
			err = errors.Join(err, t.save(ctx, deps))
		}
	}()
	pol := rotate.Policy{KeepPerDisk: cfg.CopyKeep, KeepMinDays: cfg.CopyKeepMinDays}
	for _, f := range rotate.Plan(folders, pol, now, current) {
		if related(f.Rel, current) || holdsOther(f.Rel, t.state) {
			continue
		}
		gone, err := deleteCopyFolder(ctx, deps, t.root, f.Rel)
		if err != nil {
			return removed, err
		}
		if !gone {
			deps.Log.Warn("old folder in the copy holds other files and stays", "folder", f.Rel)
			continue
		}
		delete(t.state.Folders, f.Rel)
		removed = append(removed, f.Rel)
		deps.Log.Info("removed old folder from the copy", "folder", f.Rel)
	}
	return removed, nil
}

// holdsOther reports whether rel lies around another folder of keys.json.
func holdsOther(rel string, st *CopyState) bool {
	for o := range st.Folders {
		if !strings.EqualFold(o, rel) && related(o, rel) {
			return true
		}
	}
	return false
}

// deleteCopyFolder removes the files the copy writes (and their .part
// files) from a period folder, then the folder when it is empty, then
// parents that became empty. It reports whether the folder is gone.
func deleteCopyFolder(ctx context.Context, deps *Deps, root *os.Root, rel string) (bool, error) {
	st, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !st.IsDir() {
		return false, fmt.Errorf("refusing to delete %s: not a folder", rel)
	}
	d, err := root.Open(rel)
	if err != nil {
		return false, err
	}
	entries, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), fsx.PartSuffix)
		if !e.Type().IsRegular() || (!copyable(name) && name != ReportFile) {
			continue
		}
		f := path.Join(rel, e.Name())
		if err := retry(ctx, deps, func() error { return root.Remove(f) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	if err := retry(ctx, deps, func() error { return root.Remove(rel) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, nil // not empty: something else is in it
	}
	for parent := path.Dir(rel); parent != "." && parent != "/"; parent = path.Dir(parent) {
		if root.Remove(parent) != nil {
			break // not empty
		}
	}
	return true, nil
}

// File names that are copied with a folder: encrypted archives (any name
// that archiveName allows), their hash files and encrypted indexes.
// Nothing else, never a .zip or index that is not encrypted. report.txt is
// only copied for the folder of this run (copyReportFile): an older one may
// be the unredacted report of a run without encryption.
var (
	copyArchiveRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,240}\.zip\.age$`)
	copyIndexRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.index\.age$`)
)

// copyable reports whether a file name in a period folder is copied.
func copyable(name string) bool {
	if copyArchiveRe.MatchString(name) || copyIndexRe.MatchString(name) {
		return true
	}
	a, ok := strings.CutSuffix(name, ".sha256")
	return ok && copyArchiveRe.MatchString(a)
}

// maxReportCopy bounds report.txt in the copy.
const maxReportCopy = 1 << 20

// copyFile is one file of a folder to copy.
type copyFile struct {
	name string
	size int64
}

// copyableFiles lists the files of a period folder that are copied:
// regular files only, archives first and hash files after them, so a hash
// file never lands before its archive.
func copyableFiles(root *os.Root, folder string) ([]copyFile, error) {
	d, err := root.Open(folder)
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	cerr := d.Close()
	if err != nil {
		return nil, err
	}
	if cerr != nil {
		return nil, cerr
	}
	var out []copyFile
	for _, e := range entries {
		if !e.Type().IsRegular() || !copyable(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, copyFile{name: e.Name(), size: info.Size()})
	}
	rank := func(n string) int {
		if strings.HasSuffix(n, ".sha256") {
			return 2
		}
		return 1
	}
	sort.Slice(out, func(i, j int) bool {
		if rank(out[i].name) != rank(out[j].name) {
			return rank(out[i].name) < rank(out[j].name)
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

func hasArchive(files []copyFile) bool {
	for _, f := range files {
		if copyArchiveRe.MatchString(f.name) {
			return true
		}
	}
	return false
}

// CopyReport is the result of the copy after a backup.
type CopyReport struct {
	Path   string `json:"path"`
	Status string `json:"status"` // ok, warning, failed, skipped
	// Copied and Removed are period folders.
	Copied  []string `json:"copied"`
	Removed []string `json:"removed"`
	// Later are older folders that did not fit; a later run copies them.
	Later []string `json:"later,omitempty"`
	Error string   `json:"error,omitempty"`
	// Key is the message key of Error, for the GUI.
	Key string `json:"key,omitempty"`
}

// CopyPlan is what a dry run says about the copy.
type CopyPlan struct {
	Path        string   `json:"path"`
	WouldCopy   []string `json:"wouldCopy"`
	WouldRemove []string `json:"wouldRemove"`
	Problem     string   `json:"problem,omitempty"`
}

// copyItem is one folder to copy.
type copyItem struct {
	folder rotate.Folder
	rec    FolderRecord
	files  []copyFile
	bytes  uint64
	// pattern is the folder pattern that this folder matches, recorded in
	// keys.json of the copy so the copy can find it again.
	pattern PatternRecord
}

// copyTarget is the opened copy folder.
type copyTarget struct {
	path  string
	root  *os.Root
	state *CopyState
	// fresh is set for an empty folder without keys.json yet.
	fresh bool
}

// save writes keys.json of the copy, retrying while a sync program holds
// the file.
func (t *copyTarget) save(ctx context.Context, deps *Deps) error {
	return retry(ctx, deps, func() error { return t.state.Write(t.root) })
}

func (t *copyTarget) close() {
	if t != nil && t.root != nil {
		_ = t.root.Close()
	}
}

// ignorable are files that Windows or a sync program may put in an empty
// folder; such a folder still counts as empty.
var ignorable = map[string]bool{"desktop.ini": true, "thumbs.db": true, ".ds_store": true}

// openCopy opens the copy folder. It checks the place again: never on a
// backup disk, never on the network, never in or around a source folder,
// and never a folder with other files in it. Only copyPath itself is
// created, and only when the folder above it exists. With create false
// (dry run) a missing folder gives a target without a root.
func openCopy(ctx context.Context, deps *Deps, cfg *config.Config, c *Candidate, create bool) (*copyTarget, error) {
	p := cfg.CopyPath
	if err := config.CheckCopyPath(p, runtime.GOOS, cfg.Sources, deps.ConfigDir, cfg.LogDir(deps.ConfigDir)); err != nil {
		return nil, Errorf(KindWarning, err, "err.copyPlace", p)
	}
	if deps.isRemote(existingAncestor(p)) {
		return nil, Errorf(KindWarning, nil, "err.copyNetwork", p)
	}
	if onBackupDisk(ctx, deps, p, c) {
		return nil, Errorf(KindWarning, nil, "err.copyOnDisk", p)
	}
	// copyPath was chosen by the operator in the signed settings; like a
	// mount point it may be a link. Everything below it goes through an
	// os.Root.
	st, err := os.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if !create {
			return &copyTarget{path: p, state: newCopyState()}, nil
		}
		parent, perr := os.Stat(filepath.Dir(p))
		if perr != nil || !parent.IsDir() {
			return nil, Errorf(KindWarning, err, "err.copyMissing", p)
		}
		if err := os.Mkdir(p, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, Errorf(KindWarning, err, "err.copyWrite", p)
		}
	case err != nil:
		return nil, Errorf(KindWarning, err, "err.copyMissing", p)
	case !st.IsDir():
		return nil, Errorf(KindWarning, errors.New("not a folder"), "err.copyMissing", p)
	}
	root, err := os.OpenRoot(p)
	if err != nil {
		return nil, Errorf(KindWarning, err, "err.copyMissing", p)
	}
	t := &copyTarget{path: p, root: root}
	t.state, err = ReadCopyState(root)
	if errors.Is(err, fs.ErrNotExist) {
		var empty bool
		empty, err = emptyFolder(root)
		if err == nil && !empty {
			err = errors.New("the folder has other files and no keys.json of a copy")
		}
		t.state, t.fresh = newCopyState(), true
	}
	if err != nil {
		t.close()
		return nil, Errorf(KindWarning, err, "err.copyForeign", p)
	}
	return t, nil
}

// existingAncestor returns p or the nearest folder above it that exists.
func existingAncestor(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

// emptyFolder reports whether root holds nothing but ignorable files.
func emptyFolder(root *os.Root) (bool, error) {
	d, err := root.Open(".")
	if err != nil {
		return false, err
	}
	entries, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !ignorable[strings.ToLower(e.Name())] {
			return false, nil
		}
	}
	return true, nil
}

// onBackupDisk reports whether path is on the disk of this run or on any
// other connected backup disk.
func onBackupDisk(ctx context.Context, deps *Deps, p string, c *Candidate) bool {
	mounts := []string{}
	if c != nil && c.Vol.Mount != "" {
		mounts = append(mounts, c.Vol.Mount)
	}
	if vols, err := deps.Finder.Volumes(ctx); err == nil {
		for _, v := range vols {
			if v.Mount == "" {
				continue
			}
			if _, _, err := disk.ReadIDFile(v.Mount); !errors.Is(err, disk.ErrNoIDFile) {
				mounts = append(mounts, v.Mount)
			}
		}
	}
	rp := config.ResolvePath(p)
	for _, m := range mounts {
		rm := config.ResolvePath(m)
		// Either way round: the copy on a disk, or a disk mounted inside
		// the copy folder.
		if config.PathWithin(p, m, runtime.GOOS) || config.PathWithin(rp, rm, runtime.GOOS) ||
			config.PathWithin(m, p, runtime.GOOS) || config.PathWithin(rm, rp, runtime.GOOS) {
			return true
		}
	}
	return false
}

// planCopy lists the folders of the disk that go to the copy, newest first
// with the current folder in front: folders that are not in the copy yet
// (as long as the copy holds fewer than copyKeep), and folders that came
// from this disk whose files differ while the backup on the disk is not
// older than the one in the copy (for example after re-wrapping with a new
// key). Folders without an
// encrypted archive are never copied.
// currentSame is set when the current folder is in the copy already, from
// this disk, with the same files.
func planCopy(deps *Deps, diskRoot *os.Root, state *DiskState, cfg *config.Config, t *copyTarget, diskName, current string, now time.Time) (items []copyItem, currentSame bool, err error) {
	folders, err := diskFolders(diskRoot, state, cfg)
	if err != nil {
		return nil, false, err
	}
	folders = rotate.Certain(rotate.NotFuture(folders, now))
	sort.SliceStable(folders, func(i, j int) bool {
		if (folders[i].Rel == current) != (folders[j].Rel == current) {
			return folders[i].Rel == current
		}
		return folders[i].When.After(folders[j].When)
	})
	records := addPattern(append([]PatternRecord(nil), state.Patterns...), cfg.FolderPattern, cfg.Schedule)
	keysNow := currentFingerprints(deps.ConfigDir, cfg)
	count := len(t.state.Folders)
	for _, f := range folders {
		files, err := copyableFiles(diskRoot, f.Rel)
		if err != nil {
			return nil, false, err
		}
		if !hasArchive(files) {
			continue
		}
		rec := state.Folders[f.Rel]
		if rec.Time.IsZero() {
			rec.Time = f.When
		}
		if old, in := t.state.Folders[f.Rel]; in {
			if sameFiles(diskRoot, t.root, f.Rel, files) {
				currentSame = currentSame || (f.Rel == current && strings.EqualFold(old.Disk, diskName))
				continue
			}
			// Only a folder that came from this disk is replaced, and only
			// by a backup that is not older: a disk can never overwrite
			// the copy of another disk.
			if !strings.EqualFold(old.Disk, diskName) || rec.Time.Before(old.Time) {
				deps.Log.Warn("folder in the copy is not replaced", "folder", f.Rel, "from", old.Disk, "disk", diskName)
				continue
			}
			// After a key change the copy may be re-wrapped before the
			// disk: files for an old key never replace files for the
			// current keys, or the old key would be needed again.
			if allCurrent(old.Keys, keysNow) && !allCurrent(rec.Keys, keysNow) {
				deps.Log.Info("folder in the copy is newer than the disk (re-wrapped); not replaced", "folder", f.Rel, "disk", diskName)
				continue
			}
		} else {
			if f.Rel != current && cfg.CopyKeep > 0 && count >= cfg.CopyKeep {
				continue
			}
			count++
		}
		it := copyItem{folder: f, rec: rec, files: files}
		var found bool
		if it.pattern, found = matchingPattern(records, f); !found {
			continue
		}
		for _, cf := range files {
			it.bytes += uint64(max(cf.size, 0))
		}
		items = append(items, it)
	}
	return items, currentSame, nil
}

// allCurrent reports whether keys is not empty and every key is in the
// recipients file now.
func allCurrent(keys []string, current map[string]bool) bool {
	if len(keys) == 0 || len(current) == 0 {
		return false
	}
	for _, k := range keys {
		if !current[k] {
			return false
		}
	}
	return true
}

// matchingPattern returns the recorded pattern of the folder's schedule
// that matches the folder exactly.
func matchingPattern(records []PatternRecord, f rotate.Folder) (PatternRecord, bool) {
	for _, r := range records {
		if r.Schedule != f.Period.Schedule {
			continue
		}
		p, err := week.ParsePattern(r.Pattern, r.Schedule)
		if err != nil {
			continue
		}
		if per, ok := p.Match(f.Rel); ok && per.Label() == f.Period.Label() {
			return r, true
		}
	}
	return PatternRecord{}, false
}

// sameFiles reports whether the copy of a folder has exactly the files of
// the disk: the same names and sizes, and the same hash files.
func sameFiles(diskRoot, copyRoot *os.Root, folder string, files []copyFile) bool {
	if copyRoot == nil {
		return false
	}
	have, err := copyableFiles(copyRoot, folder)
	if err != nil || len(have) != len(files) {
		return false
	}
	for i, f := range files {
		if have[i].name != f.name || have[i].size != f.size {
			return false
		}
		if strings.HasSuffix(f.name, ".sha256") {
			a, err1 := readLimited(diskRoot, path.Join(folder, f.name), 4096)
			b, err2 := readLimited(copyRoot, path.Join(folder, f.name), 4096)
			if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
				return false
			}
		}
	}
	return true
}

// copySpaceMargin is added to what is copied: 5% and 100 MB.
func copySpaceNeed(b uint64) uint64 { return b + b/20 + 100<<20 }

// fitCopy splits the plan into what fits in free bytes and what comes
// later. The current folder goes first; if it does not fit, nothing is
// copied.
func fitCopy(items []copyItem, current string, free uint64) (now, later []copyItem, ok bool) {
	var total uint64
	for i, it := range items {
		if copySpaceNeed(total+it.bytes) > free {
			if i == 0 && it.folder.Rel == current {
				return nil, items, false
			}
			later = append(later, it)
			continue
		}
		total += it.bytes
		now = append(now, it)
	}
	return now, later, true
}

// copyAfterBackup copies the backups of the disk to copyPath after a good
// backup. Problems never make the backup fail: they come back as the
// report's status and error, and the run ends with a warning.
func copyAfterBackup(ctx context.Context, deps *Deps, cfg *config.Config, c *Candidate, diskRoot *os.Root, state *DiskState, current string, encrypted bool, now time.Time) *CopyReport {
	rep := &CopyReport{Path: cfg.CopyPath, Status: StatusOK, Copied: []string{}, Removed: []string{}}
	p := msgPrinter(deps)
	fail := func(status string, err error) *CopyReport {
		rep.Status = status
		rep.Error = errorText(p, err)
		var e *Error
		if errors.As(err, &e) {
			rep.Key = e.Key
		}
		deps.Log.Warn("copy not made", "path", cfg.CopyPath, "err", err)
		return rep
	}
	if !encrypted {
		return fail(CopySkipped, Errorf(KindWarning, nil, "msg.copyNotEncrypted"))
	}
	// Nothing is created before it is clear that the current folder fits.
	t, err := openCopy(ctx, deps, cfg, c, false)
	if err != nil {
		return fail(StatusFailed, err)
	}
	defer t.close()
	spaceAt := t.path
	if t.root == nil {
		spaceAt = filepath.Dir(t.path)
		if st, err := os.Stat(spaceAt); err != nil || !st.IsDir() {
			return fail(StatusFailed, Errorf(KindWarning, err, "err.copyMissing", t.path))
		}
	}
	items, currentSame, err := planCopy(deps, diskRoot, state, cfg, t, c.Reg.Name, current, now)
	if err != nil {
		return fail(StatusFailed, Errorf(KindWarning, err, "err.copyRead", c.Reg.Name))
	}
	if t.root != nil {
		var rels []string
		for _, it := range items {
			rels = append(rels, it.folder.Rel)
		}
		if n := cleanupCopyParts(t.root, t.state, rels); n > 0 {
			deps.Log.Info("removed part files of an interrupted copy", "count", n)
		}
	}
	free, _, err := deps.copySpace(spaceAt)
	if err != nil {
		return fail(StatusFailed, Errorf(KindWarning, err, "err.copySpaceUnknown", t.path))
	}
	todo, later, ok := fitCopy(items, current, free)
	for _, it := range later {
		rep.Later = append(rep.Later, it.folder.Rel)
	}
	if !ok {
		return fail(StatusFailed, Errorf(KindWarning, nil, "err.copySpace", humanBytes(copySpaceNeed(items[0].bytes)), humanBytes(free)))
	}
	if len(todo) > 0 && t.root == nil {
		t.close()
		if t, err = openCopy(ctx, deps, cfg, c, true); err != nil {
			return fail(StatusFailed, err)
		}
		defer t.close()
	}
	// A new copy folder gets its keys.json before anything else, so an
	// interrupted first copy never leaves a folder that later counts as
	// someone else's.
	if len(todo) > 0 && t.fresh {
		if err := t.save(ctx, deps); err != nil {
			return fail(StatusFailed, Errorf(KindWarning, err, "err.copyWrite", DiskStateFile))
		}
		t.fresh = false
	}
	var total, done uint64
	for _, it := range todo {
		total += it.bytes
	}
	for i, it := range todo {
		deps.emit(Event{Event: "state", State: "copying", Disk: c.Reg.Name, Index: i + 1, Count: len(todo)})
		gate := progressGate{now: deps.Now} // per folder: the state above clears the bar
		err := copyFolder(ctx, deps, diskRoot, t, it, c.Reg.Name, now, func(n uint64) {
			done += n
			pct := 100
			if total > 0 {
				pct = int(min(done*100/total, 100))
			}
			if gate.pass(pct) {
				deps.emit(Event{Event: "progress", Pct: pct, Done: done, Total: total})
			}
		})
		if err != nil {
			return fail(StatusFailed, err)
		}
		rep.Copied = append(rep.Copied, it.folder.Rel)
		deps.Log.Info("folder copied", "folder", it.folder.Rel, "path", t.path)
	}
	if len(rep.Later) > 0 {
		rep.Status = StatusWarning
	}
	// Rotation only after the folder of this run was copied in this run, or
	// was in the copy already with the same files.
	if t.root != nil && (currentSame || containsFold(rep.Copied, current)) {
		removed, err := rotateCopy(ctx, deps, cfg, t, current, now)
		rep.Removed = append(rep.Removed, removed...)
		if err != nil {
			return fail(StatusFailed, Errorf(KindWarning, err, "err.copyRotate", t.path))
		}
	}
	return rep
}

// copyFolder copies one period folder and records it in keys.json of the
// copy. All files are written and checked as .part files first; only when
// every one is good they get their names (archives before their hash
// files), so a failure leaves the folder in the copy as it was. Files of
// the folder that are no longer on the disk are removed from the copy
// afterwards (only names that are copied).
func copyFolder(ctx context.Context, deps *Deps, diskRoot *os.Root, t *copyTarget, it copyItem, diskName string, now time.Time, progress func(uint64)) (err error) {
	rel := it.folder.Rel
	if err := t.root.MkdirAll(rel, 0o700); err != nil {
		return Errorf(KindWarning, err, "err.copyWrite", rel)
	}
	var parts []string
	defer func() {
		if err != nil {
			for _, p := range parts {
				_ = t.root.Remove(p + fsx.PartSuffix)
			}
		}
	}()
	keep := map[string]bool{}
	for _, f := range it.files {
		r := path.Join(rel, f.name)
		parts = append(parts, r)
		if err := writeCopyPart(ctx, diskRoot, t.root, r, f.size, progress); err != nil {
			return err
		}
		keep[f.name] = true
	}
	for i, r := range parts {
		if err := retry(ctx, deps, func() error { return fsx.RootRename(t.root, r+fsx.PartSuffix, r) }); err != nil {
			parts = parts[i:]
			return Errorf(KindWarning, err, "err.copyWrite", r)
		}
	}
	parts = nil
	if have, err := copyableFiles(t.root, rel); err == nil {
		for _, h := range have {
			if !keep[h.name] {
				if err := retry(ctx, deps, func() error { return t.root.Remove(path.Join(rel, h.name)) }); err != nil {
					deps.Log.Warn("cannot remove an old file from the copy", "file", rel+"/"+h.name, "err", err)
				}
			}
		}
	}
	t.state.Folders[rel] = CopyFolder{Disk: diskName, Time: it.rec.Time, Keys: it.rec.Keys, Copied: now}
	t.state.Patterns = addPattern(t.state.Patterns, it.pattern.Pattern, it.pattern.Schedule)
	if err := t.save(ctx, deps); err != nil {
		return Errorf(KindWarning, err, "err.copyWrite", DiskStateFile)
	}
	return nil
}

// cleanupCopyParts removes .part files of an interrupted copy, but only
// those this program writes: keys.json.part at the top and parts of copied
// names in the folders of keys.json and of this plan. Other files in the
// copy folder, also other .part files, are never touched. It returns how
// many were removed.
func cleanupCopyParts(root *os.Root, st *CopyState, planned []string) int {
	n := 0
	if err := root.Remove(DiskStateFile + fsx.PartSuffix); err == nil {
		n++
	}
	seen := map[string]bool{}
	for _, rel := range append(planned, sortedKeys(st.Folders)...) {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		d, err := root.Open(rel)
		if err != nil {
			continue
		}
		entries, err := d.ReadDir(-1)
		_ = d.Close()
		if err != nil {
			continue
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), fsx.PartSuffix)
			if ok && e.Type().IsRegular() && (copyable(name) || name == ReportFile) {
				if root.Remove(path.Join(rel, e.Name())) == nil {
					n++
				}
			}
		}
	}
	return n
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// testHookCopyPart, if set, runs after a part file in the copy is written
// and closed. Tests use it to damage the copy.
var testHookCopyPart func(root *os.Root, part string) error

// copyOneFile copies rel from the disk to the copy (see writeCopyPart) and
// gives it its name.
func copyOneFile(ctx context.Context, deps *Deps, diskRoot, copyRoot *os.Root, rel string, size int64, progress func(uint64)) error {
	if err := writeCopyPart(ctx, diskRoot, copyRoot, rel, size, progress); err != nil {
		return err
	}
	if err := retry(ctx, deps, func() error { return fsx.RootRename(copyRoot, rel+fsx.PartSuffix, rel) }); err != nil {
		_ = copyRoot.Remove(rel + fsx.PartSuffix)
		return Errorf(KindWarning, err, "err.copyWrite", rel)
	}
	return nil
}

// writeCopyPart copies rel from the disk to rel.part in the copy: synced,
// read back and compared with the SHA-256 computed while copying, and for
// an archive also with its .sha256 file on the disk. On a failure no .part
// file is left.
func writeCopyPart(ctx context.Context, diskRoot, copyRoot *os.Root, rel string, size int64, progress func(uint64)) (err error) {
	part := rel + fsx.PartSuffix
	defer func() {
		if err != nil {
			_ = copyRoot.Remove(part)
		}
	}()
	src, err := fsx.OpenRegular(diskRoot, rel)
	if err != nil {
		return Errorf(KindWarning, err, "err.copyRead", rel)
	}
	defer func() { _ = src.Close() }() // read-only
	dst, err := fsx.CreateExclusive(copyRoot, part, 0o600)
	if err != nil {
		return Errorf(KindWarning, err, "err.copyWrite", rel)
	}
	h := sha256.New()
	n, cerr := io.Copy(io.MultiWriter(dst, h, progressWriter(progress)), ctxReader{ctx, io.LimitReader(src, size+1)})
	serr := dst.Sync()
	clerr := dst.Close()
	if cerr != nil {
		if ctx.Err() != nil {
			return Errorf(KindWarning, ctx.Err(), "err.cancelled")
		}
		return Errorf(KindWarning, cerr, "err.copyWrite", rel)
	}
	if err := errors.Join(serr, clerr); err != nil {
		return Errorf(KindWarning, err, "err.copyWrite", rel)
	}
	if n != size {
		return Errorf(KindWarning, errors.New("the file changed on the disk while it was copied"), "err.copyRead", rel)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if testHookCopyPart != nil {
		if err := testHookCopyPart(copyRoot, part); err != nil {
			return Errorf(KindWarning, err, "err.copyWrite", rel)
		}
	}
	got, gotSize, err := HashFile(ctx, copyRoot, part)
	if err != nil {
		if ctx.Err() != nil {
			return Errorf(KindWarning, ctx.Err(), "err.cancelled")
		}
		return Errorf(KindWarning, err, "err.copyWrite", rel)
	}
	if got != sum || gotSize != size {
		return Errorf(KindWarning, errors.New("the copy read back differs from what was written"), "err.copyVerify", rel)
	}
	if copyArchiveRe.MatchString(path.Base(rel)) {
		want, err := shaOf(diskRoot, rel)
		if err != nil || !strings.EqualFold(want, sum) {
			return Errorf(KindWarning, errors.New("the archive does not match its .sha256 file on the disk"), "err.copyVerify", rel)
		}
	}
	return nil
}

type progressWriter func(uint64)

func (p progressWriter) Write(b []byte) (int, error) {
	if p != nil {
		p(uint64(len(b)))
	}
	return len(b), nil
}

// copyReportFile copies report.txt of the current folder after it was
// written (it holds the result of the copy too). A failure is only logged.
func copyReportFile(ctx context.Context, deps *Deps, cfg *config.Config, c *Candidate, diskRoot *os.Root, folder string) {
	t, err := openCopy(ctx, deps, cfg, c, false)
	if err != nil || t.root == nil {
		return
	}
	defer t.close()
	if _, ok := t.state.Folders[folder]; !ok {
		return
	}
	rel := path.Join(folder, ReportFile)
	info, err := diskRoot.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxReportCopy {
		return
	}
	if err := copyOneFile(ctx, deps, diskRoot, t.root, rel, info.Size(), nil); err != nil {
		deps.Log.Warn("report not copied", "err", err)
	}
}

// retry runs fn until it succeeds, at most 6 times, waiting 1, 2, 4, 8 and
// 10 seconds in between: a sync program such as OneDrive can lock a file
// for a moment while it uploads it. A missing file is not retried.
func retry(ctx context.Context, deps *Deps, fn func() error) error {
	wait := time.Second
	var err error
	for i := 0; ; i++ {
		if err = fn(); err == nil || errors.Is(err, fs.ErrNotExist) || i == 5 {
			return err
		}
		if serr := deps.sleep(ctx, wait); serr != nil {
			return err
		}
		wait = min(wait*2, 10*time.Second)
	}
}

func msgPrinter(d *Deps) msg.Printer { return msg.Printer{Lang: d.Lang} }

func (d *Deps) copySpace(p string) (uint64, uint64, error) {
	if d.CopySpace != nil {
		return d.CopySpace(p)
	}
	return volume.PathSpace(p)
}

func (d *Deps) isRemote(p string) bool {
	if d.IsRemote != nil {
		return d.IsRemote(p)
	}
	return volume.IsRemotePath(p)
}

// dryRunCopy says what the copy would do, without writing anything.
func dryRunCopy(ctx context.Context, deps *Deps, cfg *config.Config, c *Candidate, diskRoot *os.Root, state *DiskState, current string, encrypted bool, now time.Time) *CopyPlan {
	plan := &CopyPlan{Path: cfg.CopyPath, WouldCopy: []string{}, WouldRemove: []string{}}
	p := msgPrinter(deps)
	if !encrypted {
		plan.Problem = p.T("msg.copyNotEncrypted")
		return plan
	}
	t, err := openCopy(ctx, deps, cfg, c, false)
	if err != nil {
		plan.Problem = errorText(p, err)
		return plan
	}
	defer t.close()
	items, _, err := planCopy(deps, diskRoot, state, cfg, t, c.Reg.Name, current, now)
	if err != nil {
		plan.Problem = errorText(p, Errorf(KindWarning, err, "err.copyRead", c.Reg.Name))
		return plan
	}
	// The current folder is copied after the backup, also when it is not on
	// the disk yet.
	if len(items) == 0 || items[0].folder.Rel != current {
		plan.WouldCopy = append(plan.WouldCopy, current)
	}
	for _, it := range items {
		plan.WouldCopy = append(plan.WouldCopy, it.folder.Rel)
	}
	if t.root == nil {
		return plan
	}
	// What rotation would remove once these folders are in the copy.
	folders, err := copyFolders(t.root, t.state, cfg)
	if err != nil {
		return plan
	}
	in := map[string]bool{}
	for _, f := range folders {
		in[f.Rel] = true
	}
	for _, it := range items {
		if !in[it.folder.Rel] {
			folders = append(folders, rotate.Folder{Rel: it.folder.Rel, Period: it.folder.Period, When: it.rec.Time})
		}
	}
	if !in[current] && (len(items) == 0 || items[0].folder.Rel != current) {
		per := week.For(now, cfg.Schedule)
		folders = append(folders, rotate.Folder{Rel: current, Period: per, When: now})
	}
	sort.Slice(folders, func(i, j int) bool { return folders[i].When.Before(folders[j].When) })
	pol := rotate.Policy{KeepPerDisk: cfg.CopyKeep, KeepMinDays: cfg.CopyKeepMinDays}
	for _, f := range rotate.Plan(folders, pol, now, current) {
		plan.WouldRemove = append(plan.WouldRemove, f.Rel)
	}
	return plan
}
