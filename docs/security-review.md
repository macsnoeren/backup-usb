# Security review notes

Short notes per task (or phase) for work that touches secrets, crypto,
paths or deletion. Each entry: what was reviewed, what was found, what was
fixed.

## Phase 2 – zip and verification (T2.1–T2.6)

Reviewed by a separate review agent over `git diff fc16e2c..87320db`
(archive, verify, fsx, app), plus `make security`.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | `.part` files were created with `O_CREATE|O_TRUNC` on a plain path: a symlink planted on the disk (`Backup/2026/47/Data.zip.part -> ~/.bashrc`) made the tool overwrite a file on the computer; a symlinked folder on the disk redirected the zip. | high | All disk writes now go through an `os.Root` on the backup folder (`fsx.OpenDiskRoot` refuses a backup folder that is a link), and files are created with `O_EXCL` after removing an old one (`fsx.CreateExclusive`). Test `TestDiskRootBlocksSymlinks`. |
| 2 | An unreadable sub folder vanished from the backup without a warning (`lockedFiles: skip`). | medium | `ReadDir`/`Lstat` errors are now recorded in `Skipped` (and fail with `lockedFiles: fail`); entries read before the error are kept. Test `TestUnreadableFolderIsReported`. |
| 3 | Names the restore refuses (control characters) were backed up without a warning; `:` was refused on Linux. | medium | `SafeRelOS` is platform aware; names that cannot be restored on this system are skipped and reported, names Windows cannot restore get a warning. |
| 4 | A new zip could end up next to the previous run's `.sha256`. | medium/low | The old `.sha256` is removed before the zip is renamed. |
| 5 | `SafeRel` accepted `COM¹`, trailing dots/spaces, `<>"|?*`, invalid UTF-8 and bidi controls. | low | Rejected (Windows-specific rules only for Windows). |
| 6 | A file swapped between listing and opening (for a link to `/dev/zero` or a FIFO) was read. | low | The open handle must be a regular file and `os.SameFile` as listed. |
| 7 | Files changing while being read went unnoticed. | low | Size and modification time are compared before and after; a warning is recorded. |
| 8 | `FollowSymlinks` does not follow links to folders. | low | Documented (prevents loops). |
| 9 | Crafted zip on the disk: no cap on total declared size when verifying without the writer's entries. | low | Accepted: reads are bounded per entry, `archive/zip` bounds memory by the file size, and the check can be cancelled. |
| 10 | Read-back can come from the page cache. | medium | Known open question in the design; listed under "Open punten". |

Found during the tasks themselves (before the review): damage to local
headers, data descriptors and the central directory was not detected by
`archive/zip`; now caught (test flips every byte). `CleanupParts` was
race-prone with symlinks; now root-scoped.

## Phases 3 and 4 – run, vault, keys, encryption, verify (T3.1–T4.8)

Reviewed by a separate review agent over `git diff 053536f..3110ad3`, with
exploit tests via `go test -overlay`, plus `make security`.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The write test (`CheckWritable`) and `CleanupParts` used plain paths: a planted `Backup/.usb-backup-write-test` symlink made `run` overwrite a file on the computer. | high | Both now work on the `os.Root` of the backup folder; the test file is created exclusively. Test with a planted link. |
| 2 | `freeSpaceAction: deleteOldest` could delete every old backup and still fail, and then claimed nothing was deleted. | medium-high | It now checks first that free space plus all deletable folders covers the need (else deletes nothing), always keeps the newest older backup, and reports how many folders were deleted. Tests for the hopeless case. |
| 3 | `disk-id.json` (on any stick) and the state files were opened through symlinks and FIFOs: a FIFO hung every run; a link read a file of the computer. | medium | `fsx.OpenRegular`: only regular files, opened with `O_NONBLOCK`, re-checked on the handle. Used for every read from a disk. Tests with a FIFO and a link. |
| 4 | Unwiped copies of `--identity` key files (`io.ReadAll`, `bufio.Scanner`). | low-medium | Read straight into a `secmem` buffer; lines split in place. |
| 5 | The break-glass file was synced after the vault and recipients were written. | low | Synced inside `KeysInit` before anything else is saved. |
| 6 | "Break-glass tested" was recorded even when nothing was decrypted. | low | Recorded only after at least one encrypted archive was unpacked with it. |
| 7 | Folders dated in the future (planted or wrong clock) counted toward `keepPerDisk` and became the default for verify. | low | `rotate.NotFuture` excludes them from rotation, space freeing and the default "newest" choice. |
| 8 | Plaintext archive of an earlier run in the same period stays when encryption is switched on; per-page `munlock`; 1 MiB vault lock. | low | Warning in the report; vault buffer sized to the file. Page-sharing of `munlock` is accepted (best effort, documented). |

Clean according to the review: secrets only cross into strings at the age
API boundary; no secrets in logs, errors or JSON; encryption fails closed;
rotation is root-scoped and pattern-strict; the stream verifier cannot
deadlock or panic; disk recognition requires registry, ID file and volume to
agree.

## Phases 5 and 6 – index, list, restore, signatures, enroll (T5.1–T6.5)

Reviewed by a separate review agent over `git diff 01e9841..ec46241`, with an
exploit test via `go test -overlay`.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | For an encrypted archive, a missing `<tag>.index.age` fell back to a plaintext `<tag>.index.gz`, which anyone could plant: chosen file names in `list`, and known-content or link entries that passed restore. | high | `ReadIndex` only accepts the index type that matches the archive's encryption; otherwise restore falls back to the zip itself. Test with a planted index. |
| 2 | The symlink check was lexical only: earlier restored links could make `a/l/..` point outside the destination. | medium | Links with an absolute target or any `..` component are not restored. Test with `../notes`. |
| 3 | Anyone with the public keys (world-readable) can build an encrypted backup that verifies and restores. | medium (design) | Inherent to age (confidentiality, not authenticity) and to unattended backups. Documented under "Open punten"; restore never overwrites, so planted content cannot replace existing files. |
| 4 | `usb-backup.recipients` was unsigned, and with `encryption: auto` its removal silently switched to unencrypted backups. | medium | Signed with purpose `recipients` by `keys init`; once a signing key exists, `auto` requires encryption: removed → exit 10, changed → exit 7. Test. |
| 5 | Index up to 1 GiB decompressed could exhaust memory. | low | Limit 128 MiB. Restore size per file is bounded by the size in the index and the temporary file is removed when the hash fails. |
| 6 | Race between the existence check and the rename could overwrite a file created in between. | low | Hard link (fails if the name exists) and remove, falling back to check-and-rename only where hard links are not supported. |
| 7 | Restored modes allowed group/world write. | low | Masked with `&^ 0o022`. |
| 8 | `enroll` wrote the ID file before the registry; a refused chmod on FAT stopped it. | low | Registry first; read-only/hidden is best effort. |
| 9 | Replay of an old signed list, deleted `signing.pub`, terminal escapes in fallback names, vault check via stored metadata. | low/info | Replay and deletion need admin rights (documented boundary). Fallback names now pass `SafeRelOS`; the vault's public key is derived from its seed. |

Clean according to the review: path checks, hash check before naming,
offset bounds, canonical JSON (duplicates, escapes, numbers), purpose
separation, signature-before-data, ID file copy detection, operator key
required for enroll/forget/config set, key wiping.

## Phases 7–11 – platform code, scheduling, key rotation, JSON stream, GUI (T7.1–T11.11)

Reviewed by a separate review agent over `git diff 34d5123..46c5e2f`, with
exploit tests via `go test -overlay`.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | `keys rewrap` opened the vault before taking the lock and saved its copy afterwards: a `keys rotate` (or `keys passwd`) in between was overwritten, losing the new private key. | medium | `keys rotate`, `keys rewrap` and `keys passwd` take the single-instance lock first and only then open the vault; the recipients file is written under the same lock. |
| 2 | Rewrap copied a bit-rotted payload and wrote a fresh `.sha256`, hiding the damage. | medium | Archives are only re-wrapped when the original matches its `.sha256` (hashed while copying); indexes are decrypted completely first; otherwise the file is left alone with exit 12. Test. |
| 3 | `/run/lock` is world-writable: any user could hold root's lock, or plant a FIFO that hung it. | medium-low | Root locks in `/run/usb-backup/` (root only), other users in their own runtime folder; opened with `O_NONBLOCK|O_NOFOLLOW` and must be a regular file of the process user. Tests with a FIFO and a symlink. On Windows another session can still create `Global\UsbBackup` first (accepted). |
| 4 | Root mounted any file system type the stick claimed, and mounts were never undone. | low-medium | Only an allowlist (vfat, exfat, ntfs, ntfs3, ext2/3/4, btrfs, xfs) is mounted, always with `-t`; every mount is undone at the end of the command, an unrecognised volume at once. Test. |
| 5 | The age header parser read whole lines before checking the size (1 GiB allocation). | low | `ReadSlice` on a 64 KiB buffer. Test with an 8 MiB line. |
| 6 | The mount point was parsed from `udisksctl` text (`BACKUP.` → `BACKUP`). | low | Taken from the kernel (`lsblk` + `mountinfo`) after mounting. |
| 7 | A misplaced `//nolint` comment swallowed PowerShell arguments. | low | Argument list fixed. |
| 8 | Newlines in `install --config` could add directives to a root unit; root units could start a program writable by others. | low | Control characters refused; as root, the program and `--config` folder (and their parents) must belong to root and not be writable by others. Test. |
| 9 | One click within 5 s after the GUI timeout revived the session; the password field became a Go string. | low | `Session.Password` ends an expired session itself; the password field is read with `GetWindowTextW` into a buffer that is wiped. |
| 10 | `eject` took no lock and could dismount a disk mid-job. | low | `eject` takes the lock. |

Clean according to the review: external programs (full paths, no shell,
argument lists, `--` before devices), disk-controlled text in udev rules and
Task XML, `nosuid,nodev,noexec` root mounts, header MAC and rewrap checks,
pending-disk bookkeeping, password handling over stdin, error handling.

## Fuzz finding – age header parser (found during the release work)

`make security` (FuzzParseHeader) found that `crypt.ParseHeader` accepted CR
and LF characters inside base64 stanza bodies and the MAC: `encoding/base64`
skips them, even in strict mode. age itself refuses them, so two different
byte strings parsed to the same header. Impact was small: rewrap hands the
re-encoded (canonical) header to `age.DecryptHeader` and the MAC still needs
the file key, so nothing could be forged, but a non-canonical header on a
crafted disk was silently normalised instead of refused.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | CR/LF accepted in base64 of the age header (malleability). | low | `decodeB64` refuses CR and LF before decoding, as age does. Tests for a body line and the MAC line; the fuzz input is kept in `internal/crypt/testdata/fuzz` as a regression case. |

## First-time setup in the window (T11.8, found by the user)

Self-review of the diff (no separate agent).

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The gear always asked the vault password, also without a vault: the first-time setup was unreachable. | functional | `keys check` (no password, public information only); setup only when no key file exists at all. Unreadable paths count as existing. Tests. |
| 2 | The window deleted an existing file chosen for the break-glass key, before `keys init` could refuse: possibly the only copy of the current key. | high (data loss) | Never deleted; an existing file is refused. Test. |
| 3 | `keys init` saved the vault before it found out that the settings folder was not writable. | medium | Writability is checked first; a failed run removes only the files it created. Tests. |
| 4 | After a password change the new session was not wiped when the settings closed. | low | The current session is ended. |

The window also read JSON answers from `output` while the CLI puts them in
`report`, so settings, language, timeout and the rewrap result were ignored
(the fake CLI in the tests had the wrong format). Fixed with `Event.Text`;
`TestRealCLI` now drives the real CLI.

Skipping the password gives no extra rights: a user who may not write the
settings folder is refused by the CLI, and existing keys are never replaced.

## Ejecting after a backup (self-review)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The disk was ejected while `Backup` was still open, so it always failed, and the report still said that the disk could be removed. | medium (risk of data loss) | Ejected after the disk folder is closed; on failure the message changes. Test that looks at the open files. |
| 2 | Removing the wrong device (a controller or hub) would be possible when asking the parent of a disk. | checked | Only the parent of the disk with the volume's own device number, and only if its ID is a USB device. Test. |

New libraries `setupapi.dll` and `cfgmgr32.dll` are loaded by full path. No
external programs, no disk-controlled text.

## T13: disks in turn, frequency (self-review)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | Rotation now covers the folders of every schedule used on a disk. With `{year}\{week}` and `{year}\{month}\{day}`, deleting "week 11" would delete all days of November. | high (data loss) | A folder that matches two schedules or contains another period folder is never deleted; a pattern that clashes with an older one on the disk is refused before anything is written. The default patterns cannot clash. Tests. |
| 2 | Backups made before a change of `schedule` were invisible to `list`, `restore` and the re-wrapping of keys, so an old key could be dropped while old backups still needed it. | high | All patterns recorded on the disk are used. Tests. |
| 3 | The time of a backup comes from the disk and now orders the rotation. | checked | Only used within the period of the folder itself. Test. |
| 4 | `usb-backup.turns.json` is not signed and can be written by users. | low | It only orders registered (signed) disks. Size limit, strict parsing, opened below the log folder without following links out of it; damaged means every disk is accepted; numbers cannot overflow. Tests. |
| 5 | `keys.json` on a disk could list very many patterns, each one a walk through the folders. | low | At most 64 are used. |

No secrets, new dependencies or external programs.

## Release workflow (self-review)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The release was built with the Go version in `go.mod` (1.26.0), with known ways out of `os.Root`, also when following junctions on Windows. govulncheck stopped it. | high | The newest Go, as in CI; `go.mod` asks for 1.26.9 at least. |
| 2 | The tag is typed by a person and used in shell scripts and as a Git ref. | checked | Only an environment variable, quoted; checked against a strict pattern first (no spaces, newlines, options or patterns). Tests. Only on the default branch; an existing tag on another commit is never moved. |
| 3 | A release starts on its own after ci (`workflow_run`, which has more rights than a pull request). | checked | Only when ci passed for a push to main of this repository, not for a pull request (a fork can have a branch called main), and on the commit that ci tested. Only the newest version in `CHANGELOG.md`, without a tag and a release; whoever may push to main could already push a tag. The decision is in `scripts/plan-release.sh`, with tests; the version is checked before it becomes a workflow output. |
| 4 | The workflow can change the text of a release. | checked | Only an empty one, in a job of its own that runs nothing from the repository. |
| 5 | The workflow may push tags. | checked | Only the release job has write access, after the tests. It removes only a tag that it made itself in the same run, and only without a release. |

## Windows tests (self-review)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | `secmem.Buffer.Wipe` after `Truncate` unlocked only what was left; with nothing left it indexed an empty slice and crashed on Windows (an empty password). The memory itself was wiped. | medium | Unlocks the whole buffer; `lock` and `unlock` accept an empty slice. Test. |
| 2 | Re-wrapping replaced a file that was still open, which Windows refuses on FAT and exFAT: the disk kept the old key. | medium | Closed before the rename. Test that looks at the open files. |

## T14: next to the clock (reviewed twice by an agent that did not write the code)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | *Exit* looked at the text on the screen, which a dry run could replace during a backup: the backup could be cancelled. | high | Only when no run is going on; a dry run never replaces the messages of a backup. |
| 2 | With another backup or restore running, two new disks started programs one after the other without a pause. | high (load) | Another try after a minute, one timer. Test. |
| 3 | A program that starts at login for every user could be in a folder where a user can replace it. | medium | Only in Program Files, read from a key that only administrators can change. Tests. |
| 4 | Task Scheduler ended a window that stays, with a backup in it, after 12 hours. | medium | No limit with `trayIcon`. The settings ask before the task is made again, because it then belongs to the current user. Test. |
| 5 | A disk was missed when another program was busy, or when it was pulled out while the disks were read; a run could take another disk than the one plugged in. | medium | Retry; old answers are not used; a disk that is due is named, and only then, so the turn is never bypassed. Tests. |
| 6 | Coming forward with the focus: a key meant for another program could press *Cancel*. | medium | Shown without the focus. |
| 7 | The command line in `HKLM\...\Run`. | checked | Program always quoted; quotes, control characters and long values refused; `advapi32.dll` with its full path. Tests. |
| 8 | Messages from other programs of the same user. | checked | They only open the window or its menu, or make it look at the disks. The size of a device event is checked. |
| 9 | Changed settings while the window is hidden. | checked | The window comes forward, also at login. |
| 10 | Exit with a vault password in memory. | checked | Not while a dialog or the settings are open. |

The window and the icon were only compiled, not run on Windows; see `handmatige-tests.md`. No new module (`Shell_NotifyIcon` is in windigo).

## T15.2 and T15.3: the copy in a local folder (reviewed by an agent that did not write the code)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The copy is flat: a disk (or a disk an attacker wrote to) could replace and clean up folders in the copy that came from another disk, and a replacement went file by file, so a failure halfway removed a good copy. | medium | Only a folder that came from the same disk is replaced, and only by a backup that is not older. All files of a folder are written and checked as `.part` first; only then they get their names. Tests. |
| 2 | Cancelling the first copy left an empty period folder without `keys.json`: every later run refused the folder as someone else's. | medium (fails safe) | A new copy folder gets its `keys.json` before anything else. Test. |
| 3 | `report.txt` of an older folder can be the unredacted report of a run without encryption (file names) and would go to the synced folder. | low | Only the report of this run, which is redacted, is copied. Test. |
| 4 | Cleaning up `.part` files walked the whole copy folder and removed any `*.txt.part` and the like, also files of other programs. | low | Only `keys.json.part` and parts of copied names in folders of `keys.json` or of the plan. Test. |
| 5 | `keys.json` of the copy was renamed once; OneDrive can lock it. | low | Written with the same retries as the other files. |
| 6 | Place checks: a disk mounted inside the copy folder; the network check on a folder that does not exist yet; `\\?\C:\` taken for a network path on Windows. | low | Checked both ways round; the network check looks at the nearest folder that exists; a long local path is local. Mapped network drives (Windows) and NFS, SMB and similar (Linux) count as network. Junctions are not resolved (the operator chooses the path; no rights are gained). |
| 7 | An `archiveName` with a prefix was never copied, without a warning. | low | Every name that `archiveName` allows. Test. |
| 8 | Unencrypted data in the copy, paths outside it, untrusted files on the disk, verification before the rename, errors on write/Sync/Close/rename, file modes, logs and JSON. | checked | Only `.zip.age`, its `.sha256` and `.index.age`; everything through `os.Root`; only regular files, exact sizes; read back and compared with the SHA-256 and the `.sha256` on the disk; 0600/0700. Fuzz test for `keys.json` of the copy. |

## T15.4: keeping folders in the copy (reviewed by an agent that did not write the code)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The copy recorded no folder patterns, so rotation never found a folder and the copy grew without end (the test wrote `keys.json` by hand). | high (function) | Each copied folder records the pattern that matches it exactly. Test on a copy that only runs made. |
| 2 | `keys.json` of the copy is in a synced folder and can be changed: a pattern of a month around today's day folder made rotation delete the folder of this run; the same trick could delete a folder of the user that looks like a period folder. | medium | The pattern of the signed settings always counts too (a folder around another one is shared and stays); never the current folder or one in or around it, also ignoring case; never a folder around another one of `keys.json`; only the files the copy writes are removed, and a folder with anything else in it stays. Test. |
| 3 | "Only after a good copy" looked at `keys.json`, not at this run. | low | Only when this run copied the current folder, or found it the same. Test. |
| 4 | The save of `keys.json` after a failed removal ignored its error. | low | Joined with the error. |
| 5 | A parent folder swapped for a link between finding and deleting. | low (accepted) | Stays inside the copy folder (`os.Root`); whoever can do that can delete those files anyway. |
| 6 | Deleting outside the copy folder, folders not in `keys.json`, folders dated in the future, `copyKeep` 0, `copyKeepMinDays`, retries, the dry run. | checked | All through `os.Root` with real folders only; future folders ignored; the dry run writes nothing. |

## T15.5: restoring from the copy (self-review)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The disk name of a folder comes from `keys.json` of the copy (untrusted, synced) and was printed by `list` and `restore`: control characters could reach the terminal. | low | Only a valid disk name is shown, otherwise "copy". Test. |
| 2 | Reading the copy: `keys.json` must be the one of a copy; only folders in it that match a pattern; archives, indexes and restored names go through the same code as for a disk (hash files, `SafeRel`, `os.Root`, no overwriting). Nothing is written in the copy. | checked | `make security` OK. |

## T15.6: key changes and the copy (reviewed by an agent that did not write the code)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | Copy re-wrapped first, then a backup to a disk that still had the old key: the copy got the old-key files back, and the old key could then be deleted. | medium | Files for an old key never replace files for the current keys in the copy. Test in that order. |
| 2 | A disk registered as "copy" before that name was refused would be mixed up with the copy folder on the pending list. | medium | A key change with a copy folder is refused until that disk has another name; new disks cannot get the name. Tests. |
| 3 | `keys rewrap --from-copy` writes in the copy folder without the place checks of a copy. | low | The same checks (network, backup disk, source folders, a folder of a copy); refused with exit code 10. Test. |
| 4 | "copy" stays on the pending list for good when copyPath is cleared or the folder is lost. | low (fails safe) | Under "Open punten" in `docs/tasks.md`. |
| 5 | Only the folders in `keys.json` of the copy are re-wrapped. | checked | The same folders that restore and verify read. |
| 6 | The refactor of `RewrapDisk`, paths, crafted files in the copy, secrets, errors. | checked | Behaviour of a disk unchanged; everything through `os.Root`; files that do not open keep "copy" pending; no key material in logs or JSON. |

## T15.7: the window and the copy (self-review)

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The folder from the folder picker goes to `config set copyPath` as one argument of the CLI (no shell); the CLI checks and signs it as for the command line. | checked | — |
| 2 | While the copy is made, the settings and Exit must stay closed, as during a backup (Exit could otherwise stop the run). | medium | "Making the copy" counts as running for the gear, the menu and the icon. Test. |
| 3 | Cancel during the copy: only the copy stops; the disk is still ejected. | checked | Test in the CLI (T15.3). |
| 4 | Restore and verify with *Local copy* add only `--from-copy`; "Update disk now" adds only `--from-copy` and `--remove-old`. No password goes elsewhere than before. | checked | — |

The window was compiled for Windows amd64 and arm64, not run; see `handmatige-tests.md`.

## T16: automatic updates (reviewed by an agent that did not write the code)

Reviewed over `git diff b23aca3..2c3eb79` (T16.0–T16.9: `internal/update`,
the `update` command, the settings, the release scripts, GoReleaser and the
workflow, the banner and the launch of the setup), plus `make security`.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The release signature covered only the bytes of `SHA256SUMS`; nothing signed named the release. Whoever controls the release page (not the key) could re-publish an old, genuinely signed release under a newer tag, and the program would install the old version as "new" (rollback). | medium | The signature now covers a line `version vX.Y.Z` plus the sums, and `Download` requires that version to be the release it fetches from (`ErrWrongVersion`, exit code 12). GoReleaser passes the tag as `RELEASE_TAG`; `update verify` takes the version as an optional argument and always prints the signed one. Tests `TestDownloadRefusesRepublishedRelease`, `TestVerifySums`, `TestSignReleaseNeedsReleaseTag`. |
| 2 | The 15 s client timeout covered the whole body of the setup download, so a slow line could never finish and the `.part` was removed every time. | low | A second client without an overall timeout for the setup, with `ResponseHeaderTimeout` 15 s and a stall watchdog that gives up after 15 s without data. Test `TestDownloadSlowAndStalled` (a 1 s drip passes with a 400 ms limit, a 900 ms silence fails, no `.part`). |
| 3 | An ETag longer than the state file allows made a successful check fail on saving. | low | Such an ETag is forgotten. Test `TestCheckLongETagForgotten`. |
| 4 | A tag, asset name, URL or state value from the network or the state file was repeated whole (up to 1 MiB) in errors and the log. | low | Truncated to 64 bytes (`maxEcho`). Test `TestErrorsAreShort`. |
| 5 | The window opened the setup without `FILE_FLAG_OPEN_REPARSE_POINT`, so a link at the path was followed and only its target was checked, while `ShellExecuteEx` resolves the path again. Needs write access to the user's own `%LOCALAPPDATA%`. | low | Opened with that flag; a link is then "not a regular file" and refused. Manual test (`handmatige-tests.md`, T16.10). |
| 6 | `CanInstall` was checked when Install was clicked, not after the download; a backup started by a disk that came in meanwhile would be interrupted by the setup. | low | Checked again before the setup starts; the banner stays for a later click. Manual test. |
| 7 | HTTP 5xx and an oversized answer gave exit code 12 (verification) instead of 11 (I/O) as the design says. | info | Mapped to 11; `ErrBadRelease` and `ErrBadHost` (a refused answer) stay 12. Test in `TestUpdateCheckErrors`. |
| 8 | `CheckURL` accepted every printable ASCII character in the path, including quotes, and the "What's new" URL goes to `ShellExecute`. Only reachable through GitHub's own `html_url` or a planted state file. | info | Quotes, angle brackets, backslash, caret, backtick, braces and the bar are refused. Test rows in `TestAllowedHost`. |
| 9 | The workflow did not check that the secret seed belongs to a key in `pubkeys.go`; a mismatch would fail closed in every installation while the release succeeded. `genreleasekey`'s mode 0600 means nothing on Windows. | info | `signrelease -pubkey` prints the public key (never the seed) and the workflow greps it in `pubkeys.go`; README says to run `genreleasekey` on Linux or macOS. Test in `TestSignRelease`. |
| 10 | `update.Quiet` was unused. | info | Removed; the CLI answers from memory on every error of an automatic check. |

Checked and found right: https only, fixed hosts, no userinfo or port, redirects re-checked; every size bounded (JSON 1 MiB, sums 64 KiB, signature 1 KiB, setup 200 MiB and exactly the announced size, state 64 KiB); signature before the sums are read, sums before any setup byte, hash and size before `Sync`, `Close` and rename; file names only from a parsed version inside an `os.Root`; cleanup touches only regular files of the pattern; the hash of the setup is computed on the handle that stays open until the process exists, no shell, no arguments; no secret in the state file, log, JSON or screenshots; the seed only from the environment, never echoed; the loopback switch only in a fakes build; banner state only on the window thread.

## T17: the new look of the window (self-review)

Reviewed over the diff of T17.0–T17.14 (`internal/gui`: theme, fonts,
layout, card, buttons, footer cards, progress, toasts, the settings window
with its pages, the General form, Browse and restore, the wizard, the
manifest in `scripts/genicon`), plus `make security`.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | Toasts show only texts from the message table, disk names and counts (`keys.rewrapped`), never CLI output, paths of key files or a password. Errors still go to a dialog with the CLI's message, as before. | checked | — |
| 2 | Password fields in the wizard and in *Change password* are `ES_PASSWORD` edits; the text is taken out with `takeSecret` into `secmem`, compared and wiped; the wizard wipes the password when it is closed before the keys are made and hands it to the session afterwards. The second field is wiped with `defer`. | checked | Test `TestWizard` for the state machine; the Windows part is a manual test (T17.13). |
| 3 | The screenshot mode (build tag `fakes` only) answers from `FakeAnswer` with made-up disks and folders; no real configuration, log or key is read, and the wizard is shown with a forced step and an empty password. `TestScreensMatchManual` keeps the list of pictures equal to the manual. | checked | — |
| 4 | The General form sends every value as one argument of `config set` (no shell); the CLI validates and signs it. Exclusions go through `SourcesWithExclude`, which only changes the `exclude` list of the chosen source and re-encodes the JSON. | checked | Tests `TestSourcesWithExclude`, `TestFieldFor`. |
| 5 | Restore from the tree, the crumbs and the search field passes the paths as arguments of `list`/`restore`; the window never builds a path of its own below the target, the CLI keeps its checks (`..`, absolute paths, symlinks). | checked | Tests in `browse_test.go`; CLI tests unchanged. |
| 6 | Owner-drawn buttons, the painted cards and the toast strip carry the window text of what they show, for screen readers; nothing of it is secret. The settings window still closes itself when the operator session expires (5 s watch). | checked | — |

The window was compiled for Windows amd64 and arm64, not run; the pictures
in `docs/manual/img` are placeholders until `make screenshots` on Windows
replaces them (see `handmatige-tests.md`, T17.14).

## T18.3: restoring a folder or a whole backup (reviewed by an agent that did not write the code)

Scope: the choice of how much to restore, the progress window
(`operator.follow`), byte progress in `app.Restore`, the result text.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | A result line over 64 MiB (very many renamed or skipped files, or a crafted index) stopped the reader; the CLI then waited for ever on its write, and the progress window kept the session open. | medium | The stream report holds at most 1000 names per list and 1 MiB of names, with separate counts; the reader drains the output after a scan error; a command that does not stop within 30 s after Cancel is ended. Tests `TestTrimReport`, `TestStreamTooLong`. |
| 2 | One damaged file ended the restore of a whole backup, so the rest was neither restored nor checked. | medium | Damaged files are listed and the restore goes on, exit code 12 or 13 as before. Write errors and a lost disk still stop it. Test `TestRestoreChecksHash`. |
| 3 | After sleep the operator timeout could close the settings window under a running restore and block the window. | low | The session does not expire while a command runs in the progress window; if that window disappears, the command is cancelled. |
| 4 | Paths from the disk went into the message box as they are: line breaks, bidi characters, any length. | low | `showPath` replaces what is not printable and keeps the last 100 characters. Test `TestRestoredText`. |
| 5 | A file ticked together with its folder was restored twice. | low | `selectEntries` takes every entry once. Test `TestRestoreOverlap`. |
| 6 | The password copy for the child process is wiped on every path and is not in arguments or messages; `os.Root`, no overwriting, the removal of `.part` files and the SHA-256 check are unchanged. | checked | Test `TestJSONStreamCancelRestore`. |

The window was compiled for Windows, not run (see `handmatige-tests.md`, T18.3).

## T18.5: the list of disks follows the USB port (reviewed by an agent that did not write the code)

Scope: `diskList` (first-time setup, step 4, and the Disks page), and which
disk *Register* writes to.

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | Between a swap of disks and the new list, *Register* could register another disk that got the same drive letter; with `--force` that drops the old registration of that disk. Existed before. | medium/low | *Register* reads the disks again and goes on only if the same volume (serial numbers, state) is still there. A moment remains between that look and `enroll`. Test `TestSelectionAfter`. |
| 2 | `enroll` compared its target with drive, device and label, and took the first match: a disk with the label `E:\` could take the place of drive E:. Existed before. | medium/low | A drive or device goes before a label. Test `TestFindVolumeLabelIsNoDrive`. |
| 3 | The look in the background had no time limit; a failing disk left a process behind for every plug. | low | `disksTimeout` (1 minute), and a newer event ends the older look. |
| 4 | One look 2.5 s after the event misses a slow disk. | low | Looks again after 2, 4 and 8 s more; draws only what is new. |
| 5 | A failed look emptied both lists without a message. | low | The disks on screen stay. |
| 6 | The look in the background uses no password and does not extend the operator session; late and stale answers are dropped; the lists are only touched on the window thread; labels are only shown. | checked | — |

The window was compiled for Windows, not run (see `handmatige-tests.md`, T18.5).

## T18.6: age 1.4.0, x/crypto 0.62.0, x/sys 0.51.0 (self-review)

Read: the difference between age 1.3.2 and 1.4.0 in the packages the program
uses (`age.go`, `scrypt.go`, `internal/format`, `internal/stream`).

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| 1 | The file format of hybrid keys and scrypt is unchanged. New: at most 1024 recipients when writing, a `postquantum` label for scrypt, no decrypting in place. | checked | Tests `TestOldBackupsOpen` and `TestOldVaultOpens` with files written by 1.3.2; a whole backup of the old program was verified, restored (vault and break-glass key) and re-wrapped with the new one, and the old program restored a new backup. |
| 2 | 1.4.0 warns about X25519 keys without post-quantum protection. The program makes and accepts only hybrid keys. | checked | `keys init` uses `GenerateHybridIdentity`; test `TestMixedRecipientsRefused`. |
| 3 | govulncheck finds nothing, before and after. | checked | — |
