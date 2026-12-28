# Changelog

All notable changes to USB Backup are listed here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), without dates and
links, and the version numbers follow
[Semantic Versioning](https://semver.org/).

New changes go under **Unreleased**. To release, rename that heading to the
new version (`## 1.2.3`), add an empty `## Unreleased` above it, commit and
push (see "Releasing" in the README). The release workflow refuses a version
without a section here and uses the section as the release notes.

## Unreleased

## 1.1.1

### Fixed

- The headline of the status window runs over two lines again. In 1.1.0 it
  was cut after the first ("Everything is fine. You can re…").
- Browse and restore: the columns with the size and the date are wide enough
  for their texts.

## 1.1.0

### Added

- Browse and restore can restore the open folder or the whole backup of a
  source, besides what is ticked. A window shows the progress, with Cancel;
  the result also names files that were skipped or got another name.

### Changed

- One button, *Restore to a folder…*, replaces *Save in…* and *To Restored
  on the desktop*. Restoring a folder to its original place asks first,
  because files that still exist get a second copy next to them.
- `restore` reports its progress in bytes, also within one large file.
- A file that is damaged in the backup no longer stops a restore: the others
  are restored, the damaged ones are named, and the exit code is still 12 or
  13. A file asked for twice (itself and its folder) is restored once.
- Updated the modules for encryption (`age` 1.4.0, `x/crypto`, `x/sys`).
  Backups and vaults of older versions open as before; nothing has to be
  encrypted again, because the keys were post-quantum from the start.

### Fixed

- A disk that is plugged in or removed while the setup asks for a USB disk,
  or while the settings are open, now appears in or leaves the list by itself.
  Before, the setup needed Back and Next. A chosen disk and a typed name stay.
- *Register* first looks whether the chosen disk is still the one on that
  drive letter. `enroll E:` takes drive E:, also when another disk has `E:`
  as its label.
- Browse and restore: the names in the path above the files are no longer
  cut. Each button is as wide as its name, and folders in the middle of a
  long path make room behind "…". The list shows names without the path of
  the open folder.
- The window no longer flickers while many small files are backed up: the
  progress is reported at most once per percent or once a second, and only
  the parts that change are drawn again. The progress bar, which did not
  move during a backup, now does.
- Browse and restore and `list` show the size (and the window the number of
  files) of what is in a folder. Folders showed 0 B, as if nothing had been
  backed up.

## 1.0.1

### Changed

- The General settings page shows the source folders over the full width,
  with the other groups in two columns under them; `waitSeconds` and
  `requireHardwareSerial` moved to Advanced. The license notice in About and
  `--version` says that use is at your own risk; the manual has a section
  on license and liability.

### Fixed

- The window's process did not end after Exit (since the new look), and the
  screenshot job of the CI hung on it.
- Clipped texts in the window: the headline of the status card, the title
  of the setup wizard, labels and check boxes of the General form, the
  buttons of Browse and restore, the check box of Updates; check boxes were
  unreadable in the dark theme; the Updates page always showed its check
  box off, so Save could switch the daily check off unasked.
- The password dialog and the settings window give the focus to the first
  field at once.

## 1.0.0

### Added

- Automatic updates. Once a day the program asks the release page on GitHub
  for a newer version (the only network access it has; nothing but the
  request is sent). Windows: a strip in the window offers *Install*, which
  downloads the setup, checks the owner's Ed25519 signature on `SHA256SUMS`
  and the checksum of the setup, and starts it; *Later*, *Skip this version*
  and *What's new*. New settings section **Updates** with *Check now*.
  Linux: `update check` names the version and the release page.
- `usb-backup-cli update check [--auto]`, `update download`, `update skip
  <version>` and `update verify <SHA256SUMS> <SHA256SUMS.ed25519> [version]`.
- Releases carry `SHA256SUMS.ed25519`, a signature with the owner's release
  key over the release version and the checksums, which the program itself
  checks; the public keys are built in (`internal/update/pubkeys.go`). A
  release without the signing secret fails.
- Settings `updateCheck` (on by default) and `updateRepo`
  (`https://github.com/<owner>/<repo>`). Both are signed like every other
  setting, so an older version refuses a settings file that contains them:
  downgrade only after removing them with the newer version's `config set`.

### Changed

- The Windows window has a new look: it follows the light or dark theme and
  the accent colour of Windows (and a contrast theme, with system colours
  only), uses the system fonts and can be resized. The status is a card
  with an icon and a thin progress bar; under it a small card per disk with
  the last backup, the free space and the health. Short messages at the
  bottom replace most of the confirmation dialogs.
- The settings are one window with the sections on the left; **General** is
  a form that saves every change at once, the remaining settings are a list
  under **Advanced**. **Browse and restore** has a folder tree, a path of
  crumbs, a search field and check boxes. The first-time setup is a wizard
  of five steps (password, break-glass key, folders, disk, ready).
- The program declares itself a Windows 10/11 application with the common
  controls 6 and long paths (application manifest).

### Removed

- The setting `webhookUrl`, which was never used. A settings file that still
  contains it loads; the key disappears the next time the settings are saved.

## 0.3.0

### Added

- Windows: USB Backup can keep running next to the clock when the window is
  closed (*General and sources*, off by default). The window comes forward
  when a registered disk is plugged in; any other stick does nothing.
- Windows: it can start there, hidden, when a user logs in (a separate tick
  box, off by default).

### Changed

- Windows: "another backup is running" is no longer shown as a failed backup.
- Windows: the settings ask for administrator rights when they are needed, and
  open in a window of their own. *Run as administrator* is not needed any more,
  and backups keep running without those rights.

### Fixed

- Forgetting a disk, or any other change of the settings, without
  administrator rights said "writing to the backup disk failed". It now says
  that the settings folder cannot be changed, and why.
- `keys rotate` without administrator rights left a new key in the vault that
  was not used.

## 0.2.0

### Added

- Any number of disks: they take turns, and the one that was used longest ago
  is next. The window and `disks` show whose turn it is.
- How often a backup is made can be chosen under *General and sources*: every
  week, day or month, or every time a disk is plugged in.
- A program icon, for the window, the programs and the setup.
- The window shows how many backups are on the disk and how much space is
  free, also after the disk was ejected; `status` shows the same.
- Windows: a menu bar with *File → Settings…*, *File → Exit* and
  *Help → About USB Backup…*. The About box needs no password and shows the
  version, platform, settings folder, whether keys are set up, and the
  license.

### Changed

- Odd and even weeks are gone: settings with `oddEven` or `roundRobin` now use
  `inTurn`, and `enroll --weeks` does not exist any more. A week without a
  backup, and week 53, no longer use a disk twice in a row.
- After a change of `schedule` the older backups on a disk can still be listed
  and restored, and count for `keepPerDisk`.
- A `folderPattern` whose folders could be mixed up with older backups on the
  disk is refused.
- `ejectAfter` is now on by default: after a good backup the disk is ejected
  and the window says that it can be unplugged, or that it is still in use.
- Windows: password windows have the focus in the password field; Enter
  presses OK and Escape closes the window.

### Removed

- Daily and weekly tasks, with the Schedule screen. A backup starts when a
  registered disk is plugged in (a tick box under *General and sources* that
  shows the real state, or `install`). The Windows setup removes tasks that an
  older version made.

### Fixed

- `THIRD-PARTY-NOTICES.txt` lacked the license of Go itself.
- Windows: an empty password crashed the program instead of being refused.
- Windows: updating a disk after replacing the key (`keys rewrap`) failed on
  FAT and exFAT disks, because the old file was still open.
- Built with a Go version without known holes in `os.Root` (GO-2026-6604,
  GO-2026-4970, GO-2026-4602); Go 1.26.9 is now the minimum.
- Windows: *Open log* looked in the wrong folder.
- Windows: cancelling *Save in…* when restoring still restored the files, to
  `Restored` on the desktop. That folder now has its own button.
- `disks` printed `%!(EXTRA …)` after disks that are not registered.
- `ejectAfter` did not work: the disk was ejected while the backup folder was
  still open. On Windows, hard disks are now ejected the way "Safely remove
  hardware" does, which needs no administrator rights.
- Windows: on a fresh installation the gear asked for a vault password that
  did not exist yet, so the first-time setup could not be reached. It now
  starts the setup; the new command `keys check` tells the two apart.
- Windows: the main window stayed frozen after the break-glass screen, and
  choosing an existing file for the break-glass key deleted that file.
- Windows: the settings screens ignored the real settings (folders, language
  and timeout were read from the wrong field of the CLI's answer).
- Windows: drop-down lists opened without any items, so only the first choice
  could be used; the language list always showed English.
- Cancelling while the backup was being checked was reported as a failed
  check (exit 12) instead of cancelled.
- A source folder that does not exist (such as the default `C:\Data`) blocked
  saving every setting and adding or removing other folders.
- Windows: switching off "start a backup when a disk is inserted" failed when
  that task did not exist.
- `keys init` without administrator rights left a vault behind that blocked
  every later attempt; it now checks first and undoes a failed run.

## 0.1.0

First version, not published.

### Added

- `usb-backup-cli` for Windows and Linux (amd64 and arm64) and the Windows
  window `usb-backup.exe`, which drives the CLI.
- Backups of source folders to registered USB disks as one zip per source
  per ISO week, with two disks taking turns (odd and even weeks) and 25
  weekly folders kept per disk by default.
- Every backup is verified after writing: SHA-256 per file, the zip
  structure and a read-back from the disk. Rotation only deletes old weekly
  folders after the new backup passed that check.
- Encryption with age and post-quantum keys (ML-KEM-768 + X25519). The
  computer only holds the public keys; a password vault and an offline
  break-glass key are needed to restore.
- Disks are recognised by a signed `disk-id.json` and their serial numbers.
  Settings, registrations and public keys are signed by the operator.
- Commands `run`, `verify`, `list`, `restore`, `status`, `enroll`, `disks`,
  `forget`, `keys` (init, passwd, rotate, rewrap, status), `config`,
  `install`, `uninstall`, `eject`, `version` and `help`, with `--json` output
  and fixed exit codes.
- Scheduling: Windows Task Scheduler (on USB insert, daily, weekly) and
  systemd timers plus a udev rule on Linux.
- Key rotation and re-wrapping of existing backups without re-encrypting the
  data.
- English and Dutch user texts.
- Windows setup (NSIS), `.deb`, `.rpm` and `.tar.gz` packages, and
  `SHA256SUMS` signed with Sigstore cosign.
- GPL-3.0-or-later license notices in all source files, `version` output and
  the window; `THIRD-PARTY-NOTICES.txt` for the bundled modules.
