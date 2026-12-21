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
	sig, err := sign.SigFile(priv, sign.PurposeRelease, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySums(data, sig, []ed25519.PublicKey{pub}); err != nil {
		t.Fatalf("good: %v", err)
	}
	// Any key in the list may match (rotation).
	if err := VerifySums(data, sig, []ed25519.PublicKey{other, pub}); err != nil {
		t.Fatalf("second key: %v", err)
	}
	if err := VerifySums(data, sig, []ed25519.PublicKey{other}); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("other key: %v", err)
	}
	if err := VerifySums(data, sig, nil); !errors.Is(err, ErrNoReleaseKey) {
		t.Fatalf("no keys: %v", err)
	}
	for i := range data {
		bad := append([]byte(nil), data...)
		bad[i] ^= 1
		if err := VerifySums(bad, sig, []ed25519.PublicKey{pub}); !errors.Is(err, ErrReleaseSignature) {
			t.Fatalf("changed byte %d accepted", i)
		}
	}
	// A signature for another purpose (the settings file) is not a release
	// signature.
	cfgSig, _ := sign.SigFile(priv, sign.PurposeConfig, data)
	if err := VerifySums(data, cfgSig, []ed25519.PublicKey{pub}); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("config purpose accepted: %v", err)
	}
	if err := VerifySums(data, []byte("garbage"), []ed25519.PublicKey{pub}); !errors.Is(err, ErrReleaseSignature) {
		t.Fatalf("garbage: %v", err)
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
