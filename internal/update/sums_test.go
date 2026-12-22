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

package update

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/sign"
	"github.com/macsnoeren/backup-usb/internal/testutil"
)

const goodSums = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  USB-Backup-Setup.exe\n" +
	"A665A45920422F9D417E4867EFDC4FB8A04A1F3FFF1FA07E998E86F7F7A27AE3 *usb-backup_0.4.0_linux_amd64.tar.gz\r\n" +
	"\n" +
	"2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae  usb-backup_0.4.0_windows_amd64.zip\n"

func TestParseSums(t *testing.T) {
	m, err := ParseSums([]byte(goodSums))
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 3 || m[SetupName] != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" || m["usb-backup_0.4.0_linux_amd64.tar.gz"] != "a665a45920422f9d417e4867efdc4fb8a04a1f3fff1fa07e998e86f7f7a27ae3" {
		t.Errorf("%v", m)
	}
	bad := []struct{ name, data string }{
		{"empty", ""},
		{"only blank", "\n\n"},
		{"short hash", "abcd  x\n"},
		{"not hex", strings.Repeat("zz", 32) + "  x\n"},
		{"one space", strings.Repeat("ab", 32) + " x\n"},
		{"no name", strings.Repeat("ab", 32) + "  \n"},
		{"path", strings.Repeat("ab", 32) + "  dir/x\n"},
		{"backslash", strings.Repeat("ab", 32) + "  dir\\x\n"},
		{"dotdot", strings.Repeat("ab", 32) + "  ..\n"},
		{"duplicate", strings.Repeat("ab", 32) + "  x\n" + strings.Repeat("cd", 32) + "  x\n"},
		{"too large", strings.Repeat(strings.Repeat("ab", 32)+"  x\n", MaxSums/60)},
		{"too many lines", func() string {
			var b strings.Builder
			for i := 0; i <= maxSumLines; i++ {
				b.WriteString(strings.Repeat("ab", 32) + "  f" + strings.Repeat("x", i%50) + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26)) + "\n")
			}
			return b.String()
		}()},
	}
	for _, tt := range bad {
		if _, err := ParseSums([]byte(tt.data)); !errors.Is(err, ErrBadSums) {
			t.Errorf("%s: err = %v", tt.name, err)
		}
	}
}

func releaseKey(t *testing.T, name string) (ed25519.PrivateKey, ed25519.PublicKey) {
	t.Helper()
	priv := ed25519.NewKeyFromSeed(testutil.TestSigningSeed(t, name))
	return priv, priv.Public().(ed25519.PublicKey)
}

func TestVerifySums(t *testing.T) {
	priv, pub := releaseKey(t, "signing")
	_, other := releaseKey(t, "signing-other")
	data := []byte(goodSums)
	sig, err := SignSums(priv, "v1.2.3", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(sig), "version v1.2.3\n") || strings.Count(string(sig), "\n") != 2 {
		t.Fatalf("signature file: %q", sig)
	}
	got, err := VerifySums(data, sig, []ed25519.PublicKey{pub}, "")
	if err != nil || got != "v1.2.3" {
		t.Fatalf("good: %q %v", got, err)
	}
	// With the release version: the same, with or without "v".
	for _, v := range []string{"v1.2.3", "1.2.3"} {
		if got, err := VerifySums(data, sig, []ed25519.PublicKey{pub}, v); err != nil || got != "v1.2.3" {
			t.Fatalf("version %s: %q %v", v, got, err)
		}
	}
	// The files of another release, re-published under this tag.
	for _, v := range []string{"v1.2.4", "v2.0.0", "v1.2.3-rc1", "junk"} {
		if _, err := VerifySums(data, sig, []ed25519.PublicKey{pub}, v); !errors.Is(err, ErrWrongVersion) {
			t.Fatalf("version %s: %v", v, err)
		}
	}
	// Any key in the list may match (rotation).
	if _, err := VerifySums(data, sig, []ed25519.PublicKey{other, pub}, "v1.2.3"); err != nil {
		t.Fatalf("second key: %v", err)
	}
	if _, err := VerifySums(data, sig, []ed25519.PublicKey{other}, ""); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("other key: %v", err)
	}
	if _, err := VerifySums(data, sig, nil, ""); !errors.Is(err, ErrNoReleaseKey) {
		t.Fatalf("no keys: %v", err)
	}
	for i := range data {
		bad := append([]byte(nil), data...)
		bad[i] ^= 1
		if _, err := VerifySums(bad, sig, []ed25519.PublicKey{pub}, ""); !errors.Is(err, ErrReleaseSignature) {
			t.Fatalf("changed byte %d accepted", i)
		}
	}
	// A changed version line is a changed message: the signature fails,
	// and the unsigned claim is never reported as the version.
	for i := 0; i < len("version v1.2.3"); i++ {
		bad := append([]byte(nil), sig...)
		bad[i] ^= 1
		if got, err := VerifySums(data, bad, []ed25519.PublicKey{pub}, ""); !errors.Is(err, ErrReleaseSignature) || got != "" {
			t.Fatalf("changed version byte %d: %q %v", i, got, err)
		}
	}
	// A signature for another purpose (the settings file) is not a release
	// signature, nor is one without the version line (the old format).
	cfgSig, _ := sign.SigFile(priv, sign.PurposeConfig, signedMessage("v1.2.3", data))
	if _, err := VerifySums(data, append([]byte("version v1.2.3\n"), cfgSig...), []ed25519.PublicKey{pub}, ""); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("config purpose accepted: %v", err)
	}
	plain, _ := sign.SigFile(priv, sign.PurposeRelease, data)
	if _, err := VerifySums(data, plain, []ed25519.PublicKey{pub}, ""); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("unversioned signature accepted: %v", err)
	}
	for _, bad := range []string{"garbage", "version v1.2.3\n", "version v01.2.3\n" + string(sig[len("version v1.2.3\n"):]), "version 1.2.3\n" + string(sig[len("version v1.2.3\n"):])} {
		if _, err := VerifySums(data, []byte(bad), []ed25519.PublicKey{pub}, ""); !errors.Is(err, ErrReleaseSignature) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	// Only a release version can be signed.
	for _, v := range []string{"v1.2.3-rc1", "1.2", ""} {
		if _, err := SignSums(priv, v, data); err == nil {
			t.Fatalf("signed for %q", v)
		}
	}
}

// The embedded keys must be real 32-byte keys and never the test keys.
func TestEmbeddedKeys(t *testing.T) {
	keys := ReleaseKeys()
	if len(keys) != len(PublicKeys) {
		t.Fatalf("%d keys decoded of %d", len(keys), len(PublicKeys))
	}
	for _, name := range []string{"signing", "signing-other"} {
		_, testPub := releaseKey(t, name)
		for _, k := range keys {
			if k.Equal(testPub) {
				t.Fatalf("a test key is embedded as release key")
			}
		}
	}
	for _, h := range PublicKeys {
		if k, err := hex.DecodeString(h); err != nil || len(k) != ed25519.PublicKeySize || strings.ToLower(h) != h {
			t.Errorf("key %q is not lower-case hex of 32 bytes", h)
		}
	}
}

func FuzzParseSums(f *testing.F) {
	f.Add([]byte(goodSums))
	f.Add([]byte(strings.Repeat("ab", 32) + "  x\n"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := ParseSums(data)
		if err != nil {
			return
		}
		if len(m) == 0 {
			t.Fatal("accepted an empty list")
		}
		for name, sum := range m {
			if !validAssetName(name) || len(sum) != 64 {
				t.Fatalf("bad entry %q=%q", name, sum)
			}
		}
	})
}
