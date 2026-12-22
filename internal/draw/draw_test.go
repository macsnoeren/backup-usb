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

package draw

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestDistances(t *testing.T) {
	for _, tt := range []struct {
		name string
		d    float64
		want float64
	}{
		{"centre of circle", Circle(5, 5, 5, 5, 3), -3},
		{"on circle", Circle(8, 5, 5, 5, 3), 0},
		{"outside circle", Circle(10, 5, 5, 5, 3), 2},
		{"centre of rect", RoundRect(10, 10, 0, 0, 20, 20, 4), -10},
		{"rect edge", RoundRect(20, 10, 0, 0, 20, 20, 4), 0},
		{"rect corner is rounded", RoundRect(20, 20, 0, 0, 20, 20, 4), 4*math.Sqrt2 - 4},
		{"on segment", Segment(5, 0, 0, 0, 10, 0, 2), -1},
		{"beside segment", Segment(5, 3, 0, 0, 10, 0, 2), 2},
		{"past segment end", Segment(12, 0, 0, 0, 10, 0, 2), 1},
		{"on ring", Ring(8, 5, 5, 5, 3, 2), -1},
		{"inside ring hole", Ring(5, 5, 5, 5, 3, 2), 2},
	} {
		if math.Abs(tt.d-tt.want) > 1e-9 {
			t.Errorf("%s: %.6f, want %.6f", tt.name, tt.d, tt.want)
		}
	}
}

func TestMix(t *testing.T) {
	a, b := Bytes(0, 100, 200), Bytes(100, 100, 0)
	if m := Mix(a, b, 0); m != a {
		t.Errorf("t=0: %+v", m)
	}
	if m := Mix(a, b, 1); m != b {
		t.Errorf("t=1: %+v", m)
	}
	if m := Mix(a, b, 0.5); m != (RGB{50, 100, 100}) {
		t.Errorf("t=0.5: %+v", m)
	}
}

func TestRender(t *testing.T) {
	red := Bytes(255, 0, 0)
	img := Render(20, 20, 4, func(x, y float64) (RGB, bool) {
		return red, Circle(x, y, 10, 10, 8) <= 0
	})
	if img.Bounds() != image.Rect(0, 0, 20, 20) {
		t.Fatalf("bounds %v", img.Bounds())
	}
	if c := img.NRGBAAt(10, 10); c != (color.NRGBA{R: 255, A: 255}) {
		t.Errorf("centre %+v", c)
	}
	if c := img.NRGBAAt(0, 0); c.A != 0 {
		t.Errorf("corner %+v", c)
	}
	// The edge is partly covered: smooth, not jagged.
	if c := img.NRGBAAt(15, 4); c.A == 0 || c.A == 255 || c.R != 255 {
		t.Errorf("edge %+v", c)
	}
	// Full coverage is opaque; empty is transparent.
	if c := Render(1, 1, 2, func(float64, float64) (RGB, bool) { return red, true }).NRGBAAt(0, 0); c.A != 255 {
		t.Errorf("full %+v", c)
	}
}

func TestOver(t *testing.T) {
	dst := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			dst.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
		}
	}
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 200, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 200, A: 128})
	src.SetNRGBA(0, 1, color.NRGBA{R: 200, A: 0})
	Over(dst, src, 1, 1)
	if c := dst.NRGBAAt(1, 1); c != (color.NRGBA{R: 200, A: 255}) {
		t.Errorf("opaque %+v", c)
	}
	if c := dst.NRGBAAt(2, 1); c.R != 100 || c.B != 100 || c.A != 255 {
		t.Errorf("half %+v", c)
	}
	if c := dst.NRGBAAt(1, 2); c != (color.NRGBA{B: 200, A: 255}) {
		t.Errorf("transparent %+v", c)
	}
	if c := dst.NRGBAAt(0, 0); c != (color.NRGBA{B: 200, A: 255}) {
		t.Errorf("untouched %+v", c)
	}
	Over(dst, src, 3, 3) // partly outside: no panic
}
