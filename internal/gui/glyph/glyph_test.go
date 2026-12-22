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

package glyph

import (
	"bytes"
	"image"
	"testing"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
	"github.com/macsnoeren/backup-usb/internal/testutil"
)

// ascii renders alpha as characters, a picture that is stable across Go
// versions (PNG bytes are not).
func ascii(img *image.NRGBA) []byte {
	const ramp = " .:-=+*#%@"
	var b bytes.Buffer
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			a := int(img.NRGBAAt(x, y).A)
			b.WriteByte(ramp[a*(len(ramp)-1)/255])
		}
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func TestGolden(t *testing.T) {
	c := theme.RGB(0x005FB8)
	for _, k := range Kinds {
		testutil.Golden(t, "glyph-"+Names[k]+".txt", ascii(Draw(k, 48, c, 0)))
	}
	testutil.Golden(t, "glyph-spinner-3.txt", ascii(Draw(Spinner, 48, c, 3)))
}

func TestEveryKind(t *testing.T) {
	if len(Kinds) != len(Names) || len(Kinds) != int(Spinner)+1 {
		t.Fatalf("%d kinds, %d names", len(Kinds), len(Names))
	}
	c := theme.RGB(0x22A05B)
	for _, k := range Kinds {
		for _, size := range []int{16, 32, 64, 96} {
			img := Draw(k, size, c, 0)
			if img.Bounds() != image.Rect(0, 0, size, size) {
				t.Errorf("%s %d: bounds %v", Names[k], size, img.Bounds())
			}
			opaque := 0 // pixels that are mostly covered
			for y := 0; y < size; y++ {
				for x := 0; x < size; x++ {
					p := img.NRGBAAt(x, y)
					if p.A >= 128 {
						opaque++
					}
					if p.A != 0 && (p.R != c.R || p.G != c.G || p.B != c.B) {
						t.Fatalf("%s %d: colour %+v at %d,%d", Names[k], size, p, x, y)
					}
				}
			}
			if opaque < size*size/48 {
				t.Errorf("%s %d: only %d covered pixels", Names[k], size, opaque)
			}
			// A margin stays clear, so the glyph never touches its frame.
			for _, x := range []int{0, size - 1} {
				for y := 0; y < size; y++ {
					if img.NRGBAAt(x, y).A != 0 || img.NRGBAAt(y, x).A != 0 {
						t.Fatalf("%s %d: touches the edge at %d,%d", Names[k], size, x, y)
					}
				}
			}
		}
	}
	// The spinner turns: frames differ and wrap around.
	f0, f1 := Draw(Spinner, 48, c, 0), Draw(Spinner, 48, c, 1)
	if bytes.Equal(f0.Pix, f1.Pix) {
		t.Error("spinner frames 0 and 1 are the same")
	}
	if !bytes.Equal(f0.Pix, Draw(Spinner, 48, c, Frames).Pix) || !bytes.Equal(f1.Pix, Draw(Spinner, 48, c, -7).Pix) {
		t.Error("spinner frames do not wrap")
	}
	// A static kind ignores the frame; an unknown kind draws the plug.
	if !bytes.Equal(Draw(Check, 32, c, 0).Pix, Draw(Check, 32, c, 5).Pix) {
		t.Error("check depends on the frame")
	}
	if !bytes.Equal(Draw(Kind(99), 32, c, 0).Pix, Draw(Plug, 32, c, 0).Pix) {
		t.Error("unknown kind")
	}
}
