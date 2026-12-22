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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/update"
)

func env(seed string) func(string) string { return envOf(seed, "v0.4.0") }

func envOf(seed, tag string) func(string) string {
	return func(k string) string {
		switch k {
		case SeedEnv:
			return seed
		case TagEnv:
			return tag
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
	var stdout, stderr bytes.Buffer
	if code := run([]string{sums}, env(hex.EncodeToString(seed)), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	sig, err := os.ReadFile(sums + update.SigSuffix)
	if err != nil {
		t.Fatal(err)
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if !strings.HasPrefix(string(sig), "version v0.4.0\n") {
		t.Fatalf("signature file: %q", sig)
	}
	got, err := update.VerifySums(content, sig, []ed25519.PublicKey{pub}, "v0.4.0")
	if err != nil || got != "v0.4.0" {
		t.Fatalf("VerifySums: %q %v", got, err)
	}
	if _, err := update.VerifySums(content, sig, []ed25519.PublicKey{pub}, "v0.5.0"); !errors.Is(err, update.ErrWrongVersion) {
		t.Fatalf("other release: %v", err)
	}
	if strings.Contains(stderr.String()+stdout.String(), hex.EncodeToString(seed)) {
		t.Fatal("seed echoed")
	}
	// -pubkey prints the public key only.
	stdout.Reset()
	if code := run([]string{"-pubkey"}, env(hex.EncodeToString(seed)), &stdout, &stderr); code != 0 {
		t.Fatalf("-pubkey: exit %d: %s", code, stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != hex.EncodeToString(pub) {
		t.Fatalf("-pubkey: %q", stdout.String())
	}
	if strings.Contains(stdout.String(), hex.EncodeToString(seed)) {
		t.Fatal("seed printed")
	}
}

func TestSignReleaseNeedsReleaseTag(t *testing.T) {
	seed := hex.EncodeToString(testutil.TestSigningSeed(t, "signing"))
	dir := t.TempDir()
	sums := filepath.Join(dir, "SHA256SUMS")
	if err := os.WriteFile(sums, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	for _, tag := range []string{"", "v1.2.3-rc1", "nightly", "1.2"} {
		stderr.Reset()
		if code := run([]string{sums}, envOf(seed, tag), &stdout, &stderr); code != 64 {
			t.Fatalf("tag %q: exit %d: %s", tag, code, stderr.String())
		}
		if _, err := os.Stat(sums + update.SigSuffix); err == nil {
			t.Fatalf("tag %q: signature written", tag)
		}
	}
}

func TestSignReleaseWithoutSeed(t *testing.T) {
	dir := t.TempDir()
	sums := filepath.Join(dir, "SHA256SUMS")
	if err := os.WriteFile(sums, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{sums}, env(""), &stdout, &stderr); code != 64 || !strings.Contains(stderr.String(), SeedEnv) {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(sums + update.SigSuffix); err == nil {
		t.Fatal("signature written without a seed")
	}
	for _, bad := range []string{"abc", strings.Repeat("zz", 32), strings.Repeat("00", 33)} {
		if code := run([]string{sums}, env(bad), &stdout, &stderr); code != 64 {
			t.Fatalf("seed %q: exit %d", bad, code)
		}
		if code := run([]string{"-pubkey"}, env(bad), &stdout, &stderr); code != 64 {
			t.Fatalf("-pubkey with seed %q: exit %d", bad, code)
		}
	}
	if code := run(nil, env(""), &stdout, &stderr); code != 64 {
		t.Fatalf("no files: exit %d", code)
	}
	if code := run([]string{filepath.Join(dir, "missing")}, env(strings.Repeat("00", 32)), &stdout, &stderr); code != 1 {
		t.Fatalf("missing file: exit %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout: %q", stdout.String())
	}
}
