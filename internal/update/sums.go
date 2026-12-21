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
	"bufio"
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/macsnoeren/backup-usb/internal/sign"
)

// Limits and names for the checksum file of a release.
const (
	// MaxSums bounds SHA256SUMS.
	MaxSums = 64 << 10
	// SigSuffix is the suffix of the owner's signature on a release file.
	SigSuffix = ".ed25519"
	// maxSumLines bounds the number of entries.
	maxSumLines = 1000
)

// Errors of the checksum file.
var (
	ErrBadSums          = errors.New("SHA256SUMS is not valid")
	ErrNoReleaseKey     = errors.New("this build has no release key; it cannot check a release")
	ErrReleaseSignature = errors.New("the signature on SHA256SUMS does not match any release key")
)

// ParseSums reads the format of sha256sum: one "<hex sha256>  <name>" per
// line (two spaces, or space and "*" for binary mode). Names must be plain
// file names; duplicates and anything else are refused.
func ParseSums(data []byte) (map[string]string, error) {
	if len(data) > MaxSums {
		return nil, fmt.Errorf("%w: %d bytes", ErrBadSums, len(data))
	}
	out := make(map[string]string)
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 4096), MaxSums+1)
	lines := 0
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines++
		if lines > maxSumLines {
			return nil, fmt.Errorf("%w: more than %d lines", ErrBadSums, maxSumLines)
		}
		if len(line) < 66 || line[64] != ' ' || (line[65] != ' ' && line[65] != '*') {
			return nil, fmt.Errorf("%w: line %d", ErrBadSums, lines)
		}
		sum, name := strings.ToLower(line[:64]), line[66:]
		if _, err := hex.DecodeString(sum); err != nil {
			return nil, fmt.Errorf("%w: line %d has no SHA-256", ErrBadSums, lines)
		}
		if !validAssetName(name) {
			return nil, fmt.Errorf("%w: line %d has no plain file name", ErrBadSums, lines)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("%w: %q twice", ErrBadSums, name)
		}
		out[name] = sum
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadSums, err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: empty", ErrBadSums)
	}
	return out, nil
}

// VerifySums checks the owner's signature on the exact bytes of SHA256SUMS
// against the release keys; any one key may match. Without keys it fails.
func VerifySums(data, sigFile []byte, keys []ed25519.PublicKey) error {
	if len(keys) == 0 {
		return ErrNoReleaseKey
	}
	if len(data) > MaxSums || len(sigFile) > 1024 {
		return fmt.Errorf("%w: too large", ErrReleaseSignature)
	}
	for _, k := range keys {
		if err := sign.VerifySigFile(k, sign.PurposeRelease, data, sigFile); err == nil {
			return nil
		}
	}
	return ErrReleaseSignature
}

// ReleaseKeys returns the embedded public keys, decoded. A key that does
// not decode to 32 bytes is a build error and makes this panic at start.
func ReleaseKeys() []ed25519.PublicKey {
	out := make([]ed25519.PublicKey, 0, len(PublicKeys))
	for _, h := range PublicKeys {
		k, err := hex.DecodeString(h)
		if err != nil || len(k) != ed25519.PublicKeySize {
			panic("internal/update: bad release public key " + h)
		}
		out = append(out, ed25519.PublicKey(k))
	}
	return out
}
