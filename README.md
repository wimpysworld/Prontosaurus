<!-- tailor:social-header:start -->
<p align="center">
  <a href="https://github.com/wimpysworld/Prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/hero-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/hero-light.svg" alt="Prontosaurus"></picture></a>
</p>
<!-- tailor:social-header:end -->

<!-- tailor:social-links:start -->
<p align="center">
  <a href="https://bsky.app/profile/wimpys.world"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/link-bluesky-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/link-bluesky-light.svg" alt="Bluesky"></picture></a>
  <a href="https://wimpysworld.social/@martin"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/link-mastodon-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/link-mastodon-light.svg" alt="Mastodon"></picture></a>
  <a href="https://linkedin.com/in/martinwimpress"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/link-linkedin-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/link-linkedin-light.svg" alt="LinkedIn"></picture></a>
</p>
<!-- tailor:social-links:end -->

<!-- tailor:social-community:start -->
<p align="center">
  <a href="https://discord.com/invite/vUsydfP"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/community-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/community-light.svg" alt="Discord community"></picture></a>
</p>
<!-- tailor:social-community:end -->

Prontosaurus is an open source editor for Philips Pronto remote controls. The Philips editors run only on Windows. With Prontosaurus, you can open the configuration file of your remote on Linux, change its buttons, pages and actions, and save it again.

![Prontosaurus with a selected button, its properties and its actions](packaging/screenshots/main-mocha.png)

> [!IMPORTANT]
> Prontosaurus is in early development, so keep a copy of your original file. It has backed up a real RU940, written our example to it, and then written the backup back. On Linux, it has also backed up a real RU960, RU980 and TSU7000 over USB. Nobody has tested the other models with a real remote, written an edited file to one, or used a restore or a write over USB. A write or a restore that fails can leave a remote without a usable configuration.

## Features

- **Edit what you see:** move, resize, align and restyle buttons and frames on a picture of the remote's screen.
- **See the letters of the remote:** labels have the Philips screen fonts, with their symbols for power, play and other functions.
- **Use one editor for every generation:** open files from the first grey TS1000 to the Professional TSU9800.
- **Build actions:** give each button and hard key a list of steps, then try them in the preview.
- **Manage infrared codes:** search, change, import and export the codes in Classic and Pronto NG files.
- **Write scripts:** edit the scripts and script libraries in Professional files.
- **Start from ready-made buttons:** the gallery has a set of raised keys for each model, and the original Philips sets for Classic and Pronto NG models. You can [import your own](https://github.com/wimpysworld/Prontosaurus/wiki/Supported-Models-and-Formats#import-into-the-gallery) from an image, a layout, a ZIP file or a folder.
- **Reuse your work:** copy devices or activities from another file.
- **Back up a Classic remote and write to it (experimental):** use a serial port or a USB to serial adapter with a TS1000, TSU2000, TSU6000, RU890, RU940 or RU970. Prontosaurus offers a backup before each write, and turns it on when it knows no copy of what the remote holds.
- **Identify and back up a Pronto NG remote (experimental):** on Linux, connect it with its USB cable to see its model and the size of its configuration, and to save its raw data for safe keeping. Read [the effects on the remote](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#back-up-a-pronto-ng-over-usb) first.
- **Restore a backup to an RU960, RU980 or TSU7000 (experimental):** on Linux, send a raw backup back over USB. This accepts only [some firmware versions](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#restore-a-pronto-ng-over-usb), and it has not passed a test with a real remote. A loss of power at the wrong moment can leave an RU960 unable to start. Read [the steps and the risks](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#restore-a-pronto-ng-over-usb) first.
- **Write an edited file to an RU960, RU980 or TSU7000 (experimental):** on Linux, send a `.pcf` file over USB, always after a backup. This accepts the same firmware versions, and nobody has tried it with a real remote. Restore a backup of your own remote first, and read [the steps and the risks](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#write-to-a-pronto-ng-over-usb).
- **Open a backup of a Pronto NG remote:** Prontosaurus converts the raw data (`.bin`) to a new `.pcf` configuration. [Some backups do not open yet](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#open-the-backup).
- **Keep your file safe:** a file that you save without an edit stays identical, byte for byte. You can undo each edit, and a failed save leaves the last good file in place.

<!-- tailor:social-stats:start -->
<p align="center">
  <a href="https://github.com/wimpysworld/Prontosaurus/pulse"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/stats-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/stats-light.svg" alt="Prontosaurus statistics"></picture></a>
</p>
<!-- tailor:social-stats:end -->

## Will it work with my remote?

| Model | File | Make a new file | Edit and save | Philips editor opened a saved file |
| --- | --- | --- | --- | --- |
| RC3200 | `.ncf` | No | Yes | Not tested |
| RC9001 | `.xcf` | No | Yes | Not tested |
| RU890 | `.ccf` | Yes | Yes | Yes |
| RU930 | `.ncf` | Yes | Yes | Yes |
| RU940 | `.ccf` | Yes | Yes | Yes |
| RU950 | `.pcf` | Yes | Yes | Yes, as RU980 |
| RU960 | `.pcf` | Yes | Yes | Yes, as RU980 |
| RU970 | `.ccf` | Yes | Yes | Yes |
| RU980 | `.pcf` | Yes | Yes | Yes |
| RU990 | `.pcf` | Yes | Yes | Yes |
| TS1000 | `.ccf` | Yes | Yes | Yes |
| TSi6400 | `.icf` | No | Yes | Yes |
| TSU500 | `.ncf` | Yes | Yes | Yes |
| TSU501 | `.ncf` | No | Yes | Not tested |
| TSU2000 | `.ccf` | Yes | Yes | Yes |
| TSU3000 | `.pcf` | Yes | Yes | Yes, as TSU7000 |
| TSU3500 | `.pcf` | Yes | Yes | Yes, as TSU7000 |
| TSU6000 | `.ccf` | Yes | Yes | Yes |
| TSU7000 | `.pcf` | Yes | Yes | Yes |
| TSU7500 | `.pcf` | Yes | Yes | Yes |
| TSU9200 | `.mcf` | No | **View only** | Not tested |
| TSU9300 | `.xcf` | No | Yes | Not tested |
| TSU9400 | `.xcf` | Yes | Yes | Yes, but not version 4.1 |
| TSU9600 | `.xcf` | Yes | Yes | Yes |
| TSU9800 | `.xcf` | Yes | Yes | Yes |
| TSW9500 | `.xcf` | No | Yes | Not tested |

The last column shows whether a Philips editor opened a file that Prontosaurus saved. It is not a test on a remote.

[Supported Models and Formats](https://github.com/wimpysworld/Prontosaurus/wiki/Supported-Models-and-Formats) has the details of each check, what you can edit in each kind of file, and the limits.

## Install

Choose your system. Each page gives the setup steps, and its package repository on [wimpys.world](https://wimpys.world/) keeps Prontosaurus up to date.

<!-- tailor:social-packages:start -->
<p align="center">
  <a href="https://apt.wimpys.world/#prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-apt-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-apt-light.svg" alt="Debian and Ubuntu"></picture></a>
  <a href="https://rpm.wimpys.world/#prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-rpm-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-rpm-light.svg" alt="Fedora and openSUSE"></picture></a>
  <a href="https://pkg.wimpys.world/#prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-pkg-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-pkg-light.svg" alt="Arch Linux"></picture></a>
  <br>
  <a href="https://flatpak.wimpys.world/#prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-flatpak-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-flatpak-light.svg" alt="Flatpak"></picture></a>
  <a href="https://brew.wimpys.world/#prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-brew-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-brew-light.svg" alt="macOS (Homebrew)"></picture></a>
  <a href="https://nix.wimpys.world/#prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-nix-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/pkg-nix-light.svg" alt="Nix and NixOS"></picture></a>
</p>
<!-- tailor:social-packages:end -->

- **macOS:** nobody has checked the window on a Mac yet. If macOS blocks the first start of a download, use **System Settings > Privacy & Security > Open Anyway**.
- **Pronto NG over USB:** on NixOS and with the Flatpak, you also need [a rule that gives you access to the remote](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#access-to-a-pronto-ng).

You can also download a package from the [latest release](https://github.com/wimpysworld/Prontosaurus/releases/latest). The `.tar.gz` needs GTK 3, X11, GL, EGL and `glxinfo` from your distribution. On Linux with [Nix](https://nixos.org/), you can run Prontosaurus without an installation:

```sh
nix run github:wimpysworld/Prontosaurus/latest
```

To build it yourself, see [Development](#development).

<!-- tailor:social-sponsors:start -->
<p align="center">
  <a href="https://github.com/sponsors/flexiondotorg"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/sponsors-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/sponsors-light.svg" alt="Prontosaurus sponsors"></picture></a>
</p>
<!-- tailor:social-sponsors:end -->

## Quick start

1. Choose **Help › Open the Example**, so that you need no file of your own.
2. In the tree, open **TV**, then **Main**, and select the button **Power**.
3. Change its **Label**, then press <kbd>Enter</kbd>.
4. Press <kbd>Ctrl</kbd>+<kbd>4</kbd> for the preview, and click the button to see what it does.

![The preview of a layout for an RU980, with the list of steps for one button press](packaging/screenshots/preview.png)

[Getting Started](https://github.com/wimpysworld/Prontosaurus/wiki/Getting-Started) continues from here, and shows how to edit a file of your own.

## What is not possible

- Prontosaurus can write only to the six Classic models that use a serial cable, and on Linux to an RU960, RU980 and TSU7000 with [some firmware versions](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#restore-a-pronto-ng-over-usb). For each other model, you need the file on your computer, and other software to load it.
- It can restore a raw backup only to those same three Pronto NG models. A backup of a Pronto NG holds raw data, and [some backups do not open yet](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#open-the-backup). The backup works only on Linux, and only with the [firmware that we analysed](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote#make-the-backup): `App. 3.6.7`, `3.9.8` and `3.9.12` for a grey screen, and `App. 3.8.11`, `3.8.14`, `3.8.16` and `3.8.17` for a colour screen.
- It cannot connect to a ProntoNEO, iPronto or Professional model.
- It never runs or checks a script.
- It cannot change a TSU9200 project.
- It cannot change a file for one model into a file for another model.
- It writes no new infrared codes in ProntoNEO, iPronto and Professional files.
- It adds no timers to ProntoNEO, iPronto and Professional files.
- It cannot merge files for different kinds of remote. The exception is a `.ccf` file into a `.pcf` file.

## Documentation

- [Getting Started](https://github.com/wimpysworld/Prontosaurus/wiki/Getting-Started): edit the built-in example, then your own file.
- [Connect a Remote](https://github.com/wimpysworld/Prontosaurus/wiki/Connect-a-Remote): back up a Classic remote over a serial cable, write to it, identify, back up and restore a Pronto NG remote over USB, write to an RU960, RU980 or TSU7000, and correct connection problems.
- [Supported Models and Formats](https://github.com/wimpysworld/Prontosaurus/wiki/Supported-Models-and-Formats): checks, features and limits for each kind of file.
- [Keyboard Shortcuts](https://github.com/wimpysworld/Prontosaurus/wiki/Keyboard-Shortcuts): keys and mouse actions on Linux and macOS.
- [File Formats](https://github.com/wimpysworld/Prontosaurus/wiki/File-Formats): notes for developers on how each file is built.

## Development

Enter the development shell with `nix develop`, or run `direnv allow` once and then `nix-direnv-reload`. Run `nix-direnv-reload` again when the flake changes. The flake defines the shell for Linux, and for macOS on Apple silicon. Then build the application and run the checks. `just lint` needs a network connection:

```sh
just build
just test
just lint
```

`just build` writes `bin/prontosaurus`. None of these commands needs a remote control or a display. To build the application and open its window, run `just run`, which needs a display. To open a configuration at the start, add its path: `just run file.ccf`. On Linux, the file chooser needs GTK 3, which `just run` takes from the development shell.

### Packages

`bash packaging/build.sh 0.1.0` writes the packages for your computer to `artifacts/`:

- On Linux, it makes a `.deb`, a `.rpm`, a `.pkg.tar.zst`, a `.tar.gz` and a Flatpak bundle. It needs `dpkg-deb`, `flatpak` and `appstreamcli` with its `compose` command.
- On macOS, it makes a `.zip` that holds the application.

`nix build` makes the Nix package. The workflow `build-go.yml` publishes a release only for a pushed version tag, such as `v0.1.0`.

## Support and contributing

Read [Support](SUPPORT.md) to get help, and [Contributing](CONTRIBUTING.md) before you send a change. Do not attach a configuration file to a public issue, because it can hold your Wi-Fi password.

<!-- tailor:social-stars:start -->
<p align="center">
  <a href="https://github.com/wimpysworld/Prontosaurus"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/stars-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/stars-light.svg" alt="Prontosaurus star history"></picture></a>
</p>
<!-- tailor:social-stars:end -->

<!-- tailor:social-contributors:start -->
<p align="center">
  <a href="https://github.com/wimpysworld/Prontosaurus/graphs/contributors"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/contributors-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/contributors-light.svg" alt="Prontosaurus contributors"></picture></a>
</p>
<!-- tailor:social-contributors:end -->

<!-- tailor:social-footer:start -->
<p align="center">
  <a href="https://tailor.wimpys.world"><picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/footer-dark.svg"><img src="https://raw.githubusercontent.com/wimpysworld/Prontosaurus/social-assets/footer-light.svg" alt="Fitted by Tailor"></picture></a>
</p>
<!-- tailor:social-footer:end -->
