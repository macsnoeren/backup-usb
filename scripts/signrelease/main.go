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

// Command signrelease signs release files with the owner's release key.
//
//	RELEASE_SIGNING_SEED=<hex> RELEASE_TAG=v1.2.3 go run ./scripts/signrelease dist/SHA256SUMS
//	RELEASE_SIGNING_SEED=<hex> go run ./scripts/signrelease -pubkey
//
// The seed comes only from the environment variable (the CI secret), never
// from an argument; the tag of the release comes from RELEASE_TAG, which
// GoReleaser passes. For every file it writes <file>.ed25519: a line
// "version <tag>" and one base64 line, the signature with purpose
// "release" (internal/sign) over both the version and the exact bytes of
// the file, which the program checks with the public keys in
// internal/update/pubkeys.go. The version in the signature keeps the files
// of an old release from being re-published as a new one. Without the seed
// or the tag nothing is written and the exit code is 64, so a release
// without a verifiable signature fails on purpose. -pubkey prints the
// public key of the seed, so the workflow can check it is in pubkeys.go.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/macsnoeren/backup-usb/internal/secmem"
	"github.com/macsnoeren/backup-usb/internal/update"
)

// SeedEnv is the environment variable that holds the hex seed.
const SeedEnv = "RELEASE_SIGNING_SEED"

// TagEnv is the environment variable that holds the tag of the release
// being signed (GoReleaser's {{ .Tag }}).
const TagEnv = "RELEASE_TAG"

func main() { os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)) }

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("signrelease", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pubkey := fs.Bool("pubkey", false, "print the public key of the seed (hex) and exit")
	if err := fs.Parse(args); err != nil {
		return 64
	}
	files := fs.Args()
	if !*pubkey && len(files) == 0 {
		fmt.Fprintln(stderr, "usage: signrelease <file>...  (seed in "+SeedEnv+", tag in "+TagEnv+"), or signrelease -pubkey")
		return 64
	}
	hexSeed := getenv(SeedEnv)
	if hexSeed == "" {
		fmt.Fprintln(stderr, "signrelease: "+SeedEnv+" is not set; the release cannot be signed (see README, Releasing)")
		return 64
	}
	priv, code := privateKey(hexSeed, stderr)
	if code != 0 {
		return code
	}
	defer priv.Wipe()
	if *pubkey {
		// The public half is public; the seed never leaves its buffer.
		fmt.Fprintln(stdout, hex.EncodeToString(priv.Bytes()[ed25519.SeedSize:]))
		return 0
	}
	tag := getenv(TagEnv)
	if tag == "" {
		fmt.Fprintln(stderr, "signrelease: "+TagEnv+" is not set; GoReleaser passes it as {{ .Tag }} (see .goreleaser.yaml)")
		return 64
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, "signrelease:", err)
			return 1
		}
		if int64(len(data)) > update.MaxSums {
			fmt.Fprintf(stderr, "signrelease: %s is larger than %d bytes\n", filepath.Base(f), update.MaxSums)
			return 1
		}
		sigFile, err := update.SignSums(priv.Bytes(), tag, data)
		if err != nil {
			fmt.Fprintf(stderr, "signrelease: %s: %v\n", TagEnv, err)
			return 64
		}
		// A public signature file, readable for everyone on purpose.
		if err := os.WriteFile(f+update.SigSuffix, sigFile, 0o644); err != nil {
			fmt.Fprintln(stderr, "signrelease:", err)
			return 1
		}
	}
	return 0
}

// privateKey derives the Ed25519 private key from the hex seed. The seed
// text and the key live only in wiped buffers; the text is never echoed.
func privateKey(hexSeed string, stderr io.Writer) (*secmem.Buffer, int) {
	text := secmem.From([]byte(hexSeed))
	defer text.Wipe()
	if text.Len() != hex.EncodedLen(ed25519.SeedSize) {
		fmt.Fprintln(stderr, "signrelease: "+SeedEnv+" is not a 64-character hex seed")
		return nil, 64
	}
	seed := secmem.New(ed25519.SeedSize)
	defer seed.Wipe()
	if n, err := hex.Decode(seed.Bytes(), text.Bytes()); err != nil || n != ed25519.SeedSize {
		fmt.Fprintln(stderr, "signrelease: "+SeedEnv+" is not a 64-character hex seed")
		return nil, 64
	}
	priv := secmem.From(ed25519.NewKeyFromSeed(seed.Bytes()))
	return priv, 0
}
