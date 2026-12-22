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

package cli

import (
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/testutil"
	"github.com/macsnoeren/backup-usb/internal/update"
)

// update verify checks a downloaded SHA256SUMS with the embedded release
// keys; the test embeds a test key for the duration of the test.
func TestUpdateVerify(t *testing.T) {
	seed := testutil.TestSigningSeed(t, "signing")
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	dir := t.TempDir()
	sums := filepath.Join(dir, "SHA256SUMS")
	sig := sums + update.SigSuffix
	content := []byte(strings.Repeat("ab", 32) + "  USB-Backup-Setup.exe\n")
	sigFile, err := update.SignSums(priv, "v0.4.0", content)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, dir, "SHA256SUMS", string(content))
	testutil.WriteFile(t, dir, "SHA256SUMS"+update.SigSuffix, string(sigFile))

	// Without an embedded key nothing can be verified.
	old := update.PublicKeys
	t.Cleanup(func() { update.PublicKeys = old })
	update.PublicKeys = nil
	w := newWorld(t)
	if code, _, errOut := w.run("update", "verify", sums, sig); code != ExitVerify || !strings.Contains(errOut, "no release key") {
		t.Fatalf("no key: exit %d %s", code, errOut)
	}

	update.PublicKeys = []string{hex.EncodeToString(pub)}

	out, _ := w.mustRun(0, "update", "verify", sums, sig)
	if !strings.Contains(out, "valid for release v0.4.0") || !strings.Contains(out, "1 files") {
		t.Fatalf("text: %s", out)
	}
	out, _ = w.mustRun(0, "update", "verify", sums, sig, "--json")
	if !strings.Contains(out, `"signature": "ok"`) || !strings.Contains(out, `"version": "v0.4.0"`) {
		t.Fatalf("json: %s", out)
	}
	// With the release the files were published under: the same release
	// passes, another is refused (an old release under a new tag).
	w.mustRun(0, "update", "verify", sums, sig, "v0.4.0")
	w.mustRun(0, "update", "verify", sums, sig, "0.4.0")
	if code, _, errOut := w.run("update", "verify", sums, sig, "v0.5.0"); code != ExitVerify || !strings.Contains(errOut, "another release") {
		t.Fatalf("other release: exit %d %s", code, errOut)
	}

	// One changed character in the sums: refused with exit 12.
	bad := []byte(strings.Replace(string(content), "ab", "ac", 1))
	testutil.WriteFile(t, dir, "changed", string(bad))
	if code, _, errOut := w.run("update", "verify", filepath.Join(dir, "changed"), sig); code != ExitVerify || !strings.Contains(errOut, "signature") {
		t.Fatalf("changed: exit %d %s", code, errOut)
	}
	// A signature by another key.
	otherSig, _ := update.SignSums(ed25519.NewKeyFromSeed(testutil.TestSigningSeed(t, "signing-other")), "v0.4.0", content)
	testutil.WriteFile(t, dir, "other.sig", string(otherSig))
	if code, _, _ := w.run("update", "verify", sums, filepath.Join(dir, "other.sig")); code != ExitVerify {
		t.Fatalf("other key: exit %d", code)
	}
	// Usage and missing files.
	if code, _, _ := w.run("update", "verify", sums); code != ExitUsage {
		t.Fatalf("one argument: exit %d", code)
	}
	if code, _, _ := w.run("update", "verify", sums, sig, "v0.4.0", "extra"); code != ExitUsage {
		t.Fatalf("four arguments: exit %d", code)
	}
	if code, _, _ := w.run("update", "verify", sums, filepath.Join(dir, "missing")); code != ExitIO {
		t.Fatalf("missing: exit %d", code)
	}
	// A signed file that is not a checksum list is refused after the
	// signature check.
	junk := []byte("hello\n")
	junkSig, _ := update.SignSums(priv, "v0.4.0", junk)
	testutil.WriteFile(t, dir, "junk", string(junk))
	testutil.WriteFile(t, dir, "junk.sig", string(junkSig))
	if code, _, errOut := w.run("update", "verify", filepath.Join(dir, "junk"), filepath.Join(dir, "junk.sig")); code != ExitVerify || !strings.Contains(errOut, "checksum") {
		t.Fatalf("junk: exit %d %s", code, errOut)
	}
	_ = os.Remove(sig)
}
