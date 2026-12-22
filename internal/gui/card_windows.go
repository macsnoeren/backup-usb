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

package gui

import (
	"image"
	"unsafe"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
)

// cardPicture is the rendered card, kept until its spec changes.
type cardPicture struct {
	spec cardSpec
	bgra []byte // the pixels as a top-down 32-bit DIB
}

// update renders the card again when the spec changed.
func (c *cardPicture) update(spec cardSpec) {
	if c.bgra != nil && c.spec == spec {
		return
	}
	c.spec = spec
	c.bgra = bgra(renderCard(spec))
}

// bgra converts an opaque image to the byte order a DIB wants.
func bgra(img *image.NRGBA) []byte {
	out := make([]byte, len(img.Pix))
	for i := 0; i+3 < len(img.Pix); i += 4 {
		out[i], out[i+1], out[i+2], out[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], 255
	}
	return out
}

// paint blits the card at the rectangle it was rendered for.
func (c *cardPicture) paint(hdc win.HDC, at Rect) {
	if c.spec.W != at.W || c.spec.H != at.H {
		return
	}
	blit(hdc, c.bgra, at)
}

// blit copies top-down 32-bit pixels of the size of at onto the DC.
func blit(hdc win.HDC, pixels []byte, at Rect) {
	if len(pixels) < at.W*at.H*4 || at.W <= 0 || at.H <= 0 {
		return
	}
	var bmi win.BITMAPINFO
	bmi.BmiHeader.SetBiSize()
	bmi.BmiHeader.Width = int32(at.W)   //nolint:gosec // pixel counts
	bmi.BmiHeader.Height = -int32(at.H) //nolint:gosec // negative: top-down
	bmi.BmiHeader.Planes = 1
	bmi.BmiHeader.BitCount = co.BITCOUNT_32
	bmi.BmiHeader.Compression = co.BI_RGB
	_, _ = hdc.SetDIBitsToDevice(
		win.POINT{X: int32(at.X), Y: int32(at.Y)}, win.SIZE{Cx: int32(at.W), Cy: int32(at.H)}, //nolint:gosec // pixel counts
		win.POINT{}, 0, at.H, unsafe.Pointer(&pixels[0]), &bmi, co.DIB_COLORS_RGB) //nolint:gosec // Win32 call
}

// rect converts to the Win32 form.
func (r Rect) rect() win.RECT {
	return win.RECT{Left: int32(r.X), Top: int32(r.Y), Right: int32(r.Right()), Bottom: int32(r.Bottom())} //nolint:gosec // pixel counts
}
