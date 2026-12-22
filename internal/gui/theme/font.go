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

package theme

// FontRole is what a piece of text is for.
type FontRole int

// The roles of the type scale.
const (
	Body    FontRole = iota // ordinary text, labels, lists
	Heading                 // the one sentence of the status screen
	Caption                 // the small line under it, footers
	Button                  // button text
)

// FontRoles lists every FontRole.
var FontRoles = []FontRole{Body, Heading, Caption, Button}

// Font describes a font as CreateFont wants it.
type Font struct {
	Face     string // the face to ask for
	Fallback string // the face to use when Face is not installed
	Height   int    // pixels, negative: the character height, not the cell
	Weight   int    // 400 normal, 600 semibold
}

// Font weights.
const (
	WeightNormal   = 400
	WeightSemibold = 600
)

// FontSpec is the font for a role at dpi: Segoe UI Variable in the optical
// size Windows 11 uses for that role, with Segoe UI as the fallback on
// Windows 10, sized from the scale in Default.
func FontSpec(role FontRole, dpi int) Font {
	f := Font{Fallback: "Segoe UI", Weight: WeightNormal}
	switch role {
	case Heading:
		f.Face, f.Weight = "Segoe UI Variable Display", WeightSemibold
		f.Height = -PointsPx(Default.Heading, dpi)
	case Caption:
		f.Face = "Segoe UI Variable Small"
		f.Height = -PointsPx(Default.Caption, dpi)
	case Button:
		f.Face = "Segoe UI Variable Text"
		f.Height = -PointsPx(Default.Button, dpi)
	default:
		f.Face = "Segoe UI Variable Text"
		f.Height = -PointsPx(Default.Body, dpi)
	}
	return f
}
