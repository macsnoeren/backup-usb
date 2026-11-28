# The manual

`manual.md` is the user manual, in English. `make manual` turns it into one
`dist/manual.html` with the pictures in `img/` embedded, so it works without
internet; the setup, the `.deb`, `.rpm` and `.tar.gz` and the release archives
contain it, and the **?** button of the program opens it.

Only a small part of Markdown is supported (see `scripts/genmanual`):
headings, paragraphs, lists, tables, code blocks, quotes, links to `https://`
or `#anchors`, and a picture on a line of its own: `![Caption](img/name.png)`.

## Screenshots

The pictures in `img/` come from the screenshot mode of the window
(`make screenshots`, Windows only; the CI job `screenshots` makes them on
`windows-latest`). To update them, download the artifact of that job, put the
PNG files in `img/` and commit them. A test checks that the manual uses
exactly the pictures that the screenshot mode makes.

`go run ./scripts/genmanual -placeholders` writes a plain grey picture for a
screenshot that is missing, so the manual can be built before the real
pictures exist.
