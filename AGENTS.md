# Prontosaurus

A Go desktop application, made with Guigui, that opens, edits and saves configuration files for Philips Pronto remote controls, and transfers them to and from Classic models over a serial port. On Linux, it also identifies Pronto NG models over USB, copies their raw data to a file, and sends such a file or a converted configuration back.

When this file and the code disagree, follow the code and report the difference.

## Hard limits

- Never open, list or probe a real serial port, USB device or HID device. Only a person starts a transfer, with their own remote, because a bad write can destroy the configuration in one.
- Test the transfer code in `internal/classic` only against a simulated remote, in memory or on a pseudo-terminal. Take the replies of the remote from the published captures that the test names, not from our code.
- Test `internal/ng` only against a simulated remote in memory and a temporary folder as sysfs. Never call `ng.Devices` or `ng.Open` in a test. Take the form of a simulated reply from a log of a real remote where one exists, not from our code. These logs are private, so ask a maintainer.
- `internal/ng` identifies, backs up and restores a remote. It sends only the commands of its fixed lists: the queries, the commands of the read, the commands that learn a code, and the commands that erase and write the configuration. `LEAR B` goes only to a grey remote, and `ACK` only after the remote reports a learned code. `GAPV` comes from the Philips updater, and is permitted only to read the firmware version. Never add a command without the approval of a maintainer. Never repeat a frame of the read, or a frame that erases or writes data. Never detach a kernel driver, reset a device or set its configuration.
- Never put a command in the code that can erase or write the firmware, the boot loader, the calibration or the infrared database: the loader frames `01`, `03` on a colour remote, `06`, `07`, `0E` on a grey remote, `10`, `11` and `15`, and the texts `BOOT` and `SDAT`. The write commands go out only from Restore and Rescue, and only for addresses inside the configuration, because a remote does not check them.
- Restore needs a verified backup of what the remote holds, unless the remote reports no configuration. It accepts only the models and versions whose write passed against the original firmware in an emulator. A loss of power in the erase of a grey remote, about one second, can leave it unable to start. Philips advises its firmware updater then, but we have not tested that. So the window must say this before each write to a grey remote, and must never offer Rescue for one.
- Back Up over USB accepts only the versions in `readable` of `internal/ng/backup.go`. Never add a version without an analysis of the read in its firmware. `App. 3.4.16` and `App. 3.7.7` of a colour remote stay refused, because a read can make the remote lose its next change without an error.
- Never request a read from a colour remote whose reply fills its last USB packet, because the next reply can arrive damaged. See `bulkPacket` in `internal/ng/frame.go`.
- Do not call `GetPortsList` of `go.bug.st/serial`. On Linux it opens each `/dev/ttyS*` port. `classic.Ports` opens none.
- The application opens a port or a USB device only after the person chooses an action. Never scan for a remote, and never repeat a write automatically.
- Do not write that a model works with a transfer until a real remote of that model passes.
- Never commit, upload or attach a real layout, a backup or a log of a real remote, or a screenshot of one, because it can hold private data.
- Ask a maintainer before you add a file that we did not make, such as a font, artwork or firmware of Philips, or a community layout. This is a preservation project, so the maintainer decides case by case. Approved: the fonts, symbols and artwork of the Philips editors.
- Never print, log or show a Wi-Fi key, a password, a host name or a network address from a file. XCF files hold passwords in clear text, so an error message must not quote file content that can hold one.
- Do not use material that is marked confidential as a source for code or documentation.

## Checks

Run commands in the shell from `nix develop`.

| Change | Check |
|---|---|
| Go code | `just test` and `just lint` |
| `go.mod` or `go.sum` | The same, then `nix build`, which fails until `vendorHash` in `nix/package.nix` is correct |
| `packaging/` or `nix/` | `nix build`, and `bash packaging/build.sh 0.1.0` on Linux |
| A screen | A headless picture of each changed screen in the dark and the light theme |
| Documentation only | None |

- `just lint` needs a network connection. `just lint correct` also formats the code.
- For headless pictures, build with `-tags ebitenginevmguest` and use the `exp/vmhost` package of Ebitengine. Do not open a window on the desktop of the user.
- The file choosers come from `github.com/hajimehoshi/dialog`. They open on the real display even in a headless run, so replace them in a temporary copy of the source.
- Do not add a test that needs a display, a remote or a file that is not in the repository.

## File formats

- A file that is saved without an edit must stay identical, byte for byte. Keep unknown data as it is, because its meaning is not known.
- Refuse an edit, with a reason that the user can read, rather than lose or guess data.
- Treat each opened file as untrusted. Check offsets, counts and sizes before use.
- Before you change a format, read `testdata/reference/README.md` in its package. It records what each field means, and whether a real file confirms it.
- Do not edit the example files in `testdata` by hand. Change the script in `testdata/reference` that writes them, or the expected values stop being independent of the Go reader.
- Keep Guigui and Ebitengine imports in `internal/desktop`, so that the file code runs and tests without a window.

## Code

- Keep `CGO_ENABLED=0`. The Linux and macOS packages depend on it.
- Start no other program from the application. Use D-Bus, `purego` or a Go package. Without a preferred colour mode and key binding mode, Guigui runs `gsettings` or `xfconf-query` on Linux, so set both. The `glxinfo` check of Ebitengine is the one exception.
- Do not update Guigui or Ebitengine as part of other work. Both are pinned to alpha versions, and their interfaces change.
- `Document.Encode` ends a drag that is in progress. Do not call it to inspect a document during one.
- Tailor owns the files that start with `Managed by Tailor`. Change `.tailor.yml` instead, because `tailor alter` replaces the files.

## Git and releases

- Use Conventional Commits with the scope of the package or area, for example `fix(pcf): ...`. Put a Linear key in a `Refs: WW-<number>` footer.
- Use a branch and a pull request. Commit to `main` only when a maintainer asks for it.
- Ask a maintainer before you push a tag or change a GitHub setting. A version tag publishes a release.
- When you change a supported model, an edit, a limit or a shortcut, update its page in `wiki/` and the summary in `README.md` in the same change.
- Edit wiki pages only in `wiki/`. A workflow publishes them from `main`, and it stops when somebody edits the published wiki.
- A cancelled macOS job with the message "The job was not acquired by Runner" is a lack of GitHub runners, not a fault in the code. `rerun-unacquired.yml` starts it again, for at most three attempts.
