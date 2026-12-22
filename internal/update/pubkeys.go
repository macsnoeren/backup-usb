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

// PublicKeys are the owner's release signing keys (Ed25519, hex), made once
// with scripts/genreleasekey. The matching seed is the CI secret
// RELEASE_SIGNING_SEED; it is never in this repository.
//
// Rotation: add the new key here first and release; remove the old key only
// when no supported version still needs it. Installations that only know
// a removed key cannot verify newer releases and must be updated by hand.
//
// With an empty list the updater refuses every release (ErrNoReleaseKey)
// and scripts/check-release.sh refuses to release.
var PublicKeys = []string{"f03433281287f726bc7ea896fffaca5dbb6c8ca3dea922fe784281d7701e2973"}
