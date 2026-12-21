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
	"runtime"
	"strings"
	"testing"
)

func TestGenReleaseKey(t *testing.T) {
	out := filepath.Join(t.TempDir(), "release.seed")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		t.Fatalf("seed file: %q %v", data, err)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(out); st.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o", st.Mode().Perm())
		}
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if !strings.Contains(stdout.String(), hex.EncodeToString(pub)) {
		t.Errorf("public key not printed: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), hex.EncodeToString(seed)) || strings.Contains(stderr.String(), hex.EncodeToString(seed)) {
		t.Error("seed printed")
	}
	// Never overwrites.
	stderr.Reset()
	if code := run([]string{"-out", out}, &stdout, &stderr); code == 0 {
		t.Fatal("existing file overwritten")
	}
	if again, _ := os.ReadFile(out); !bytes.Equal(again, data) {
		t.Fatal("file changed")
	}
}

func TestGenReleaseKeyUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 64 {
		t.Fatalf("no -out: exit %d", code)
	}
	if code := run([]string{"-out", "x", "extra"}, &stdout, &stderr); code != 64 {
		t.Fatalf("extra argument: exit %d", code)
	}
}
