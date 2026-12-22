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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/macsnoeren/backup-usb/internal/fsx"
)

// StateFile is the name of the update state in the log folder. The file
// is not signed: it is a cache, and a damaged or planted file is ignored.
const StateFile = "usb-backup.update.json"

// MaxStateSize bounds the state file.
const MaxStateSize = 64 << 10

// MaxETag bounds the ETag remembered from the release page.
const MaxETag = 1024

// State is what is remembered between checks.
type State struct {
	// LastCheck is when the release page was last asked (zero: never).
	LastCheck time.Time `json:"lastCheck"`
	// ETag of the last answer, for a conditional request.
	ETag string `json:"etag,omitempty"`
	// Latest is the tag of the newest release seen, with its page and
	// files.
	Latest string  `json:"latest,omitempty"`
	URL    string  `json:"url,omitempty"`
	Assets []Asset `json:"assets,omitempty"`
	// SkipVersion is a version the user chose not to be offered again.
	SkipVersion string `json:"skipVersion,omitempty"`
}

// ErrBadState reports a state file that does not pass the checks.
var ErrBadState = errors.New("update state is not valid")

// LoadState reads the state from dir. A missing, oversized, damaged or
// implausible file gives an empty state and, except for a missing file, the
// reason, so the caller can log it. The state is never trusted: every URL
// and name is checked like network data.
func LoadState(dir string) (State, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, err
	}
	defer func() { _ = root.Close() }()
	data, err := fsx.ReadRegular(root, StateFile, MaxStateSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, fmt.Errorf("%w: %w", ErrBadState, err)
	}
	return ParseState(data)
}

// ParseState decodes and checks a state file.
func ParseState(data []byte) (State, error) {
	if len(data) > MaxStateSize {
		return State{}, fmt.Errorf("%w: %d bytes", ErrBadState, len(data))
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrBadState, err)
	}
	if err := st.check(); err != nil {
		return State{}, err
	}
	return st, nil
}

func (st State) check() error {
	if st.Latest != "" {
		if _, err := Parse(st.Latest); err != nil {
			return fmt.Errorf("%w: latest %q", ErrBadState, truncate(st.Latest, maxEcho))
		}
		if err := CheckURL(st.URL); err != nil {
			return fmt.Errorf("%w: %w", ErrBadState, err)
		}
	} else if st.URL != "" || len(st.Assets) > 0 {
		return fmt.Errorf("%w: page or files without a version", ErrBadState)
	}
	if st.SkipVersion != "" {
		if _, err := Parse(st.SkipVersion); err != nil {
			return fmt.Errorf("%w: skip %q", ErrBadState, truncate(st.SkipVersion, maxEcho))
		}
	}
	if len(st.ETag) > MaxETag {
		return fmt.Errorf("%w: etag", ErrBadState)
	}
	if len(st.Assets) > MaxAssets {
		return fmt.Errorf("%w: %d files", ErrBadState, len(st.Assets))
	}
	seen := make(map[string]bool, len(st.Assets))
	for _, a := range st.Assets {
		if !validAssetName(a.Name) || seen[a.Name] || a.Size < 0 {
			return fmt.Errorf("%w: file %q", ErrBadState, truncate(a.Name, maxEcho))
		}
		seen[a.Name] = true
		if err := CheckURL(a.URL); err != nil {
			return fmt.Errorf("%w: %w", ErrBadState, err)
		}
	}
	return nil
}

// SaveState writes the state to dir through a .part file. Only the owner
// can write the file; it holds nothing secret.
func SaveState(dir string, st State) error {
	if err := st.check(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode update state: %w", err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Base(dir), err)
	}
	return fsx.WriteFileAtomic(filepath.Join(dir, StateFile), append(data, '\n'), 0o644)
}

// Setup reports whether the remembered release has everything the Windows
// updater needs: the setup, the sums and their signature.
func (st State) Setup() bool { return hasSetup(st.Assets) }

func hasSetup(assets []Asset) bool {
	have := map[string]bool{}
	for _, a := range assets {
		have[a.Name] = true
	}
	return have[SetupName] && have[SumsName] && have[SumsSigName]
}
