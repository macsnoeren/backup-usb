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
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	"filippo.io/age"

	"github.com/macsnoeren/backup-usb/internal/archive"
	"github.com/macsnoeren/backup-usb/internal/config"
	"github.com/macsnoeren/backup-usb/internal/crypt"
	"github.com/macsnoeren/backup-usb/internal/fsx"
	"github.com/macsnoeren/backup-usb/internal/rotate"
	"github.com/macsnoeren/backup-usb/internal/secmem"
	"github.com/macsnoeren/backup-usb/internal/sign"
	"github.com/macsnoeren/backup-usb/internal/vault"
)

// RotateResult describes a key rotation.
type RotateResult struct {
	NewKey       string   `json:"newKey"`
	Fingerprint  string   `json:"fingerprint"`
	Retired      string   `json:"retired"`
	PendingDisks []string `json:"pendingDisks"`
	Full         bool     `json:"full"`
}

// RotateKeys (caller holds the lock and opened the vault after it) creates
// a new operational key: the old one is retired with all
// registered disks pending, the recipients file is replaced (new
// operational + break-glass) and signed. New backups use the new key at
// once; existing ones are re-wrapped per disk with RewrapDisk.
func RotateKeys(deps *Deps, cfg *config.Config, v *vault.Vault, vaultPath string, pw *secmem.Buffer, full bool) (*RotateResult, error) {
	old := v.Active()
	if old == nil {
		return nil, Errorf(KindDecrypt, nil, "err.vaultDamaged")
	}
	// The vault is saved before the recipients file, and is in another
	// folder: without this check it would hold a key that nothing uses.
	if err := dirWritable(deps.ConfigDir); err != nil {
		return nil, SettingsError(cfg.RecipientsPath(deps.ConfigDir), err)
	}
	reg, err := LoadRegistry(deps.ConfigDir, cfg)
	if err != nil {
		return nil, err
	}
	pending := []string{}
	for _, d := range reg.Disks {
		pending = append(pending, d.Name)
	}
	// The copy folder holds the same backups. A disk that is called "copy"
	// (registered before that name was refused) would be mixed up with it.
	if cfg.CopyPath != "" {
		for _, d := range reg.Disks {
			if strings.EqualFold(d.Name, CopySourceName) {
				return nil, Errorf(KindUsage, nil, "err.diskNamedCopy", d.Name)
			}
		}
		pending = append(pending, CopySourceName)
	}
	idBuf, rcp, err := generateIdentity()
	if err != nil {
		return nil, Errorf(KindIO, err, "err.keygen")
	}
	defer idBuf.Wipe()
	oldID := old.ID
	newID := nextKeyID(v)
	k, err := v.AddKey(newID, idBuf.Bytes(), deps.Now())
	if err != nil {
		return nil, Errorf(KindIO, err, "err.keygen")
	}
	ok := v.Key(oldID)
	ok.PendingDisks = pending
	ok.FullRewrap = full
	if err := v.Save(vaultPath, pw); err != nil {
		return nil, SettingsError(vaultPath, err)
	}
	sk := v.SigningKey()
	defer sk.Wipe()
	if err := writeSigned(cfg.RecipientsPath(deps.ConfigDir), RecipientsFile(k.ID, rcp, v.Meta.BreakglassRecipient), sk, sign.PurposeRecipients); err != nil {
		return nil, err
	}
	deps.Log.Info("key rotated", "new", newID, "retired", oldID, "pending", strings.Join(pending, ","), "full", full)
	return &RotateResult{NewKey: newID, Fingerprint: k.Fingerprint, Retired: oldID, PendingDisks: pending, Full: full}, nil
}

func nextKeyID(v *vault.Vault) string {
	n := 1
	for _, k := range v.Meta.Keys {
		var i int
		if _, err := fmt.Sscanf(k.ID, "k%d", &i); err == nil && i >= n {
			n = i + 1
		}
	}
	return fmt.Sprintf("k%d", n)
}

// RewrapReport describes the re-wrap of one disk.
type RewrapReport struct {
	Disk      string   `json:"disk"`
	Rewrapped int      `json:"rewrapped"`
	Current   int      `json:"alreadyCurrent"`
	Full      bool     `json:"full"`
	Folders   []string `json:"folders"`
	// OldKeysFree lists retired keys no disk needs any more.
	OldKeysFree []string `json:"oldKeysFree"`
}

// RewrapDisk re-wraps (or with full re-encrypts) every encrypted archive
// and index on the connected disk for the current recipients, checks each
// file with the new key, updates the .sha256 files and keys.json, and takes
// the disk off the pending lists in the vault (saved with pw). The caller
// holds the single-instance lock and opened the vault after taking it, so
// no other key change can be overwritten by this one.
func RewrapDisk(ctx context.Context, deps *Deps, cfg *config.Config, target string, v *vault.Vault, vaultPath string, pw *secmem.Buffer, forceFull bool) (*RewrapReport, error) {
	ks, err := prepareRewrap(deps, cfg, v)
	if err != nil {
		return nil, err
	}
	oldIDs, enc, check := ks.old, ks.enc, ks.check
	disks, err := connectedDisks(ctx, deps, cfg, target)
	if err != nil {
		return nil, err
	}
	if len(disks) != 1 {
		return nil, Errorf(KindUsage, nil, "err.oneDisk")
	}
	c := disks[0]
	full := forceFull
	for _, k := range v.Meta.Keys {
		if k.FullRewrap && containsFold(k.PendingDisks, c.Reg.Name) {
			full = true
		}
	}
	rep := &RewrapReport{Disk: c.Reg.Name, Full: full, Folders: []string{}, OldKeysFree: []string{}}
	root, err := fsx.OpenDiskRoot(c.Vol.Mount, cfg.TargetFolder, false)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, Errorf(KindIO, err, "err.read")
	}
	if err == nil {
		defer func() { _ = root.Close() }()
		if err := rewrapFolders(ctx, deps, cfg, root, rep, oldIDs, enc, check, full); err != nil {
			return rep, err
		}
	}
	if err := donePending(v, c.Reg.Name, rep, vaultPath, pw); err != nil {
		return rep, err
	}
	deps.Log.Info("disk re-wrapped", "disk", c.Reg.Name, "files", rep.Rewrapped, "full", full)
	return rep, nil
}

// donePending takes name off the pending lists in the vault and notes the
// retired keys that nothing needs any more.
func donePending(v *vault.Vault, name string, rep *RewrapReport, vaultPath string, pw *secmem.Buffer) error {
	for i := range v.Meta.Keys {
		k := &v.Meta.Keys[i]
		k.PendingDisks = removeFold(k.PendingDisks, name)
		if k.Status == vault.StatusRetired && len(k.PendingDisks) == 0 {
			rep.OldKeysFree = append(rep.OldKeysFree, k.ID)
		}
	}
	if err := v.Save(vaultPath, pw); err != nil {
		return SettingsError(vaultPath, err)
	}
	return nil
}

// rewrapKeys are the keys of one re-wrap.
type rewrapKeys struct {
	old   []age.Identity
	enc   *encryption
	check age.Identity
	full  bool
}

// prepareRewrap checks the recipients file against the vault and returns
// the keys for a re-wrap.
func prepareRewrap(deps *Deps, cfg *config.Config, v *vault.Vault) (*rewrapKeys, error) {
	enc, err := encryptionFor(deps.ConfigDir, cfg)
	if err != nil {
		return nil, err
	}
	if enc == nil {
		return nil, Errorf(KindUsage, nil, "err.noRecipients", cfg.RecipientsPath(deps.ConfigDir))
	}
	active := v.Active()
	check, err := v.Identity(active.ID)
	if err != nil {
		return nil, Errorf(KindDecrypt, err, "err.vaultDamaged")
	}
	if !strings.EqualFold(enc.Operational, active.Recipient) {
		return nil, Errorf(KindDecrypt, errors.New("recipients file and vault disagree on the active key"), "err.otherVault")
	}
	oldIDs, err := v.Identities()
	if err != nil {
		return nil, Errorf(KindDecrypt, err, "err.vaultDamaged")
	}
	return &rewrapKeys{old: oldIDs, enc: enc, check: check}, nil
}

// RewrapCopy re-wraps (or with full re-encrypts) the encrypted files in the
// copy folder, like RewrapDisk does on a disk, and takes "copy" off the
// pending lists in the vault. The caller holds the lock and opened the
// vault after taking it.
func RewrapCopy(ctx context.Context, deps *Deps, cfg *config.Config, v *vault.Vault, vaultPath string, pw *secmem.Buffer, forceFull bool) (*RewrapReport, error) {
	ks, err := prepareRewrap(deps, cfg, v)
	if err != nil {
		return nil, err
	}
	ks.full = forceFull
	for _, k := range v.Meta.Keys {
		if k.FullRewrap && containsFold(k.PendingDisks, CopySourceName) {
			ks.full = true
		}
	}
	if cfg.CopyPath == "" {
		return nil, Errorf(KindUsage, nil, "err.noCopyPath")
	}
	// Writing in the copy folder: the same checks of the place as for a
	// copy. Only the folders in keys.json of the copy are re-wrapped, the
	// same ones that restore and verify read.
	t, err := openCopy(ctx, deps, cfg, nil, false)
	if err != nil {
		// For a copy after a backup these are warnings; here nothing was
		// updated.
		var e *Error
		if errors.As(err, &e) && e.Kind == KindWarning {
			e.Kind = KindDiskCheck
		}
		return nil, err
	}
	defer t.close()
	if t.root == nil {
		return nil, Errorf(KindNoDisk, nil, "err.copyMissing", cfg.CopyPath)
	}
	if t.fresh {
		return nil, Errorf(KindVerify, nil, "err.notACopy", cfg.CopyPath)
	}
	folders, err := copyFolders(t.root, t.state, cfg)
	if err != nil {
		return nil, Errorf(KindIO, err, "err.read")
	}
	rep := &RewrapReport{Disk: CopySourceName, Full: ks.full, Folders: []string{}, OldKeysFree: []string{}}
	err = rewrapIn(ctx, deps, t.root, folders, rep, ks, func(rel string) {
		f := t.state.Folders[rel]
		f.Keys = ks.enc.Fingerprints()
		t.state.Folders[rel] = f
	})
	if serr := t.save(ctx, deps); err == nil && serr != nil {
		err = Errorf(KindIO, serr, "err.write")
	}
	if err != nil {
		return rep, err
	}
	if err := donePending(v, CopySourceName, rep, vaultPath, pw); err != nil {
		return rep, err
	}
	deps.Log.Info("copy re-wrapped", "path", cfg.CopyPath, "files", rep.Rewrapped, "full", ks.full)
	return rep, nil
}

func rewrapFolders(ctx context.Context, deps *Deps, cfg *config.Config, root *os.Root, rep *RewrapReport, oldIDs []age.Identity, enc *encryption, check age.Identity, full bool) error {
	state, err := ReadDiskState(root)
	if err != nil {
		state = &DiskState{Version: 1, Folders: map[string]FolderRecord{}}
	}
	folders, err := periodFolders(root, cfg)
	if err != nil {
		return Errorf(KindIO, err, "err.read")
	}
	ks := &rewrapKeys{old: oldIDs, enc: enc, check: check, full: full}
	if err := rewrapIn(ctx, deps, root, folders, rep, ks, func(rel string) {
		rec := state.Folders[rel]
		rec.Keys = enc.Fingerprints()
		state.Folders[rel] = rec
	}); err != nil {
		return err
	}
	if err := state.Write(root); err != nil {
		return Errorf(KindIO, err, "err.write")
	}
	return nil
}

// rewrapIn re-wraps the encrypted files of the folders; done is called for
// every folder that holds encrypted files afterwards.
func rewrapIn(ctx context.Context, deps *Deps, root *os.Root, folders []rotate.Folder, rep *RewrapReport, ks *rewrapKeys, done func(rel string)) error {
	oldIDs, enc, check, full := ks.old, ks.enc, ks.check, ks.full
	for _, f := range folders {
		names, err := ageFilesIn(root, f.Rel)
		if err != nil {
			return Errorf(KindIO, err, "err.read")
		}
		changed := false
		for _, n := range names {
			if err := ctx.Err(); err != nil {
				return Errorf(KindIO, err, "err.cancelled")
			}
			rel := path.Join(f.Rel, n)
			if !full && crypt.OpensWith(root, rel, check) {
				rep.Current++
				continue
			}
			deps.emit(Event{Event: "state", State: "rewrapping", Tag: n, Disk: rep.Disk})
			isArchive := strings.HasSuffix(n, ".zip"+crypt.Suffix)
			switch {
			case full:
				// Decrypting checks every chunk, so damage is found.
				err = crypt.Reencrypt(root, rel, oldIDs, enc.age, check)
			case isArchive:
				var want string
				want, err = shaOf(root, rel)
				if err == nil {
					err = crypt.Rewrap(root, rel, oldIDs, enc.age, check, want)
				}
			default:
				// An index has no .sha256: decrypt it completely first.
				err = checkDecrypts(root, rel, oldIDs)
				if err == nil {
					err = crypt.Rewrap(root, rel, oldIDs, enc.age, check, "")
				}
			}
			if err != nil {
				if errors.Is(err, crypt.ErrDamaged) {
					return Errorf(KindVerify, err, "err.rewrapDamaged", rel)
				}
				if errors.Is(err, crypt.ErrDecrypt) {
					return Errorf(KindDecrypt, err, "err.rewrap", rel)
				}
				return Errorf(KindIO, err, "err.rewrap", rel)
			}
			if isArchive {
				if err := rewriteSHA(ctx, root, rel); err != nil {
					return err
				}
			}
			rep.Rewrapped++
			changed = true
		}
		if changed || len(names) > 0 {
			done(f.Rel)
			if changed {
				rep.Folders = append(rep.Folders, f.Rel)
			}
		}
	}
	return nil
}

// ageFilesIn lists the encrypted archives and indexes in a folder.
func ageFilesIn(root *os.Root, folder string) ([]string, error) {
	d, err := root.Open(folder)
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(n, crypt.Suffix) && (archiveFileRe.MatchString(n) || strings.HasSuffix(n, ".index"+crypt.Suffix)) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

// shaOf reads the SHA-256 from the .sha256 file of rel.
func shaOf(root *os.Root, rel string) (string, error) {
	data, err := readLimited(root, rel+".sha256", 4096)
	if err != nil {
		return "", fmt.Errorf("%w: .sha256 missing", crypt.ErrDamaged)
	}
	sum, _, _ := strings.Cut(strings.TrimPrefix(string(data), `\`), "  ")
	if len(sum) != 64 {
		return "", fmt.Errorf("%w: .sha256 invalid", crypt.ErrDamaged)
	}
	return sum, nil
}

// checkDecrypts decrypts rel completely (age checks every chunk).
func checkDecrypts(root *os.Root, rel string, ids []age.Identity) error {
	f, err := fsx.OpenRegular(root, rel)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // read-only
	r, err := age.Decrypt(f, ids...)
	if err != nil {
		return fmt.Errorf("%w: %w", crypt.ErrDecrypt, err)
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return fmt.Errorf("%w: %w", crypt.ErrDamaged, err)
	}
	return nil
}

func rewriteSHA(ctx context.Context, root *os.Root, rel string) error {
	sum, _, err := HashFile(ctx, root, rel)
	if err != nil {
		return Errorf(KindIO, err, "err.read")
	}
	if err := fsx.RootWriteFileAtomic(root, rel+".sha256", []byte(archive.ManifestLine(sum, path.Base(rel))), 0o644); err != nil {
		return Errorf(KindIO, err, "err.write")
	}
	return nil
}

func removeFold(list []string, s string) []string {
	out := list[:0:0]
	for _, x := range list {
		if !strings.EqualFold(x, s) {
			out = append(out, x)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}
