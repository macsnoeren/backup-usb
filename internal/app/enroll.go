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
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/disk"
	"github.com/macsnoeren/backup-usb/internal/fsx"
	"github.com/macsnoeren/backup-usb/internal/secmem"
	"github.com/macsnoeren/backup-usb/internal/sign"
	"github.com/macsnoeren/backup-usb/internal/volume"
)

// EnrollOptions are the arguments of enroll.
type EnrollOptions struct {
	Target string
	Name   string
	Force  bool
	Key    *secmem.Buffer // operator signing key
}

// NewUUID returns a random version 4 UUID.
func NewUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// findVolume returns the connected volume matching target, mounted. A drive
// or device goes before a label: whoever made a disk chose its label, and
// "E:\" as the label of another disk must not take the place of drive E:.
func findVolume(ctx context.Context, deps *Deps, target string) (volume.Volume, error) {
	vols, err := deps.Finder.Volumes(ctx)
	if err != nil {
		return volume.Volume{}, Errorf(KindIO, err, "err.listDisks")
	}
	i := slices.IndexFunc(vols, func(v volume.Volume) bool { return matchesPath(v, target) })
	if i < 0 {
		i = slices.IndexFunc(vols, func(v volume.Volume) bool { return matchesTarget(v, target) })
	}
	if i >= 0 {
		v := vols[i]
		if v.Mount == "" {
			m, undo, err := deps.Finder.Mount(ctx, v)
			if err != nil {
				return v, Errorf(KindDiskCheck, err, "err.mount", target)
			}
			deps.trackMount(undo)
			v = m
		}
		return v, nil
	}
	return volume.Volume{}, Errorf(KindNoDisk, nil, "err.noSuchDisk", target)
}

// Enroll registers a disk: it writes a signed Backup/disk-id.json with a new
// UUID and the serial numbers of the disk, and adds the disk to the signed
// registration list.
func Enroll(ctx context.Context, deps *Deps, cfg *config.Config, o EnrollOptions) (*disk.Registration, error) {
	if o.Key == nil {
		return nil, Errorf(KindUsage, nil, "err.needKeysInit")
	}
	// "copy" stands for the copy folder in the list of disks to update
	// after a key change.
	if !disk.ValidName(o.Name) || strings.EqualFold(o.Name, CopySourceName) {
		return nil, Errorf(KindUsage, nil, "err.diskName", o.Name)
	}
	reg, err := LoadRegistry(deps.ConfigDir, cfg)
	if err != nil {
		return nil, err
	}
	if r, i := reg.Find(o.Name); r != nil {
		if !o.Force {
			return nil, Errorf(KindUsage, nil, "err.diskRegistered", o.Name)
		}
		reg.Disks = append(reg.Disks[:i], reg.Disks[i+1:]...)
	}
	v, err := findVolume(ctx, deps, o.Target)
	if err != nil {
		return nil, err
	}
	if v.VolumeSerial == "" || v.PartitionID == "" {
		return nil, Errorf(KindDiskCheck, nil, "err.noSerials", o.Target)
	}
	for i := range reg.Disks {
		if strings.EqualFold(reg.Disks[i].VolumeSerial, v.VolumeSerial) && strings.EqualFold(reg.Disks[i].PartitionID, v.PartitionID) {
			if !o.Force {
				return nil, Errorf(KindUsage, nil, "err.diskRegistered", reg.Disks[i].Name)
			}
			reg.Disks = append(reg.Disks[:i], reg.Disks[i+1:]...)
			break
		}
	}
	id, err := NewUUID()
	if err != nil {
		return nil, Errorf(KindIO, err, "err.keygen")
	}
	r := disk.Registration{
		Name: o.Name, ID: id, VolumeSerial: v.VolumeSerial, PartitionID: v.PartitionID,
		HardwareSerial: v.HardwareSerial, Enrolled: deps.Now().Format(time.DateOnly),
	}
	// Registry first: if writing the disk fails, the new entry only makes
	// a disk unknown that was not enrolled yet; the other order could leave
	// a disk whose new UUID is in no registry.
	reg.Disks = append(reg.Disks, r)
	if err := SaveRegistry(deps.ConfigDir, cfg, reg, o.Key); err != nil {
		return nil, err
	}
	if err := writeIDFile(v.Mount, r, o.Key); err != nil {
		return nil, err
	}
	deps.Log.Info("disk enrolled", "name", r.Name, "id", r.ID, "volumeSerial", r.VolumeSerial)
	return &r, nil
}

func writeIDFile(mount string, r disk.Registration, key *secmem.Buffer) error {
	idf := disk.IDFile{Version: 1, ID: r.ID, Name: r.Name, VolumeSerial: r.VolumeSerial, PartitionID: r.PartitionID, HardwareSerial: r.HardwareSerial, Enrolled: r.Enrolled}
	raw, err := json.Marshal(idf)
	if err != nil {
		return Errorf(KindIO, err, "err.write")
	}
	signed, err := sign.SignJSON(key.Bytes(), sign.PurposeDiskID, raw)
	if err != nil {
		return Errorf(KindIO, err, "err.write")
	}
	root, err := fsx.OpenDiskRoot(mount, disk.IDDir, true)
	if err != nil {
		return Errorf(KindDiskCheck, err, "err.notWritable")
	}
	defer func() { _ = root.Close() }()
	if _, err := root.Lstat(disk.IDFileName); err == nil {
		if err := fsx.Unprotect(root, disk.IDFileName); err != nil {
			return Errorf(KindIO, err, "err.write")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Errorf(KindIO, err, "err.write")
	}
	if err := fsx.RootWriteFileAtomic(root, disk.IDFileName, signed, 0o644); err != nil {
		return Errorf(KindIO, err, "err.write")
	}
	// Read-only/hidden is a convenience; some file systems refuse it.
	_ = fsx.Protect(root, disk.IDFileName)
	return nil
}
