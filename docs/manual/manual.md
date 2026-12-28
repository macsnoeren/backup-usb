# USB Backup manual

USB Backup makes encrypted, checked backups of your folders to USB disks that
you register once. You plug in a disk, the backup runs, it is checked, and the
window tells you when you can take the disk out. Old backups are only deleted
after a new one was checked.

This manual is for the people who use the program every day and for the
administrator who sets it up (the *operator*). The administrator parts are
marked as such.

## 1. Installing

### Windows

Run `USB-Backup-Setup.exe` and follow the steps. The program goes to
`C:\Program Files\USB Backup`, gets an entry in the start menu, and
`usb-backup-cli` is added to the PATH. At the end the window opens.

To install without questions: `USB-Backup-Setup.exe /S`.

Uninstalling (Settings, Apps) removes the program and its tasks in Task
Scheduler. Settings, registrations and the vault stay unless you tick them.
The backups on the USB disks are never touched.

### Linux

```
sudo apt install ./usb-backup_<version>_amd64.deb     # Debian, Ubuntu
sudo dnf install ./usb-backup-<version>.x86_64.rpm    # Fedora, RHEL
tar xzf usb-backup-<version>-linux-amd64.tar.gz       # other distributions
cd usb-backup-<version>-linux-amd64 && sudo ./install.sh
```

`udisks2` and `smartmontools` are recommended. Nothing runs by itself after
installing: you switch backups on yourself (see the next section). This
manual is in `/usr/share/doc/usb-backup/manual.html`.

## 2. First-time setup

*For the administrator.* You do this once. On Windows the settings are in
`C:\ProgramData\USB Backup`, which only administrators can change, so the
window asks for administrator rights when you open the settings.

### With the window

Click the gear at the top right of the window. On a computer without keys
the first-time setup opens: five steps with **Back** and **Next**.

1. **Vault password**: choose a password of at least 12 characters, twice.

![Step 1: the vault password](img/setup-1.png)

2. **Break-glass key**: click **Save the break-glass key…** and choose a new
   file. This makes the keys. Print the key and keep the printout in a safe;
   tick *I have stored the break-glass key safely* to continue. From here
   **Back** is no longer possible: the keys exist.

![Step 2: the break-glass key](img/setup-2.png)

3. **Folders to back up**: **Add folder…** for every folder, with a short tag
   such as `Data` or `Accounts`. More can be added later.

![Step 3: the folders](img/setup-3.png)

4. **USB disk**: plug in a disk, wait a few seconds until it is in the list,
   select it, give it a name and click **Register**. Without a disk at hand,
   do this later under **Disks**.

![Step 4: the disk](img/setup-4.png)

5. **Ready**: **Finish** opens the settings.

![Step 5: ready](img/setup-5.png)

The settings window has the sections on the left and the chosen section on
the right.

![The settings](img/settings.png)

**General** is a form: the folders, how often a backup is made, what to keep,
the disks, the local copy and the notifications. Every change is saved at
once and confirmed with a short message at the bottom; a value that is not
allowed turns its label red. The other settings are a list under
**Advanced**: select one, type the new value and click **Save**.

![General](img/settings-general.png)

Everything works with the keyboard: Tab moves between the controls and shows
a ring on the one that has the focus, the arrow keys move through the
sections on the left, Enter confirms and Escape closes. With a Windows
contrast theme the program uses the system colours only.

### With the command line

```
usb-backup-cli keys init --breakglass-out /media/safe/breakglass.txt
usb-backup-cli config add-source --tag Data --path /home/anna/Documents
usb-backup-cli enroll /dev/sdb1 --name BACKUP1     # Windows: enroll E: --name BACKUP1
usb-backup-cli run --dry-run                       # what would happen, writes nothing
usb-backup-cli install                             # back up when a disk is plugged in
```

> Without the vault password **and** without the break-glass key nobody can
> read the backups, you included. Test the break-glass key once (section 7).

## 3. Daily use

Plug in the disk that is due. The window shows what happens.

![Insert the disk that is due](img/status-insert.png)

While the backup runs, leave the disk in. **Cancel** stops safely: nothing
half-written stays behind and the old backups are kept.

![A backup in progress](img/status-busy.png)

After the backup, the program reads it back from the disk and checks it.
With a copy in a local folder (section 5) it then makes the copy.

![Everything is fine](img/status-done.png)

| You see | What to do |
| --- | --- |
| *Insert USB disk BACKUP1* | Plug in BACKUP1. |
| *It is the turn of BACKUP1. Remove BACKUP2 and insert BACKUP1* | Swap the disks. |
| *The backup of 2026-W47 was made on BACKUP1. Next: BACKUP2* | Nothing: BACKUP2 is for the next period. |
| *This disk is not registered* | It is not one of your backup disks. |
| *Backup in progress, do not remove the disk* | Wait. |
| *Making the copy, do not remove the disk* | Wait; **Cancel** only stops the copy. |
| *Everything is fine. You can remove the disk* | Take the disk out and keep it away from the computer. |
| *Backup made, with warnings* (orange) | **Details** says what; often a file that was open. |
| *Backup failed* (red) | Read the reason; old backups were not deleted. **Try again**. |

![Backup made, with warnings](img/status-warning.png)

![Backup failed](img/status-failed.png)

At the bottom of the window you see, per disk, the last backup, the free
space and the health of the disk, and the copy in a local folder if there is
one.

The **?** button at the top right opens this manual; in the settings it is
under **Help**.

## 4. Several disks

With more than one disk the disks take turns: the one that was used longest
ago is next. Another disk is refused with a message that says which one to
plug in. Keep the disks in different places, so a fire or a theft never takes
all of them.

*For the administrator:* **Disks** in the settings shows the registered and
the connected disks. **Forget** takes a lost or broken disk out of the turn;
it does not have to be connected.

![Disks](img/settings-disks.png)

Each disk keeps 25 backups (`keepPerDisk`). With two disks and a backup every
week, that is about a year.

## 5. A copy in a local folder

*For the administrator.* Next to the USB disks the program can keep a copy of
all backups in a folder on this computer: a second internal disk, an external
disk that stays connected, or a folder that OneDrive syncs. The copy is made
after every good backup, before the disk is ejected.

- Only encrypted files go to the copy. Without encryption there is no copy,
  and you get a warning.
- In **General and sources**, click **Choose copy folder…** and pick an empty
  folder. **Copy off** stops making copies; what is there stays.
- The copy keeps 50 backups of all disks together (`copyKeep`).
- A network path, a folder in or around a source folder and a folder on a
  backup disk are refused.
- A problem with the copy (the external disk is not connected, not enough
  space) never makes the backup fail. The window turns orange and says why;
  the next backup tries again.

![Making the copy](img/status-copying.png)

```
usb-backup-cli config set copyPath "D:\USB Backup copy"
usb-backup-cli status                 # also shows the copy
```

## 6. Restoring files

### With the window

Gear, vault password, **Browse and restore**. At the top left, choose
**USB disk** or **Local copy** and double-click a backup. The tree below it
shows the folders; click one and the list on the right follows, with the
path as crumbs above it. **Search** finds a name in the whole backup. After
**Restore**, choose how much you want:

- **What is ticked**: the files and folders you ticked (or selected).
- **The open folder, with everything in it**.
- **The whole backup of this source**.

Then choose where it goes.

![Browse and restore](img/settings-restore.png)

- **Restore to a folder…**: a folder you choose, for example an empty one to
  test your backup.
- **Restore to original place**: an existing file is never overwritten; the
  restored one is called `name (restored 2026-11-22).ext`.

A window shows the progress. **Cancel** stops; the files restored until then
are complete. At the end you see how many files were restored and which ones
were not.

In a OneDrive folder, files that are only online are downloaded first, so
restoring from the local copy can take a while.

### With the command line

```
usb-backup-cli list
usb-backup-cli list --week 2026-47 --tag Data --path Documents
usb-backup-cli restore --week 2026-47 --tag Data --file "Documents/invoice.pdf" --to ~/Restored
usb-backup-cli restore --from-copy --tag Data --file Documents --to ~/Restored
```

Every restored file is checked against its SHA-256 before it gets its name.

## 7. Emergency restore

Use the break-glass key when the vault password is lost, the computer is
gone, or once a year as a test. In the window: **Browse and restore**, **Test
break-glass…**. On any computer with `usb-backup-cli`:

```
usb-backup-cli verify --all --identity /path/to/breakglass.txt
usb-backup-cli restore --week 2026-47 --tag Data --to ./Restored --identity /path/to/breakglass.txt
```

Without this program, with the standard `age` tool (version 1.3 or newer):

```
age -d -i breakglass.txt X:\Backup\2026\47\Data.zip.age > Data.zip
```

Then unzip `Data.zip` as usual.

## 8. Keys

*For the administrator.* The **Keys** section of the settings changes the
vault password or makes a new key, for example after a password leaked.

![Keys](img/settings-keys.png)

- **Change password…**: the backups stay as they are.
- **Replace key**: new backups use it at once. The older backups are updated per
  disk with **Update disk now**, and the copy in a local folder too. The old
  key can only be deleted when every disk and the copy are done.

```
usb-backup-cli keys rotate
usb-backup-cli keys rewrap                # the connected disk
usb-backup-cli keys rewrap --from-copy    # the copy in a local folder
usb-backup-cli keys status
```

## 9. Troubleshooting

| Problem | What to do |
| --- | --- |
| Nothing happens when I plug in the disk | Is *Start a backup when a registered disk is inserted* ticked? Is it the disk that is due? |
| *This disk is not registered* | Register it under **Disks**, or use the right disk. |
| *Backup made, with warnings*, files were in use | Close those programs next time; the rest is in the backup. |
| *Not enough space* | Use a bigger disk, or lower `keepPerDisk`. |
| *Settings or registrations changed* | Somebody changed the settings without the vault password. Check them and save them again in the settings. |
| *No copy made* | Is the copy folder there (external disk connected)? Is there enough space? See the reason in the window. |
| The disk cannot be ejected | Close windows that show the disk, then **Safely remove disk**. |

The log is under **Log and language**, **Open the log**.

## 10. Exit codes

For scripts and scheduled tasks, `usb-backup-cli` ends with one of these
codes.

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Success with warnings (skipped files, disk health, the copy) |
| 2 | No backup disk connected |
| 3 | Wrong disk for this period |
| 4 | Skipped: a backup was made recently |
| 5 | Another backup is running |
| 6 | Unknown disk |
| 7 | Settings or registrations changed without the operator |
| 10 | Disk check failed (space, file system, not writable, keys missing) |
| 11 | Read or write error |
| 12 | Verification failed |
| 13 | Decryption failed (wrong key or password, damaged file) |
| 64 | Wrong usage |

## 11. Updates

USB Backup looks at its release page on GitHub once a day for a newer
version. That is the only time the program uses the network: it sends no
settings or personal data, only the request for the newest release. When
there is one, a strip appears at the bottom of the window.

![A new version is available](img/status-update.png)

- **Install** downloads the Windows setup, checks the owner's signature on
  the checksums and the checksum of the setup, and starts it. Windows then
  asks for an administrator. The window closes; the setup offers to start
  the program again when it is done. Your settings, disks and keys stay.
- **Later** hides the strip until the program starts again.
- **Skip this version** hides it until the next version.
- **What's new** opens the release page in your browser.

On a computer without the Windows setup (Linux, Windows on ARM) the strip
only tells you to download the new version yourself.

The administrator can switch the check off, or point it at another
repository, under **Updates** in the settings. **Check now** asks the
release page at once.

![Updates](img/settings-updates.png)

On the command line: `usb-backup-cli update check` tells whether there is
a newer version, `update download` fetches and checks the setup (Windows),
and `update verify SHA256SUMS SHA256SUMS.ed25519 v1.2.3` checks a download
by hand, including that the signature is for that release.

## 12. License and liability

USB Backup is free software under the GNU General Public License, version 3
or later; the source code is at <https://github.com/macsnoeren/backup-usb>.
Third-party software is listed in `THIRD-PARTY-NOTICES.txt` next to the
program.

You use it at your own risk: there is no warranty, and the author is not
liable for lost data or other damage. A backup is only worth something when
it can be restored, so test a restore now and then (section 6), keep the
break-glass key in a safe place (section 7), and keep the disks away from
the computer.
