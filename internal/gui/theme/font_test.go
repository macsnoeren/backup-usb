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

import (
	"strings"
	"testing"
)

func TestFontSpec(t *testing.T) {
	tests := []struct {
		role   FontRole
		dpi    int
		face   string
		height int
		weight int
	}{
		{Heading, 96, "Segoe UI Variable Display", -27, WeightSemibold},
		{Heading, 144, "Segoe UI Variable Display", -40, WeightSemibold},
		{Heading, 192, "Segoe UI Variable Display", -53, WeightSemibold},
		{Body, 96, "Segoe UI Variable Text", -14, WeightNormal},
		{Body, 144, "Segoe UI Variable Text", -21, WeightNormal},
		{Body, 192, "Segoe UI Variable Text", -28, WeightNormal},
		{Caption, 96, "Segoe UI Variable Small", -12, WeightNormal},
		{Caption, 144, "Segoe UI Variable Small", -18, WeightNormal},
		{Caption, 192, "Segoe UI Variable Small", -24, WeightNormal},
		{Button, 96, "Segoe UI Variable Text", -14, WeightNormal},
		{Button, 192, "Segoe UI Variable Text", -28, WeightNormal},
		{FontRole(99), 96, "Segoe UI Variable Text", -14, WeightNormal},
	}
	for _, tt := range tests {
		got := FontSpec(tt.role, tt.dpi)
		if got.Face != tt.face || got.Height != tt.height || got.Weight != tt.weight || got.Fallback != "Segoe UI" {
			t.Errorf("FontSpec(%d, %d) = %+v", tt.role, tt.dpi, got)
		}
	}
	// Every role has a font, the heading is the largest and the caption
	// the smallest, and doubling the DPI doubles the height.
	if len(FontRoles) != int(Button)+1 {
		t.Fatalf("FontRoles lists %d", len(FontRoles))
	}
	for _, r := range FontRoles {
		f := FontSpec(r, 96)
		if f.Height >= 0 || !strings.HasPrefix(f.Face, "Segoe UI Variable") {
			t.Errorf("role %d: %+v", r, f)
		}
		if d := FontSpec(r, 192).Height - 2*f.Height; d < -1 || d > 1 { // rounding of points to pixels
			t.Errorf("role %d: not linear: %d vs %d", r, FontSpec(r, 192).Height, f.Height)
		}
	}
	if FontSpec(Heading, 96).Height >= FontSpec(Body, 96).Height || FontSpec(Caption, 96).Height <= FontSpec(Body, 96).Height {
		t.Error("heading, body and caption out of order")
	}
}
