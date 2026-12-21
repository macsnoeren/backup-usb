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

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/sign"
	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/update"
)

func env(seed string) func(string) string {
	return func(k string) string {
		if k == SeedEnv {
			return seed
		}
		return ""
	}
}

func TestSignRelease(t *testing.T) {
	seed := testutil.TestSigningSeed(t, "signing")
	dir := t.TempDir()
	sums := filepath.Join(dir, "SHA256SUMS")
	content := []byte("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  USB-Backup-Setup.exe\n")
	if err := os.WriteFile(sums, content, 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{sums}, env(hex.EncodeToString(seed)), &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	sig, err := os.ReadFile(sums + update.SigSuffix)
	if err != nil {
		t.Fatal(err)
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if err := sign.VerifySigFile(pub, sign.PurposeRelease, content, sig); err != nil {
		t.Fatalf("signature does not verify: %v", err)
	}
	if err := update.VerifySums(content, sig, []ed25519.PublicKey{pub}); err != nil {
		t.Fatalf("VerifySums: %v", err)
	}
	if strings.Contains(stderr.String(), hex.EncodeToString(seed)) {
		t.Fatal("seed echoed")
	}
}

func TestSignReleaseWithoutSeed(t *testing.T) {
	dir := t.TempDir()
	sums := filepath.Join(dir, "SHA256SUMS")
	if err := os.WriteFile(sums, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{sums}, env(""), &stderr); code != 64 || !strings.Contains(stderr.String(), SeedEnv) {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(sums + update.SigSuffix); err == nil {
		t.Fatal("signature written without a seed")
	}
	for _, bad := range []string{"abc", strings.Repeat("zz", 32), strings.Repeat("00", 33)} {
		if code := run([]string{sums}, env(bad), &stderr); code != 64 {
			t.Fatalf("seed %q: exit %d", bad, code)
		}
	}
	if code := run(nil, env(""), &stderr); code != 64 {
		t.Fatalf("no files: exit %d", code)
	}
	if code := run([]string{filepath.Join(dir, "missing")}, env(strings.Repeat("00", 32)), &stderr); code != 1 {
		t.Fatalf("missing file: exit %d", code)
	}
}
