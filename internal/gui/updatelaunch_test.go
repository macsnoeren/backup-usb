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

package gui

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCanInstall(t *testing.T) {
	idle := View{State: StateDone}
	tests := []struct {
		name         string
		view         View
		busy, only   bool
		goos, goarch string
		setup        bool
		want         bool
	}{
		{"windows amd64 idle", idle, false, false, "windows", "amd64", true, true},
		{"during backup", View{State: StateBusy}, false, false, "windows", "amd64", true, false},
		{"verifying", View{State: StateVerifying}, false, false, "windows", "amd64", true, false},
		{"copying", View{State: StateCopying}, false, false, "windows", "amd64", true, false},
		{"job running", idle, true, false, "windows", "amd64", true, false},
		{"settings process", idle, false, true, "windows", "amd64", true, false},
		{"arm64", idle, false, false, "windows", "arm64", true, false},
		{"linux", idle, false, false, "linux", "amd64", true, false},
		{"no setup", idle, false, false, "windows", "amd64", false, false},
		{"no disk", View{State: StateNoDisk}, false, false, "windows", "amd64", true, true},
		{"failed", View{State: StateFailed}, false, false, "windows", "amd64", true, true},
	}
	for _, tt := range tests {
		if got := CanInstall(tt.view, tt.busy, tt.only, tt.goos, tt.goarch, tt.setup); got != tt.want {
			t.Errorf("%s: CanInstall = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestVerifyFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "setup.exe")
	data := []byte("MZ this is the setup")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := VerifyFile(f, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("good: %v", err)
	}
	// Verifying twice works (the handle is rewound).
	if err := VerifyFile(f, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("again: %v", err)
	}
	other := sha256.Sum256([]byte("other"))
	if err := VerifyFile(f, hex.EncodeToString(other[:])); !errors.Is(err, ErrSetupChanged) {
		t.Fatalf("changed: %v", err)
	}
	for _, bad := range []string{"", "zz", "abcd"} {
		if err := VerifyFile(f, bad); !errors.Is(err, ErrSetupChanged) {
			t.Fatalf("hash %q: %v", bad, err)
		}
	}
	// The file changes after it was opened: the handle sees the new bytes
	// and the hash no longer matches.
	if err := os.WriteFile(p, append(data, '!'), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(f, hex.EncodeToString(sum[:])); !errors.Is(err, ErrSetupChanged) {
		t.Fatalf("after change: %v", err)
	}
}
