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

// Command genreleasekey makes the owner's release signing key, once.
//
//	go run ./scripts/genreleasekey -out ~/usb-backup-release.seed
//
// It writes the 32-byte Ed25519 seed as one hex line to a new file that
// only the owner can read (mode 0600: run it on Linux or macOS, Windows
// ignores the mode), and prints the public key (hex) to put in
// internal/update/pubkeys.go. The seed is the secret: keep it in a password
// manager, give it to the release workflow as the secret RELEASE_SIGNING_SEED
// and delete the file. It is never printed.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/macsnoeren/backup-usb/internal/secmem"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("genreleasekey", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "new `file` for the seed (required; never overwritten)")
	if err := fs.Parse(args); err != nil {
		return 64
	}
	if *out == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: genreleasekey -out <file>")
		return 64
	}
	seed := secmem.New(ed25519.SeedSize)
	defer seed.Wipe()
	if _, err := rand.Read(seed.Bytes()); err != nil {
		fmt.Fprintln(stderr, "genreleasekey: random:", err)
		return 1
	}
	hexSeed := secmem.New(hex.EncodedLen(ed25519.SeedSize) + 1)
	defer hexSeed.Wipe()
	hex.Encode(hexSeed.Bytes(), seed.Bytes())
	hexSeed.Bytes()[hexSeed.Len()-1] = '\n'

	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintln(stderr, "genreleasekey:", err)
		return 1
	}
	_, werr := f.Write(hexSeed.Bytes())
	serr := f.Sync()
	cerr := f.Close()
	for _, err := range []error{werr, serr, cerr} {
		if err != nil {
			_ = os.Remove(*out)
			fmt.Fprintln(stderr, "genreleasekey: write:", err)
			return 1
		}
	}
	pub, ok := ed25519.NewKeyFromSeed(seed.Bytes()).Public().(ed25519.PublicKey)
	if !ok {
		fmt.Fprintln(stderr, "genreleasekey: unexpected key type")
		return 1
	}
	fmt.Fprintf(stdout, "public key: %s\n", hex.EncodeToString(pub))
	fmt.Fprintf(stdout, "seed written to %s (keep it secret; set it as the secret RELEASE_SIGNING_SEED)\n", *out)
	return 0
}
