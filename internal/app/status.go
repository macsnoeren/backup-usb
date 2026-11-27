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
	"time"

	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/fsx"
	"github.com/macsnoeren/backup-usb/internal/week"
)

// DiskStatus is one connected backup disk.
type DiskStatus struct {
	Name       string     `json:"name"`
	Device     string     `json:"device"`
	Mount      string     `json:"mount"`
	Health     string     `json:"health"`
	FreeBytes  uint64     `json:"freeBytes"`
	TotalBytes uint64     `json:"totalBytes"`
	Folders    int        `json:"folders"`
	LastBackup *time.Time `json:"lastBackup,omitempty"`
	Due        bool       `json:"due"`
	// NeedsUpdate is set when the disk holds backups for a retired key
	// (see keys rewrap).
	NeedsUpdate bool `json:"needsUpdate"`
}

// StatusReport is what status shows.
type StatusReport struct {
	Period string `json:"period"`
	// Due are the disks that can be used now.
	Due []string `json:"due"`
	// Done is set when this period has its backup already (on Due).
	Done bool `json:"done"`
	// Next are the disks whose turn it is after this period.
	Next      []string     `json:"next"`
	Encrypted bool         `json:"encrypted"`
	Disks     []DiskStatus `json:"disks"`
	// BreakglassTested is when the break-glass key last worked; nil if it
	// was never tested.
	BreakglassTested *time.Time `json:"breakglassTested,omitempty"`
	// Copy is the copy folder, when copyPath is set.
	Copy *CopyStatus `json:"copy,omitempty"`
}

// CopyStatus describes the copy folder.
type CopyStatus struct {
	Path      string `json:"path"`
	Available bool   `json:"available"`
	Folders   int    `json:"folders"`
	// LastCopy is when a folder was last copied.
	LastCopy  *time.Time `json:"lastCopy,omitempty"`
	FreeBytes uint64     `json:"freeBytes,omitempty"`
	// NeedsUpdate is set when the copy holds backups for a retired key.
	NeedsUpdate bool `json:"needsUpdate"`
	// Problem says why the copy cannot be read.
	Problem string `json:"problem,omitempty"`
}

// copyStatus reads the copy folder; it never writes anything.
func copyStatus(deps *Deps, cfg *config.Config, current map[string]bool) *CopyStatus {
	cs := &CopyStatus{Path: cfg.CopyPath}
	d, err := openCopySource(cfg)
	if err != nil {
		cs.Problem = errorText(msgPrinter(deps), err)
		return cs
	}
	defer func() { _ = d.root.Close() }()
	cs.Available = true
	cs.Folders = countBackups(d.folders, deps.Now())
	for _, f := range d.copy.Folders {
		if cs.LastCopy == nil || f.Copied.After(*cs.LastCopy) {
			t := f.Copied
			cs.LastCopy = &t
		}
	}
	if free, _, err := deps.copySpace(cfg.CopyPath); err == nil {
		cs.FreeBytes = free
	}
	cs.NeedsUpdate = copyNeedsUpdate(d.copy, current)
	return cs
}

// copyNeedsUpdate reports whether the copy has folders encrypted for a key
// that is no longer in the recipients file.
func copyNeedsUpdate(st *CopyState, current map[string]bool) bool {
	ds := &DiskState{Folders: map[string]FolderRecord{}}
	for rel, f := range st.Folders {
		ds.Folders[rel] = FolderRecord{Time: f.Time, Keys: f.Keys}
	}
	return needsUpdate(ds, current)
}

// Status describes the connected backup disks. It needs no password.
func Status(ctx context.Context, deps *Deps, cfg *config.Config) (*StatusReport, error) {
	reg, err := LoadRegistry(deps.ConfigDir, cfg)
	if err != nil {
		return nil, err
	}
	now := deps.Now()
	per := week.For(now, cfg.Schedule)
	turn, _, err := chooseDisks(deps, cfg, reg, per)
	if err != nil {
		return nil, err
	}
	due := turn.Due
	rep := &StatusReport{Period: per.Label(), Due: due, Done: turn.Done, Next: turn.Next, Disks: []DiskStatus{}}
	if due == nil {
		rep.Due = []string{}
	}
	if rep.Next == nil {
		rep.Next = []string{}
	}
	if t, ok := BreakglassTested(deps.ConfigDir, cfg); ok {
		rep.BreakglassTested = &t
	}
	if enc, err := encryptionFor(deps.ConfigDir, cfg); err == nil && enc != nil {
		rep.Encrypted = true
	}
	f, err := scanDisks(ctx, deps, reg, cfg.RequireHardwareSerial, "")
	if err != nil {
		return nil, Errorf(KindIO, err, "err.listDisks")
	}
	current := currentFingerprints(deps.ConfigDir, cfg)
	for _, c := range f.known {
		ds := DiskStatus{Name: c.Reg.Name, Device: c.Vol.Device, Mount: c.Vol.Mount, Health: string(deps.Finder.Health(ctx, c.Vol)), Due: containsFold(due, c.Reg.Name)}
		ds.FreeBytes, ds.TotalBytes, _ = deps.Finder.Space(ctx, c.Vol)
		root, err := fsx.OpenDiskRoot(c.Vol.Mount, cfg.TargetFolder, false)
		if err == nil {
			if folders, err := periodFolders(root, cfg); err == nil {
				ds.Folders = countBackups(folders, now)
			}
			if lb := ReadLastBackup(root); lb != nil {
				t := lb.Time
				ds.LastBackup = &t
			}
			if st, err := ReadDiskState(root); err == nil {
				ds.NeedsUpdate = needsUpdate(st, current)
			}
			_ = root.Close()
		} else if !errors.Is(err, fs.ErrNotExist) {
			deps.Log.Warn("cannot open backup folder", "disk", c.Reg.Name, "err", err)
		}
		rep.Disks = append(rep.Disks, ds)
	}
	if cfg.CopyPath != "" {
		rep.Copy = copyStatus(deps, cfg, current)
	}
	return rep, nil
}

// currentFingerprints are the fingerprints in the recipients file now.
func currentFingerprints(dir string, cfg *config.Config) map[string]bool {
	out := map[string]bool{}
	if rec, err := ReadRecipients(cfg.RecipientsPath(dir)); err == nil {
		for _, fp := range rec.Fingerprints() {
			out[fp] = true
		}
	}
	return out
}

// needsUpdate reports whether a disk has folders encrypted for a key that
// is no longer in the recipients file.
func needsUpdate(st *DiskState, current map[string]bool) bool {
	if len(current) == 0 {
		return false
	}
	for _, f := range st.Folders {
		for _, k := range f.Keys {
			if !current[k] {
				return true
			}
		}
	}
	return false
}
