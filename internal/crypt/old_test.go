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

package crypt

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"

	"filippo.io/age"

	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/verify"
)

// A backup lives longer than a version of the age module: the files in
// testdata/old were written with the version in their name, to the test
// keys, and must open for ever. Never make them again with -update; add a
// file when a new version writes something else.
func TestOldBackupsOpen(t *testing.T) {
	const name = "testdata/old/age-1.3.2.zip.age"
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	open := map[string]func(age.Identity) (io.ReaderAt, int64, error){
		"stream": func(id age.Identity) (io.ReaderAt, int64, error) {
			r, err := age.Decrypt(bytes.NewReader(data), id)
			if err != nil {
				return nil, 0, err
			}
			b, err := io.ReadAll(r)
			return bytes.NewReader(b), int64(len(b)), err
		},
		"random access": func(id age.Identity) (io.ReaderAt, int64, error) {
			return age.DecryptReaderAt(bytes.NewReader(data), int64(len(data)), id)
		},
	}
	for how, f := range open {
		for _, key := range []string{"operational", "breakglass"} {
			r, size, err := f(identity(t, key))
			if err != nil {
				t.Fatalf("%s, %s: %v", how, key, err)
			}
			res, err := verify.Zip(context.Background(), r, size, verify.Options{ExpectedFiles: 3})
			if err != nil {
				t.Fatalf("%s, %s: %v (%+v)", how, key, err, res)
			}
		}
		if _, _, err := f(identity(t, "other")); err == nil {
			t.Errorf("%s: opened with an unrelated key", how)
		}
	}
	// Updating the keys of an old file works as well.
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "Data.zip.age", string(data))
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	next, err := age.ParseHybridRecipient(testutil.TestRecipient(t, "operational2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Rewrap(root, "Data.zip.age", []age.Identity{identity(t, "operational")}, []age.Recipient{next}, identity(t, "operational2"), ""); err != nil {
		t.Fatal(err)
	}
	if !OpensWith(root, "Data.zip.age", identity(t, "operational2")) || OpensWith(root, "Data.zip.age", identity(t, "operational")) {
		t.Error("the old file did not get the new key")
	}
}
