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
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/archive"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/rotate"
	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/volume"
	"github.com/macsnoeren/backup-usb/internal/week"
)

func TestCopyable(t *testing.T) {
	for name, want := range map[string]bool{
		"Data.zip.age":        true,
		"Data.zip.age.sha256": true,
		"Data.index.age":      true,
		"report.txt":          false, // only the report of this run
		".x-Data.zip.age":     true,  // archiveName allows a prefix
		"Data.zip":            false, // never unencrypted data
		"Data.zip.sha256":     false,
		"Data.index.gz":       false,
		"Data.zip.age.part":   false,
		"keys.json":           false,
		"../x.zip.age":        false,
		"Da ta.zip.age":       false,
		"Data.index.age.part": false,
		"notes.txt":           false,
	} {
		if copyable(name) != want {
			t.Errorf("copyable(%q) = %v", name, !want)
		}
	}
}

func TestFitCopy(t *testing.T) {
	mb := uint64(1 << 20)
	items := []copyItem{
		{folder: rotate.Folder{Rel: "2026/47"}, bytes: 100 * mb},
		{folder: rotate.Folder{Rel: "2026/45"}, bytes: 300 * mb},
		{folder: rotate.Folder{Rel: "2026/43"}, bytes: 10 * mb},
	}
	now, later, ok := fitCopy(items, "2026/47", 320*mb)
	if !ok || len(now) != 2 || now[1].folder.Rel != "2026/43" || len(later) != 1 || later[0].folder.Rel != "2026/45" {
		t.Fatalf("fit: %v %v %v", now, later, ok)
	}
	// 100 MB + 5% + 100 MB = 205 MB for the current folder alone.
	if now, later, ok := fitCopy(items, "2026/47", 210*mb); !ok || len(now) != 1 || len(later) != 2 {
		t.Fatalf("210 MB: %v %v %v", now, later, ok)
	}
	if now, later, ok := fitCopy(items, "2026/47", 205*mb-1); ok || len(now) != 0 || len(later) != 3 {
		t.Fatalf("current does not fit: %v %v %v", now, later, ok)
	}
}

// copyEnv is a disk folder with one encrypted-looking archive and an empty
// copy folder.
type copyEnv struct {
	disk, copy *os.Root
	deps       *Deps
}

func newCopyEnv(t *testing.T) *copyEnv {
	diskDir := t.TempDir()
	content := strings.Repeat("x", 5000)
	testutil.WriteFile(t, diskDir, "2026/47/Data.zip.age", content)
	sum, _, _ := hashString(content)
	testutil.WriteFile(t, diskDir, "2026/47/Data.zip.age.sha256", archive.ManifestLine(sum, "Data.zip.age"))
	testutil.WriteFile(t, diskDir, "2026/47/Data.index.age", "index")
	testutil.WriteFile(t, diskDir, "2026/47/Data.zip", "plaintext")
	dr, err := os.OpenRoot(diskDir)
	if err != nil {
		t.Fatal(err)
	}
	cr, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dr.Close(); cr.Close() })
	return &copyEnv{disk: dr, copy: cr, deps: &Deps{Sleep: func(context.Context, time.Duration) error { return nil }}}
}

func hashString(s string) (string, int64, error) {
	dir, err := os.MkdirTemp("", "h")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte(s), 0o600); err != nil {
		return "", 0, err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return "", 0, err
	}
	defer r.Close()
	return HashFile(context.Background(), r, "f")
}

func (e *copyEnv) folder(t *testing.T) copyTarget {
	if err := e.copy.MkdirAll("2026/47", 0o700); err != nil {
		t.Fatal(err)
	}
	return copyTarget{root: e.copy, state: newCopyState()}
}

func TestCopyOneFile(t *testing.T) {
	e := newCopyEnv(t)
	e.folder(t)
	if err := copyOneFile(context.Background(), e.deps, e.disk, e.copy, "2026/47/Data.zip.age", 5000, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(e.copy.Name(), "2026", "47", "Data.zip.age"))
	if err != nil || len(got) != 5000 {
		t.Fatalf("copy: %d %v", len(got), err)
	}
	if exists(e.copy, "2026/47/Data.zip.age.part") {
		t.Fatal("part file left")
	}
	if goruntime.GOOS != "windows" {
		st, _ := os.Stat(filepath.Join(e.copy.Name(), "2026", "47", "Data.zip.age"))
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", st.Mode())
		}
	}
}

// A copy that differs when read back never gets its name.
func TestCopyDamagedIsNotRenamed(t *testing.T) {
	e := newCopyEnv(t)
	e.folder(t)
	testHookCopyPart = func(root *os.Root, part string) error {
		f, err := root.OpenFile(part, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteAt([]byte("y"), 10)
		return err
	}
	defer func() { testHookCopyPart = nil }()
	err := copyOneFile(context.Background(), e.deps, e.disk, e.copy, "2026/47/Data.zip.age", 5000, nil)
	var ae *Error
	if !errors.As(err, &ae) || ae.Key != "err.copyVerify" {
		t.Fatalf("err = %v", err)
	}
	if exists(e.copy, "2026/47/Data.zip.age") || exists(e.copy, "2026/47/Data.zip.age.part") {
		t.Fatal("damaged copy kept")
	}
}

// An archive that does not match its .sha256 on the disk is not copied.
func TestCopyChecksDiskHash(t *testing.T) {
	e := newCopyEnv(t)
	e.folder(t)
	testutil.WriteFile(t, e.disk.Name(), "2026/47/Data.zip.age.sha256", archive.ManifestLine(strings.Repeat("0", 64), "Data.zip.age"))
	err := copyOneFile(context.Background(), e.deps, e.disk, e.copy, "2026/47/Data.zip.age", 5000, nil)
	var ae *Error
	if !errors.As(err, &ae) || ae.Key != "err.copyVerify" || exists(e.copy, "2026/47/Data.zip.age") {
		t.Fatalf("err = %v", err)
	}
}

// Cancelling during a copy leaves no part file.
func TestCopyCancelLeavesNoPart(t *testing.T) {
	e := newCopyEnv(t)
	tgt := e.folder(t)
	ctx, cancel := context.WithCancel(context.Background())
	files, err := copyableFiles(e.disk, "2026/47")
	if err != nil {
		t.Fatal(err)
	}
	it := copyItem{folder: rotate.Folder{Rel: "2026/47"}, files: files}
	err = copyFolder(ctx, e.deps, e.disk, &tgt, it, "BACKUP1", time.Now(), func(uint64) { cancel() })
	if err == nil {
		t.Fatal("no error after cancel")
	}
	tree := testutil.Tree(t, e.copy.Name())
	for name := range tree {
		if strings.HasSuffix(name, ".part") {
			t.Fatalf("part file left: %s", name)
		}
	}
	if _, ok := tgt.state.Folders["2026/47"]; ok {
		t.Fatal("cancelled folder recorded")
	}
}

func TestCopyFolderAndSameFiles(t *testing.T) {
	e := newCopyEnv(t)
	tgt := e.folder(t)
	testutil.WriteFile(t, e.copy.Name(), "2026/47/Old.zip.age", "stale")
	testutil.WriteFile(t, e.copy.Name(), "2026/47/mine.txt", "not ours")
	files, _ := copyableFiles(e.disk, "2026/47")
	if len(files) != 3 || files[2].name != "Data.zip.age.sha256" {
		t.Fatalf("files %v", files)
	}
	it := copyItem{folder: rotate.Folder{Rel: "2026/47"}, files: files, rec: FolderRecord{Time: time.Now(), Keys: []string{"k"}}}
	if err := copyFolder(context.Background(), e.deps, e.disk, &tgt, it, "BACKUP1", time.Now(), nil); err != nil {
		t.Fatal(err)
	}
	if exists(e.copy, "2026/47/Old.zip.age") || !exists(e.copy, "2026/47/mine.txt") || exists(e.copy, "2026/47/Data.zip") {
		t.Fatal("stale archive kept, other file removed, or plaintext copied")
	}
	if !sameFiles(e.disk, e.copy, "2026/47", files) {
		t.Fatal("copy differs right after copying")
	}
	st, err := ReadCopyState(e.copy)
	if err != nil || st.Folders["2026/47"].Disk != "BACKUP1" {
		t.Fatalf("state %+v %v", st, err)
	}
	testutil.WriteFile(t, e.copy.Name(), "2026/47/Data.zip.age.sha256", archive.ManifestLine(strings.Repeat("1", 64), "Data.zip.age"))
	if sameFiles(e.disk, e.copy, "2026/47", files) {
		t.Fatal("a different .sha256 counts as the same")
	}
}

func TestReadCopyStateRefusesOtherFiles(t *testing.T) {
	r, _ := os.OpenRoot(t.TempDir())
	defer r.Close()
	if _, err := ReadCopyState(r); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	for _, data := range []string{`{"version":1,"patterns":[],"folders":{}}`, `{"version":1,"kind":"disk"}`, `not json`, `{"kind":"copy","extra":1}`} {
		testutil.WriteFile(t, r.Name(), "keys.json", data)
		if _, err := ReadCopyState(r); !errors.Is(err, errNotCopy) {
			t.Errorf("%s: %v", data, err)
		}
	}
	testutil.WriteFile(t, r.Name(), "keys.json", `{"version":1,"kind":"copy"}`)
	if st, err := ReadCopyState(r); err != nil || st.Folders == nil {
		t.Fatalf("copy: %v", err)
	}
}

func TestRetry(t *testing.T) {
	var waits []time.Duration
	deps := &Deps{Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	n := 0
	err := retry(context.Background(), deps, func() error { n++; return errors.New("locked") })
	if err == nil || n != 6 || len(waits) != 5 || waits[4] != 10*time.Second || waits[0] != time.Second {
		t.Fatalf("n=%d waits=%v err=%v", n, waits, err)
	}
	n = 0
	if err := retry(context.Background(), deps, func() error {
		n++
		if n < 3 {
			return errors.New("locked")
		}
		return nil
	}); err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	n = 0
	if err := retry(context.Background(), deps, func() error { n++; return fs.ErrNotExist }); !errors.Is(err, fs.ErrNotExist) || n != 1 {
		t.Fatalf("not exist retried: %d", n)
	}
}

func exists(r *os.Root, rel string) bool {
	_, err := r.Lstat(rel)
	return err == nil
}

// A disk never replaces a folder in the copy that came from another disk,
// and replaces its own only with a backup that is not older.
func TestPlanCopyOnlyReplacesOwnFolders(t *testing.T) {
	e := newCopyEnv(t)
	tgt := e.folder(t)
	testutil.WriteFile(t, e.copy.Name(), "2026/47/Data.zip.age", "other")
	testutil.WriteFile(t, e.copy.Name(), "2026/47/Data.zip.age.sha256", strings.Repeat("1", 64)+"  Data.zip.age\n")
	made := time.Date(2026, 11, 18, 10, 0, 0, 0, time.Local)
	cfg := config.Defaults()
	state := &DiskState{Version: 1, Patterns: []PatternRecord{}, Folders: map[string]FolderRecord{"2026/47": {Time: made}}}
	for _, tc := range []struct {
		from string
		at   time.Time
		want int
	}{
		{"BACKUP2", made.Add(-time.Hour), 0},
		{"backup1", made.Add(time.Hour), 0}, // the copy is newer
		{"backup1", made, 1},                // re-wrapped: same time, other files
		{"BACKUP1", made.Add(-time.Hour), 1},
	} {
		tgt.state.Folders["2026/47"] = CopyFolder{Disk: tc.from, Time: tc.at}
		items, _, err := planCopy(e.deps, e.disk, state, cfg, &tgt, "BACKUP1", "2026/48", made.Add(48*time.Hour))
		if err != nil || len(items) != tc.want {
			t.Errorf("from %s at %v: %d items, %v", tc.from, tc.at, len(items), err)
		}
	}
}

// Only part files the copy itself writes are cleaned up.
func TestCleanupCopyPartsOnlyOwn(t *testing.T) {
	e := newCopyEnv(t)
	tgt := e.folder(t)
	tgt.state.Folders["2026/47"] = CopyFolder{Disk: "BACKUP1"}
	for _, f := range []string{"keys.json.part", "2026/47/Data.zip.age.part", "2026/47/report.txt.part", "2026/47/notes.txt.part", "2026/45/Data.zip.age.part", "Downloads/film.zip.part"} {
		testutil.WriteFile(t, e.copy.Name(), f, "x")
	}
	if n := cleanupCopyParts(e.copy, tgt.state, nil); n != 3 {
		t.Fatalf("removed %d", n)
	}
	for f, want := range map[string]bool{"keys.json.part": false, "2026/47/Data.zip.age.part": false, "2026/47/report.txt.part": false, "2026/47/notes.txt.part": true, "2026/45/Data.zip.age.part": true, "Downloads/film.zip.part": true} {
		if exists(e.copy, f) != want {
			t.Errorf("%s: exists=%v", f, !want)
		}
	}
	if n := cleanupCopyParts(e.copy, tgt.state, []string{"2026/45"}); n != 1 {
		t.Fatalf("planned folder: removed %d", n)
	}
}

// A cancelled first copy leaves a copy folder that the next run accepts.
func TestCopyCancelledFirstCopyCanContinue(t *testing.T) {
	disks := testutil.FakeDisks(t, "BACKUP1")
	mount := disks.Disk("BACKUP1").Mount
	content := strings.Repeat("x", 5000)
	sum, _, _ := hashString(content)
	testutil.WriteFile(t, mount, "Backup/2026/47/Data.zip.age", content)
	testutil.WriteFile(t, mount, "Backup/2026/47/Data.zip.age.sha256", archive.ManifestLine(sum, "Data.zip.age"))
	diskRoot, err := os.OpenRoot(filepath.Join(mount, "Backup"))
	if err != nil {
		t.Fatal(err)
	}
	defer diskRoot.Close()
	cfg := config.Defaults()
	cfg.Sources = []config.Source{{Tag: "Data", Path: t.TempDir()}}
	cfg.CopyPath = filepath.Join(t.TempDir(), "copies")
	made := time.Date(2026, 11, 18, 10, 0, 0, 0, time.Local)
	state := &DiskState{Version: 1, Folders: map[string]FolderRecord{"2026/47": {Time: made}}}
	ctx, cancel := context.WithCancel(context.Background())
	deps := &Deps{ConfigDir: t.TempDir(), Finder: disks.Finder(), Sleep: func(context.Context, time.Duration) error { return nil },
		CopySpace: func(string) (uint64, uint64, error) { return 1 << 40, 1 << 40, nil },
		Events: func(ev Event) {
			if ev.Event == "progress" {
				cancel()
			}
		}}
	c := &Candidate{Vol: volume.Volume{Mount: mount}}
	c.Reg.Name = "BACKUP1"
	if rep := copyAfterBackup(ctx, deps, cfg, c, diskRoot, state, "2026/47", true, made); rep.Status != StatusFailed {
		t.Fatalf("cancelled: %+v", rep)
	}
	deps.Events = nil
	rep := copyAfterBackup(context.Background(), deps, cfg, c, diskRoot, state, "2026/47", true, made)
	if rep.Status != StatusOK || len(rep.Copied) != 1 {
		t.Fatalf("after the cancel: %+v", rep)
	}
}

// keys.json of the copy may have been changed by anyone who can write the
// (synced) copy folder: reading it never panics, and what it accepts is
// always the state of a copy.
func FuzzReadCopyState(f *testing.F) {
	f.Add([]byte(`{"version":1,"kind":"copy","patterns":[{"pattern":"{year}\\{week}","schedule":"isoWeek"}],"folders":{"2026/47":{"disk":"BACKUP1","time":"2026-11-18T10:00:00Z","copied":"2026-11-18T10:00:00Z"}}}`))
	f.Add([]byte(`{"version":1,"patterns":[],"folders":{}}`))
	f.Add([]byte(`{"kind":"copy","folders":null}`))
	dir := f.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		f.Fatal(err)
	}
	f.Cleanup(func() { root.Close() })
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, "keys.json"), data, 0o600); err != nil {
			t.Skip()
		}
		st, err := ReadCopyState(root)
		if err != nil {
			return
		}
		if st.Kind != "copy" || st.Folders == nil {
			t.Fatalf("accepted %+v", st)
		}
		_ = st.RotationPatterns()
	})
}

// A keys.json in the copy that someone changed cannot make rotation delete
// the folder of this run (through a folder around it) or files the copy did
// not write.
func TestRotateCopyCraftedState(t *testing.T) {
	e := newCopyEnv(t)
	cfg := config.Defaults()
	cfg.Schedule = week.Day
	cfg.FolderPattern = `{year}-{month}\{day}`
	cfg.CopyKeep = 1
	for _, f := range []string{"2026-11/27/Data.zip.age", "2026_11_26/Data.zip.age", "2024-05/Data.zip.age", "2024-05/photo.jpg"} {
		testutil.WriteFile(t, e.copy.Name(), f, "x")
	}
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)
	st := newCopyState()
	st.Patterns = []PatternRecord{{Pattern: `{year}-{month}`, Schedule: week.Month}, {Pattern: `{year}_{month}_{day}`, Schedule: week.Day}}
	st.Folders["2026-11"] = CopyFolder{Disk: "BACKUP1", Time: now.Add(-48 * time.Hour)}
	st.Folders["2026_11_26"] = CopyFolder{Disk: "BACKUP1", Time: now.Add(-24 * time.Hour)}
	st.Folders["2024-05"] = CopyFolder{Disk: "BACKUP1", Time: time.Date(2024, 5, 3, 0, 0, 0, 0, time.Local)}
	st.Folders["2026-11/27"] = CopyFolder{Disk: "BACKUP1", Time: now}
	tgt := &copyTarget{root: e.copy, state: st}
	removed, err := rotateCopy(context.Background(), e.deps, cfg, tgt, "2026-11/27", now)
	if err != nil {
		t.Fatal(err)
	}
	if !exists(e.copy, "2026-11/27/Data.zip.age") {
		t.Fatalf("the folder of this run was deleted (removed %v)", removed)
	}
	if !exists(e.copy, "2024-05/photo.jpg") || exists(e.copy, "2024-05/Data.zip.age") {
		t.Fatal("only the files the copy writes may go")
	}
	for _, r := range removed {
		if r == "2024-05" || r == "2026-11" {
			t.Fatalf("%s counted as removed", r)
		}
	}
}

// Rotation runs only when this run copied the folder of this run, not
// because keys.json says the folder is there.
func TestCopyNoRotationWithoutCopy(t *testing.T) {
	disks := testutil.FakeDisks(t, "BACKUP1")
	mount := disks.Disk("BACKUP1").Mount
	content := strings.Repeat("x", 5000)
	sum, _, _ := hashString(content)
	testutil.WriteFile(t, mount, "Backup/2026/47/Data.zip.age", content)
	testutil.WriteFile(t, mount, "Backup/2026/47/Data.zip.age.sha256", archive.ManifestLine(sum, "Data.zip.age"))
	diskRoot, err := os.OpenRoot(filepath.Join(mount, "Backup"))
	if err != nil {
		t.Fatal(err)
	}
	defer diskRoot.Close()
	cfg := config.Defaults()
	cfg.Sources = []config.Source{{Tag: "Data", Path: t.TempDir()}}
	cfg.CopyPath = t.TempDir()
	cfg.CopyKeep = 1
	made := time.Date(2026, 11, 18, 10, 0, 0, 0, time.Local)
	// The copy claims a newer 2026/47 of this disk, and has old folders.
	st := newCopyState()
	st.Patterns = []PatternRecord{{Pattern: cfg.FolderPattern, Schedule: cfg.Schedule}}
	st.Folders["2026/47"] = CopyFolder{Disk: "BACKUP1", Time: made.Add(time.Hour)}
	for _, rel := range []string{"2026/40", "2026/41"} {
		testutil.WriteFile(t, cfg.CopyPath, rel+"/Data.zip.age", "old")
		st.Folders[rel] = CopyFolder{Disk: "BACKUP1", Time: made.Add(-30 * 24 * time.Hour)}
	}
	data, _ := json.Marshal(st)
	testutil.WriteFile(t, cfg.CopyPath, "keys.json", string(data))
	deps := &Deps{ConfigDir: t.TempDir(), Finder: disks.Finder(), Sleep: func(context.Context, time.Duration) error { return nil },
		CopySpace: func(string) (uint64, uint64, error) { return 1 << 40, 1 << 40, nil }}
	c := &Candidate{Vol: volume.Volume{Mount: mount}}
	c.Reg.Name = "BACKUP1"
	state := &DiskState{Version: 1, Folders: map[string]FolderRecord{"2026/47": {Time: made}}}
	rep := copyAfterBackup(context.Background(), deps, cfg, c, diskRoot, state, "2026/47", true, made)
	if len(rep.Removed) != 0 || !exists2(cfg.CopyPath, "2026/40/Data.zip.age") {
		t.Fatalf("rotated without a copy: %+v", rep)
	}
}

func exists2(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// A disk name from keys.json of the copy is only shown when it is valid.
func TestCopyDiskNameShownSafely(t *testing.T) {
	st := newCopyState()
	st.Folders["2026/47"] = CopyFolder{Disk: "BACKUP1"}
	st.Folders["2026/45"] = CopyFolder{Disk: "\x1b]0;evil\x07"}
	d := &openedDisk{copy: st}
	d.Reg.Name = CopySourceName
	if d.diskOf("2026/47") != "BACKUP1" || d.diskOf("2026/45") != CopySourceName || d.diskOf("2026/01") != CopySourceName {
		t.Fatal(d.diskOf("2026/45"))
	}
}
