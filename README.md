[![ci](https://github.com/macsnoeren/backup-usb/actions/workflows/ci.yml/badge.svg)](https://github.com/macsnoeren/backup-usb/actions/workflows/ci.yml)
[![release](https://github.com/macsnoeren/backup-usb/actions/workflows/release.yml/badge.svg)](https://github.com/macsnoeren/backup-usb/actions/workflows/release.yml)
<img src="docs/icon.png" alt="" width="96" align="right">

# USB Backup

Verified, encrypted backups of your folders to USB disks that you register.
Plug in the disk whose turn it is and the backup runs; when the screen
says *Everything is fine*, take the disk out again.

- Use one disk or as many as you like (two, three, four…): they take turns, and
  the one that was used longest ago is next.
- A backup every week, day or month, or every time a disk is plugged in. Each
  disk keeps the last 25 backups by default.
- Every backup is checked after writing (each file's SHA-256, the zip
  structure, and the file read back from the disk). Old folders are only
  deleted after the new backup passed that check.
- Backups are encrypted with [age](https://age-encryption.org) using
  post-quantum keys. The computer only holds the public keys, so automatic
  backups need no password. Restoring needs the vault password, or the
  break-glass key from your safe.
- A disk is recognised by a signed ID file and its serial numbers, not by
  its label, so nothing is ever written to (or deleted from) a random stick.

Windows: `usb-backup.exe` (window) and `usb-backup-cli.exe` (does all the
work). Linux: `usb-backup-cli`.

## Contents

1. [Install](#1-install)
2. [First-time setup](#2-first-time-setup)
3. [Daily use](#3-daily-use)
4. [Restore files](#4-restore-files)
5. [Emergency restore with the break-glass key](#5-emergency-restore-with-the-break-glass-key)
6. [Settings](#6-settings)
7. [Command reference and exit codes](#7-command-reference-and-exit-codes)
8. [Files and folders](#8-files-and-folders)
9. [Building and testing](#9-building-and-testing)
10. [License](#10-license)

## 1. Install

### Windows

Run `USB-Backup-Setup.exe` from the release page and follow the steps. It
installs to `C:\Program Files\USB Backup`, adds a start-menu entry and puts
`usb-backup-cli` in the PATH. At the end the USB Backup window opens.

Silent install: `USB-Backup-Setup.exe /S`. To roll out the same settings on
several PCs: `usb-backup-cli config import settings.json` (made with
`config export` on another PC; contains no keys).

Uninstalling (Apps and features) removes the program and its scheduled
tasks. Settings, registrations and your vault stay unless you tick them in
the uninstaller. Backups on the USB disks are never touched.

### Linux

```
sudo apt install ./usb-backup_<version>_amd64.deb     # Debian, Ubuntu
sudo dnf install ./usb-backup-<version>.x86_64.rpm    # Fedora, RHEL
# other distributions:
tar xzf usb-backup-<version>-linux-amd64.tar.gz && cd usb-backup-<version>-linux-amd64 && sudo ./install.sh
```

Recommended: `udisks2` (mount sticks without root) and `smartmontools`
(disk health). Nothing runs automatically after installing; you switch on
backups yourself (step 2.5).

## 2. First-time setup

You do this once, as the **administrator** (the "operator"). The settings
folder `C:\ProgramData\USB Backup` is writable for administrators only, so on
Windows the window asks for administrator rights when you open the settings
(in a window of their own; backups keep running without those rights). Choose
*No* there to only look, browse and restore. On Linux use `sudo` for a system-wide setup in `/etc/usb-backup`, or
run as yourself for `~/.config/usb-backup`.

### With the window (Windows)

Click the gear (⚙) at the top right and agree to the question about
administrator rights. On a fresh installation there is no password yet, so a
wizard of five steps opens:

1. **Vault password**: at least 12 characters, twice.
2. **Break-glass key**: choose a **new** file, print it and keep the printout
   in a safe. Tick *I have stored the break-glass key safely* to continue;
   the wizard cannot be closed before that.
3. **Folders to back up**: **Add folder…** for every folder, with a short tag
   (for example `Data`, `Accounts`). The tag becomes the file name on the
   disk.
4. **USB disk**: plug in a disk, select it, **Register** (the name `BACKUP1`,
   `BACKUP2`, … is filled in). Do the same with every other disk; you can add
   a disk at any time, and it is then the next one to be used.
5. **Finish** opens the settings. From now on the gear asks for the vault
   password.

The settings are one window: the sections on the left (General, Disks, Keys,
Browse and restore, Updates, Log and language, About, Help), the chosen
section on the right. **General** is a form; every change is saved at once
and confirmed with a short message at the bottom. Check there how often a
backup is made (*every week* unless you change it) and that *Start a backup
when a registered disk is inserted* is ticked; without it a backup only
starts while the window is open.

### With the command line (Windows or Linux)

```
# 2.1 Keys: a vault (password) and a break-glass key file, written once.
usb-backup-cli keys init --breakglass-out /media/safe-stick/breakglass.txt
#     (asks the new password twice; print the break-glass file and store it offline)

# 2.2 What to back up
usb-backup-cli config add-source --tag Data --path /home/maurice/Documents
usb-backup-cli config add-source --tag Photos --path /home/maurice/Pictures

# 2.3 Register every disk (each asks the vault password)
usb-backup-cli enroll /dev/sdb1 --name BACKUP1      # Windows: enroll E: ...
usb-backup-cli enroll /dev/sdc1 --name BACKUP2
usb-backup-cli disks                                # check, and see whose turn it is
usb-backup-cli config set schedule day              # optional: insert, day, isoWeek (default) or month

# 2.4 Try it without writing anything
usb-backup-cli run --dry-run

# 2.5 Back up when a registered disk is plugged in
usb-backup-cli install                                 # "install --check" shows whether it is on
```

On Linux, `install` needs root (it writes a systemd unit and a udev rule). A
run only does something when the right disk is there and the last backup of
this week is older than `minIntervalHours` (20).

### Next to the clock (Windows, optional)

Tick *Keep running next to the clock when the window is closed* under
**General and sources** (or `config set trayIcon true`, and
`install` again if a backup starts when a disk is plugged in). It is off by
default.

- Closing the window hides it; the icon stays and USB Backup keeps looking
  for disks. Click the icon to open the window; right-click → *Exit* ends the
  program (not during a backup, and not while the settings are open).
- The window comes forward by itself when a registered disk is plugged in,
  and when a backup failed or has warnings. Any other stick does nothing.
- *Start hidden next to the clock when a user logs in to Windows* is a
  separate tick box (`install --trigger login`), for all users of the
  computer and only for a program in Program Files. If the disk that is due is plugged in already, its backup starts
  then, unless a backup is made *every time a disk is plugged in*.
- An older version refuses settings that were saved with this version
  ("unknown setting trayIcon"). To go back, uninstall with *Remove settings*
  ticked and set it up again. Keep the vault and the break-glass key: older
  backups need them.

### Taking turns

- With more than one disk the one that was used longest ago is next. A disk
  that was never used goes first. When nothing is known yet (a new
  installation), any disk may start.
- Another disk is refused, with a message that says which one to plug in.
  `run --any-disk` makes an exception; **Forget** takes a lost or broken disk
  out of the turn; the disk does not have to be connected.
- With *every day*, *week* or *month* the turn passes once per day, week or
  month. Until then, plugging in the same disk again refreshes that backup
  (after `minIntervalHours`). A period without a backup skips no disk.
- With *every time a disk is plugged in* every backup gets its own folder and
  the turn passes each time. Plugging in the same disk within
  `duplicateGuardMinutes` (10) does nothing.
- "Every day" does not start anything by itself: a backup starts when a disk
  is plugged in or when the window is opened.
- After a change of frequency the older backups stay on the disk, can be
  restored, and count for `keepPerDisk`.
- Whose turn it is, is kept in `usb-backup.turns.json` in the log folder of
  this computer. When that file is lost, every disk is accepted once again.

> **Important:** without the vault password **and** without the
> break-glass key, the backups cannot be read by anyone, including you.
> Test the break-glass key once (step 5) and keep it in a safe.

## 3. Daily use

Plug in the disk that is due. The window shows what happens:

| You see | What to do |
| --- | --- |
| *Insert USB disk BACKUP1* | Plug in BACKUP1. |
| *It is the turn of BACKUP1. Remove BACKUP2 and insert BACKUP1* | Swap the disks. |
| *The backup of 2026-W47 was made on BACKUP1. Next: BACKUP2* | Nothing: BACKUP2 is for the next week (or day, or month). |
| *This disk is not registered* | It is not one of your backup disks. |
| *Backup in progress, do not remove the disk* (with progress) | Wait; **Cancel** stops safely. |
| *Checking the backup* | Wait. |
| *Everything is fine. You can remove the disk* | Click **Safely remove disk**, take it out, and put it away from the computer. |
| *Backup made, but 3 files were in use* (orange) | **Details** lists them; close those programs next time. |
| *Backup failed* (red) | Read the reason; old backups were not deleted. **Try again**. |
| *This disk must be updated by the administrator* | Backups still work; the administrator runs *Keys → Update disk now* after a key change. |

From the command line:

```
usb-backup-cli status            # connected disks: health, free space, folders, last backup
usb-backup-cli run               # make a backup now (to the disk that is due)
usb-backup-cli run --any-disk    # to any registered disk
usb-backup-cli verify            # check the newest backup again (without key: the encrypted file)
usb-backup-cli verify --all --full            # unpack and check everything (vault password), e.g. monthly
```

Each disk keeps 25 period folders; with two disks that is about a year of
history. Deleting old folders only ever happens after the new backup was
verified, and only for folders like `2026/47` that this program made.

### A copy in a local folder (optional)

Next to the disks, the program can keep a copy of all backups in a folder on
this computer: a second internal disk, an external disk that stays
connected, or a folder that OneDrive (or a similar program) syncs. The copy
is made after every good backup to a disk, before the disk is ejected, and
holds only encrypted files: without encryption there is no copy.

```
usb-backup-cli config set copyPath "D:\USB Backup copy"   # off: config set copyPath ""
usb-backup-cli config set copyKeep 50                      # folders kept, of all disks
usb-backup-cli status                                      # also shows the copy
```

The folder must be empty, or a copy made earlier; a network path, a folder in
or around a source folder, and a folder on a backup disk are refused. A
problem with the copy (folder missing, not enough space) never makes the
backup fail: you get a warning (exit code 1) and the next backup tries again.

### Updates

Once a day the program asks its release page on GitHub whether there is a
newer version; it sends nothing but that request (no settings, no personal
data), and this is the only time it uses the network. When there is one, a
strip at the bottom of the window offers **Install**, **Later**, **Skip this
version** and **What's new**. *Install* downloads the Windows setup, checks
the owner's Ed25519 signature on `SHA256SUMS` and the checksum of the setup,
and starts it; Windows then asks for an administrator, the window closes and
the setup keeps settings, disks and keys. Nothing is ever installed when a
check fails. On Linux and Windows on ARM the strip only points to the release
page.

The operator switches the check off, or follows another repository, under
**Updates** in the settings or with `config set updateCheck false`. On the
command line: `usb-backup-cli update check`, `update download` (Windows) and
`update verify SHA256SUMS SHA256SUMS.ed25519`. Offline, or when GitHub limits
requests, the program stays quiet and only writes a line in the log.

What exactly happens:

- The automatic check runs at most once every 24 hours, and not while a
  backup runs; `update check` by hand always asks. The request goes to
  `api.github.com/repos/<owner>/<repo>/releases/latest` over https with
  `User-Agent: usb-backup/<version>`; that version number is the only thing
  it tells GitHub. Pre-releases are not offered, and a development build
  (`dev`, `-dirty`) is never offered an update.
- The result is remembered in `usb-backup.update.json` next to the log. The
  file is not signed and is treated as untrusted: a damaged one is ignored.
- *Install* first fetches `SHA256SUMS` and `SHA256SUMS.ed25519` (small),
  checks the signature against the keys built into the program, and only
  then downloads `USB-Backup-Setup.exe` to `%LOCALAPPDATA%\USB
  Backup\updates\`, as a `.part` file, at most 200 MiB and exactly the
  announced size. The checksum is compared before the file gets its name,
  and once more on the open file just before it is started, so it cannot
  be swapped in between.
- The setup asks for an administrator itself (UAC) and keeps settings,
  disks and keys. Every user may start an update; only the operator can
  switch the check off or change the repository, because those are signed
  settings. The window does not restart on its own afterwards; the last
  page of the setup offers that.
- There is no setup for Windows on ARM, and on Linux the package manager
  installs; there the program only names the version and the release page.

## 4. Restore files

### With the window

Gear → log in → **Browse and restore**. Double-click a backup on the left;
the folder tree below it shows the source and its folders, the list on the
right the chosen folder, with the path as crumbs above it (**Search** finds
names in the whole backup). Choose after **Restore** how much you want: **What is
ticked** (or selected with Ctrl/Shift-click), **The open folder, with
everything in it**, or **The whole backup of this source**. Then choose where
it goes:

- **Restore to a folder…**: a folder you choose; *Cancel* restores nothing.
- **Restore to original place**: existing files are **never** overwritten;
  a restored copy of an existing file is called
  `name (restored 2026-11-22).ext`.

A window shows the progress; *Cancel* stops, and what was restored until then
is complete. To test your backup, restore the whole backup to an empty folder
now and then: the program checks every file and says what it could not
restore.

### With the command line

```
# What is on the disk?
usb-backup-cli list
# Files of one source in one week (asks the vault password)
usb-backup-cli list --week 2026-47 --tag Data --path Documents
usb-backup-cli list --week 2026-47 --tag Data --search invoice

# Restore one file, a folder, or everything of a source
usb-backup-cli restore --week 2026-47 --tag Data --file "Documents/invoice.pdf" --to ~/Restored
usb-backup-cli restore --week 2026-47 --tag Data --file Documents --original
usb-backup-cli restore --tag Data --to /tmp/everything          # newest week
```

Every restored file is checked against its SHA-256 before it gets its name.

Without the disk, from the copy in a local folder (see *A copy in a local
folder*): add `--from-copy` to `list`, `restore` and `verify`.

```
usb-backup-cli list --from-copy
usb-backup-cli restore --from-copy --week 2026-47 --tag Data --file "Documents/invoice.pdf" --to ~/Restored
usb-backup-cli verify --from-copy --all
```

With OneDrive "files on demand", a folder that is only online is downloaded
first, so this can take a while.

## 5. Emergency restore with the break-glass key

Use this when the vault password is lost, the computer is gone, or to test
the key once a year.

On any computer with `usb-backup-cli`:

```
# Test: decrypt and check everything with the break-glass key
usb-backup-cli verify --all --identity /path/to/breakglass.txt
# Restore
usb-backup-cli restore --week 2026-47 --tag Data --to ./Restored --identity /path/to/breakglass.txt
```

Without this program at all, with only the standard
[age](https://age-encryption.org) tool (version 1.3 or newer, post-quantum
support):

```
age -d -i breakglass.txt X:\Backup\2026\47\Data.zip.age > Data.zip     # then unzip normally
age -d -i recovery.vault Data.zip.age > Data.zip                         # the vault works too (asks its password)
```

`status` warns as long as the break-glass key has never been tested.

**Lost the vault password?** With the break-glass key you can still read
everything. To continue making backups, set up new keys (`keys init
--force` on a fresh vault path), print the new break-glass key, and register
the disks again (`enroll ... --force`). Old backups stay readable with the
old break-glass key.

### Changing or replacing keys

```
usb-backup-cli keys passwd                 # new vault password; backups unchanged
usb-backup-cli keys rotate                 # new key (e.g. after a leaked password); new backups use it at once
usb-backup-cli keys rewrap                 # per disk: re-wrap the old backups for the new key
usb-backup-cli keys rewrap --from-copy     # the same for the copy in a local folder (copyPath)
usb-backup-cli keys status                 # keys and the disks that still need re-wrapping
```

`keys rotate --full` also re-encrypts with new file keys (slower), for the
case that someone may have copied a backup with the old key.

With a copy folder, `copy` is on the list of what still needs re-wrapping
too; the old key can only be deleted when the disks and the copy are done.
Folders that are still on a disk are also copied again after that disk was
re-wrapped.

## 6. Settings

`usb-backup-cli config show` lists all settings; change one with
`usb-backup-cli config set <key> <value>` (asks the vault password: settings
are signed by the operator, so a normal user cannot change them, and a
manual edit makes every run stop with exit code 7).

| Key | Default | Meaning |
| --- | --- | --- |
| `sources` | `C:\Data` on Windows | Folders with a tag; use `config add-source` / `remove-source` |
| `exclude` | `*.tmp`, `~$*`, `Thumbs.db`, `desktop.ini` | Skipped for every source (`*.tmp` matches a name, `logs/*.log` a path) |
| `keepPerDisk` | `25` | Backups kept per disk; `0` = never delete |
| `keepMinDays` | `0` | Never delete folders younger than this |
| `copyPath` | empty (off) | Local folder for a copy of all encrypted backups, for example on a second disk or in a folder that OneDrive syncs; not a network path, not in or around a source folder |
| `copyKeep` | `50` | Backups kept in the copy, of all disks together; `0` = never delete |
| `copyKeepMinDays` | `0` | Never delete folders in the copy younger than this |
| `freeSpaceAction` | `stop` | Too little space: `stop`, or `deleteOldest` (only if that frees enough; the newest older backup always stays) |
| `schedule` | `isoWeek` | A backup per `isoWeek`, `day` or `month`, or at every `insert` of a disk; changing it also changes a `folderPattern` that does not fit |
| `folderPattern` | `{year}\{week}` | Folder layout. Default for `day`: `{year}\{month}-{day}`, `month`: `{year}-{month}`, `insert`: `{year}\{month}-{day}_{hour}{minute}` |
| `rotation` | `inTurn` | `inTurn`: the disk that was used longest ago; `any`: every disk is fine |
| `minIntervalHours` | `20` | Within the same folder, back up again only after this |
| `duplicateGuardMinutes` | `10` | Ignore a second trigger within this time |
| `compressionLevel` | `6` | Deflate 1–9; `0` stores everything |
| `storeExtensions` | jpg, png, mp4, mov, zip, 7z, rar, docx, xlsx, pptx | Stored without compression |
| `lockedFiles` | `skip` | Files in use: `skip` (warning) or `fail` |
| `encryption` | `auto` | `auto` (encrypt once keys exist), `age` (required), `none` |
| `requireHardwareSerial` | `false` | Refuse disks without a hardware serial number |
| `waitSeconds` | `30` | How long the trigger waits for the disk |
| `trayIcon` | `false` | Windows: keep running next to the clock when the window is closed |
| `updateCheck` | `true` | Ask the release page once a day whether there is a newer version (see *Updates* in section 3) |
| `updateRepo` | this repository | `https://github.com/<owner>/<repo>` whose releases are followed |
| `ejectAfter` | `true` | Eject the disk after a good backup, so it can be unplugged. |
| `language` | `en` | `en` or `nl` |
| `logMaxSizeMB`, `logKeep`, `logLevel` | `1`, `5`, `info` | Log rotation and detail |

## 7. Command reference and exit codes

```
usb-backup-cli help                 # all commands
usb-backup-cli help run             # flags of one command
```

| Command | Purpose |
| --- | --- |
| `run` | Back up (`--target`, `--any-disk`, `--tag`, `--force`, `--wait`, `--dry-run`, `--quiet-skip`, `--json`) |
| `verify` | Check backups (`--week`, `--tag`, `--all`, `--from-copy`, `--identity` or `--password-stdin`) |
| `list`, `restore` | Browse and restore, also from the copy with `--from-copy` (see section 4) |
| `status`, `disks`, `eject` | Disks |
| `enroll`, `forget` | Register or remove a disk |
| `keys init/passwd/rotate/rewrap/status` | Keys |
| `config show/set/add-source/remove-source/import/export` | Settings |
| `install`, `uninstall` | Start a backup when a disk is plugged in (`install --check` shows it); `--trigger login` starts the window at login (Windows) |
| `update check/download/verify/skip` | Newer version on the release page (`--auto`: at most once a day), the Windows setup verified and downloaded, a downloaded `SHA256SUMS` checked, a version skipped |
| `version` | Version |

Passwords are never accepted as arguments or environment variables: give
`--password-stdin` (one line on stdin) or type it at the prompt.

| Exit code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Success with warnings (skipped files, disk health Warning) |
| 2 | No backup disk connected |
| 3 | Wrong disk for this period |
| 4 | Skipped: a backup was made recently |
| 5 | Another backup is running |
| 6 | Unknown disk (ID file, signature or serial numbers do not match) |
| 7 | Settings or registrations changed without the operator |
| 10 | Disk check failed (space, file system, not writable, keys missing) |
| 11 | Read or write error |
| 12 | Verification failed |
| 13 | Decryption or re-wrap failed (wrong key or password, damaged file) |
| 64 | Wrong usage |

For automatic runs, 2 to 4 are normal (the disk is simply not there);
`--quiet-skip` makes them silent.

## 8. Files and folders

On the USB disk:

```
Backup\
├─ disk-id.json           signed ID of this disk (no secrets)
├─ last-backup.txt
├─ keys.json              folder patterns and key fingerprints per folder
└─ 2026\47\
   ├─ Data.zip.age        one archive per source (encrypted zip)
   ├─ Data.zip.age.sha256
   ├─ Data.index.age      encrypted index for browsing
   └─ report.txt          summary (no file names when encrypted)
```

On the computer: `C:\ProgramData\USB Backup\` or `/etc/usb-backup/`
(`~/.config/usb-backup/` without root) holds `usb-backup.json` (settings),
`usb-backup.disks.json` (registrations), both with `.sig` signatures,
`usb-backup.recipients` (public keys), `usb-backup.signing.pub` and the log
(`logs\` on Windows), with `usb-backup.update.json`, the result of the last
update check, next to the log. The vault `recovery.vault` is per user in
`%APPDATA%\USB Backup\` or `~/.config/usb-backup/`. Downloaded setups go to
`%LOCALAPPDATA%\USB Backup\updates\` as `USB-Backup-Setup-<version>.exe`;
the next download removes the setups of other versions and a stale `.part`.

## 9. Building and testing

Go 1.26.12 or newer (older versions have holes in `os.Root`, which keeps
restores and deletions inside their folder), no cgo, no Docker:

```
make test test-integration test-e2e    # tests (fake disks and a fake clock)
make lint security                     # golangci-lint, govulncheck, gosec, race, fuzz
make build-windows build-linux         # dist/
make setup-windows packages-linux      # installers (needs makensis and nfpm)
```

### Releasing

Changes are listed in [`CHANGELOG.md`](CHANGELOG.md). To publish version
1.2.3:

1. In `CHANGELOG.md`, rename `## Unreleased` to `## 1.2.3` and add a new empty
   `## Unreleased` above it.
2. `make release-check TAG=v1.2.3` checks the tag, shows the release notes and
   checks the GoReleaser configuration.
3. Commit and push `main`. That is all: once **ci** has passed, a version in
   `CHANGELOG.md` that has no tag and no release yet is released on its own.
   Nothing is released when ci fails. What is under *Unreleased*
   is work in progress and is never released.

To start it by hand, for example after a failure (ci then runs first): **Actions → release → Run
workflow**, branch `main`, and fill in the tag `v1.2.3`. Pushing a tag also
works: `git tag -a v1.2.3 -m v1.2.3 && git push origin v1.2.3`.

The workflow (`.github/workflows/release.yml`) refuses a tag that is not the
newest version in `CHANGELOG.md`, or while changes are left under
*Unreleased*. When ci has passed on Linux and Windows it makes the tag, and then
publishes a GitHub release with the Windows setup (`USB-Backup-Setup.exe`),
`.deb`, `.rpm` and `.tar.gz` for Linux (amd64 and arm64), `.zip` files for
Windows, and `SHA256SUMS` signed twice: keyless with cosign, and with the
owner's release key as `SHA256SUMS.ed25519` (see below). The changelog
section becomes the release notes. When publishing fails, the tag it made is removed again. A
tag such as `v1.2.3-rc1` is published as a pre-release
with the `Unreleased` notes. Windows files are code-signed when the secrets
`WINDOWS_CERT_PFX_BASE64` and `WINDOWS_CERT_PASSWORD` are set.

**Release key.** The program checks `SHA256SUMS.ed25519` with the public
keys in `internal/update/pubkeys.go` before it installs an update, so a
release needs the owner's key. Once, on a trusted computer:

1. `go run ./scripts/genreleasekey -out ~/usb-backup-release.seed` writes the
   secret seed (hex, mode 0600; run it on Linux or macOS, where that mode
   means something) and prints the public key. Keep the seed in a password
   manager and delete the file afterwards; it is never printed again.
2. Put the public key in `internal/update/pubkeys.go` and commit.
3. On GitHub: *Settings → Secrets and variables → Actions → New repository
   secret*, name `RELEASE_SIGNING_SEED`, value the hex line. The workflow
   passes it only as an environment variable to `scripts/signrelease`, and
   checks first that its public key is in `pubkeys.go`; the release fails
   when the secret is missing or belongs to another key. The signature also
   names the release (GoReleaser passes the tag), so the files of an old
   release cannot be re-published as a new one.
4. To rotate: add the new key to the list first, release, and remove the old
   key only when no supported version needs it any more.

To check a download by hand: `usb-backup-cli update verify SHA256SUMS
SHA256SUMS.ed25519 v1.2.3` (the tag of the release the files came from; it
is refused when the signature is for another release), then `sha256sum -c
SHA256SUMS` (or `certutil -hashfile` on Windows).

### How it is built

A few rules hold the project together; the design (`docs/DESIGN.md`) spells
them out.

- **The command line does all the work.** The window starts
  `usb-backup-cli` as a child process with `--json-stream` and only shows
  what comes back. Everything the window can do, the command line can do
  too, and the window checks at start-up that both have the same version.
  Network access, checking and installing updates included, lives in the
  command line (`internal/update`, the `update` command).
- **Settings are signed by the operator** (Ed25519, `internal/sign`), so a
  new setting is automatically one that only the administrator can change.
  Everything that comes from a USB disk, the network or an unsigned state
  file is untrusted: sizes are bounded, signatures are checked before data
  is used, files are written as `.part`, verified and then renamed.
- **Few dependencies, no cgo**: the standard library, `filippo.io/age` and
  windigo for the window. That is why the program checks the release with a
  second, plain Ed25519 signature (`SHA256SUMS.ed25519`) instead of the
  cosign signature, which would need the Sigstore libraries; the public keys
  are built in and the same primitive already signs settings and disk
  registrations.
- **The window is a plain Win32 window**, drawn with GDI through windigo: no
  WebView2 or other HTML layer, no custom title bar, no other GUI library,
  no animation besides the busy indicator. It follows the light or dark
  theme and the accent colour of Windows, uses the system fonts on a fixed
  type scale and an 8 px grid, scales with the DPI of the screen, and uses
  only system colours in a contrast theme. Rounded corners and the dark
  title bar come from DWM and exist on Windows 11 only; on Windows 10 the
  window is flat. The settings are one window with navigation on the left;
  only questions (password, folder, confirmation) are still dialogs.
- **Everything that calculates is pure Go, tested on Linux**: themes,
  layout as a function of width, height and DPI, icons (golden PNGs),
  the state machines of the status screen, the toasts and the setup wizard.
  The windows themselves are only compiled on Linux; a test build (tag
  `fakes`) with `USB_BACKUP_SCREENSHOTS` plays every screen with a stand-in
  for the command line and makes the pictures of the manual, which the CI
  does on Windows (`make screenshots`). A test keeps that list of screens
  equal to the pictures in `docs/manual/manual.md`.
- **Fakes only in test builds**: fake disks, a fake clock and a fake release
  server (`USB_BACKUP_FAKE_*`) exist only with the build tag `fakes`, never
  in a release.

Design and build plan (in Dutch): `docs/DESIGN.md`, `docs/tasks.md`.
Security reviews: `docs/security-review.md`. Checks that need real hardware
or Windows: `docs/handmatige-tests.md`.

## 10. License

Copyright (C) 2026 Maurice Snoeren

USB Backup is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later
version (SPDX: `GPL-3.0-or-later`).

USB Backup is distributed in the hope that it will be useful, but WITHOUT ANY
WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
PARTICULAR PURPOSE. See the GNU General Public License in [`LICENSE`](LICENSE)
for more details.

Every source file starts with this notice. `usb-backup-cli version` and
*Help → About* in the window show it too. The dependencies keep their own
licenses, all compatible with the GPL: Go itself, `filippo.io/age`, `filippo.io/hpke`,
`golang.org/x/crypto` and `golang.org/x/sys` (BSD-3-Clause) and windigo
(MIT). Their notices are in `THIRD-PARTY-NOTICES.txt` (`make notices`
regenerates it) and ship with every package.
