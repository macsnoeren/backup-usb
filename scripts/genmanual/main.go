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

// Command genmanual turns docs/manual/manual.md into one manual.html with
// the screenshots embedded, so it works without internet. Run "make manual".
// With -placeholders it first writes a plain grey picture for every
// screenshot that is missing (see docs/manual/README.md).
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	in := flag.String("in", "docs/manual/manual.md", "the manual in Markdown")
	out := flag.String("out", "dist/manual.html", "the HTML file to write")
	version := flag.String("version", "dev", "program version shown in the manual")
	placeholders := flag.Bool("placeholders", false, "write a grey placeholder for every missing screenshot")
	flag.Parse()
	if err := run(*in, *out, *version, *placeholders); err != nil {
		fmt.Fprintln(os.Stderr, "genmanual:", err)
		os.Exit(1)
	}
}

func run(in, out, version string, placeholders bool) error {
	md, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	dir := filepath.Dir(in)
	if placeholders {
		if err := writePlaceholders(string(md), dir); err != nil {
			return err
		}
	}
	data, err := build(string(md), dir, version)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil {
		return err
	}
	return os.WriteFile(out, data, 0o644)
}

// build renders the whole page; images are read from dir.
func build(md, dir, version string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	p, err := render(md, func(name string) ([]byte, error) { return fs.ReadFile(root.FS(), name) })
	if err != nil {
		return nil, err
	}
	title := "USB Backup manual"
	for _, h := range p.headings {
		if h.level == 1 {
			title = h.text
			break
		}
	}
	var b bytes.Buffer
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; img-src data:; style-src 'unsafe-inline'\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n<style>%s</style>\n</head>\n<body>\n<main>\n", html.EscapeString(title), css)
	fmt.Fprintf(&b, "<p class=\"version\">Version %s</p>\n", html.EscapeString(version))
	b.WriteString("<nav><h2 id=\"contents\">Contents</h2>\n<ol>\n")
	for _, h := range p.headings {
		if h.level == 2 {
			fmt.Fprintf(&b, "<li><a href=\"#%s\">%s</a></li>\n", h.id, html.EscapeString(h.text))
		}
	}
	b.WriteString("</ol>\n</nav>\n")
	b.WriteString(p.body.String())
	b.WriteString("</main>\n</body>\n</html>\n")
	return b.Bytes(), nil
}

const css = `
:root { color-scheme: light dark; --fg: #1d2330; --bg: #ffffff; --muted: #5b6475; --line: #d8dde6; --code: #f2f4f8; --accent: #1f5fbf; }
@media (prefers-color-scheme: dark) { :root { --fg: #e6e9ef; --bg: #15181e; --muted: #a0a8b8; --line: #343a46; --code: #232833; --accent: #7fb0ff; } }
body { margin: 0; background: var(--bg); color: var(--fg); font: 16px/1.55 "Segoe UI", system-ui, sans-serif; }
main { max-width: 52rem; margin: 0 auto; padding: 1.5rem 1rem 4rem; }
h1 { font-size: 2rem; margin: 0 0 .25rem; }
h2 { margin-top: 2.5rem; padding-top: .5rem; border-top: 1px solid var(--line); }
h3 { margin-top: 1.75rem; }
a { color: var(--accent); }
code, pre { background: var(--code); border-radius: 4px; font: 14px/1.45 Consolas, ui-monospace, monospace; }
code { padding: .05rem .3rem; }
pre { padding: .75rem 1rem; overflow-x: auto; }
pre code { padding: 0; background: none; }
table { border-collapse: collapse; width: 100%; margin: 1rem 0; display: block; overflow-x: auto; }
th, td { border: 1px solid var(--line); padding: .35rem .6rem; text-align: left; vertical-align: top; }
th { background: var(--code); }
blockquote { margin: 1rem 0; padding: .5rem 1rem; border-left: 4px solid var(--accent); background: var(--code); }
figure { margin: 1.25rem 0; }
img { max-width: 100%; height: auto; border: 1px solid var(--line); border-radius: 4px; }
figcaption { color: var(--muted); font-size: .9rem; }
nav ol { columns: 2; }
.version { color: var(--muted); margin: 0 0 1rem; }
@media print { nav { display: none; } h2 { break-before: page; border: 0; } }
`

// writePlaceholders writes a grey picture for every screenshot the manual
// names that does not exist yet; the screenshot mode (make screenshots)
// replaces them with the real windows.
func writePlaceholders(md, dir string) error {
	for _, line := range strings.Split(md, "\n") {
		m := imageRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(m[2]))
		if _, err := os.Stat(p); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(p, placeholder(), 0o644); err != nil {
			return err
		}
		fmt.Println("placeholder", m[2])
	}
	return nil
}

// placeholder is a grey 640x400 picture with a frame and a cross.
func placeholder() []byte {
	const w, h = 640, 400
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := uint8(232)
			if x < 2 || y < 2 || x >= w-2 || y >= h-2 || x*h/w == y || (w-1-x)*h/w == y {
				c = 170
			}
			img.SetGray(x, y, color.Gray{Y: c})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img) // a bytes.Buffer never fails
	return b.Bytes()
}
