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
	"testing"
	"time"

	"github.com/macsnoeren/backup-usb/internal/gui/theme"
)

func TestToasts(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var ts Toasts
	if _, ok := ts.Current(); ok || ts.Expire(t0) {
		t.Fatal("empty queue shows something")
	}
	a := ts.Show("Saved and signed.", ToastSuccess, t0)
	if a.Until != t0.Add(4*time.Second) || a.Kind != ToastSuccess {
		t.Fatalf("toast %+v", a)
	}
	for _, tc := range []struct {
		name    string
		at      time.Time
		changed bool
		text    string
	}{
		{"just shown", t0, false, "Saved and signed."},
		{"almost", t0.Add(3999 * time.Millisecond), false, "Saved and signed."},
		{"gone", t0.Add(4 * time.Second), true, ""},
		{"stays gone", t0.Add(5 * time.Second), false, ""},
	} {
		changed := ts.Expire(tc.at)
		cur, _ := ts.Current()
		if changed != tc.changed || cur.Text != tc.text {
			t.Errorf("%s: changed %v, current %q", tc.name, changed, cur.Text)
		}
	}
	// A newer toast replaces the older; when the newer goes, the older
	// is gone too if its time is up, else it shows again.
	ts.Show("first", ToastInfo, t0)
	ts.Show("second", ToastWarning, t0.Add(time.Second))
	if cur, _ := ts.Current(); cur.Text != "second" {
		t.Errorf("current %q", cur.Text)
	}
	if ts.Expire(t0.Add(4500 * time.Millisecond)) {
		t.Error("the first expired behind the second, which still shows")
	}
	if cur, ok := ts.Current(); !ok || cur.Text != "second" {
		t.Errorf("after the first expired: %+v %v", cur, ok)
	}
	for k, tone := range map[ToastKind]theme.State{ToastInfo: theme.Busy, ToastSuccess: theme.Success, ToastWarning: theme.Warning} {
		if toastTone(k) != tone {
			t.Errorf("tone of %d: %v", k, toastTone(k))
		}
	}
}

func TestToastRectAndRender(t *testing.T) {
	for _, dpi := range []int{96, 192} {
		w, h := MinStatusSize(dpi, false)
		rc := ToastRect(w, h, dpi)
		if rc.X != theme.Px(statusMargin, dpi) || rc.Right() != w-theme.Px(statusMargin, dpi) || rc.Bottom() != h-theme.Px(statusMargin, dpi) || rc.H != theme.Px(toastHeight, dpi) {
			t.Errorf("dpi %d: %+v in %dx%d", dpi, rc, w, h)
		}
	}
	if rc := ToastRect(10, 10, 96); rc.W != 0 {
		t.Errorf("tiny window: %+v", rc)
	}
	for _, p := range []theme.Palette{theme.Light(), theme.Dark()} {
		for _, k := range []ToastKind{ToastInfo, ToastSuccess, ToastWarning} {
			img := renderToast(toastSpec{W: 300, H: 36, DPI: 96, Palette: p, Tone: toastTone(k)})
			if !opaque(img) {
				t.Fatal("not opaque")
			}
			if c := img.NRGBAAt(0, 0); c != nrgba(p.Background) {
				t.Errorf("%s kind %d: corner %+v", p.Name, k, c)
			}
			fill := p.ForState(toastTone(k))
			if c := img.NRGBAAt(150, 18); c != nrgba(fill) {
				t.Errorf("%s kind %d: middle %+v, want %+v", p.Name, k, c, fill)
			}
			if c := theme.Contrast(badgeText(p, toastTone(k)), fill); c < theme.MinTextContrast {
				t.Errorf("%s kind %d: text contrast %.2f", p.Name, k, c)
			}
		}
	}
}
