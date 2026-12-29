# Prontosaurus

Edit Philips Pronto remote control configurations on your computer.

![Prontosaurus with a selected button, its properties and its actions](packaging/screenshots/main-mocha.png)

Prontosaurus is an offline editor for the layout of a Philips Pronto remote. Open a configuration file, change its buttons, pages and actions, then save it. Prontosaurus runs on Linux. A macOS package is also built, but nobody has checked its window on a Mac. The project is in early development, and no release exists yet.

> [!IMPORTANT]
> Prontosaurus edits files only. It connects to no remote and sends no infrared or radio signals. Nobody has loaded a saved file on a real remote, so keep a copy of your original file.

## Models

| Files | Models | New | Open, edit and save |
| --- | --- | --- | --- |
| Classic, `.ccf` | TS1000, TSU2000, TSU6000, RU890, RU940, RU970 | Yes | Yes |
| Pronto NG, `.pcf` | TSU3000, TSU3500, TSU7000, TSU7500, RU950, RU960, RU980, RU990 | Yes | Yes |
| ProntoNEO, `.ncf` | TSU500, TSU501, RU930, RC3200 | TSU500 and RU930 | Yes |
| iPronto, `.icf` | TSi6400 | No | Yes |
| Professional 4.1, `.xcf` | TSU9400, TSU9600, RC9001 | No | Yes |
| Professional 5.0 to 6.1, `.xcf` | TSU9300, TSU9400, TSU9600, TSU9800, TSW9500 | TSU9400, TSU9600 and TSU9800 | Yes |
| TSU9200, `.mcf` and `.mtf` | TSU9200 | No | View only |

A file that you save without an edit stays identical, byte for byte. [Supported Models and Formats](https://github.com/wimpysworld/Prontosaurus/wiki/Supported-Models-and-Formats) shows how we checked each model, what you can edit in each kind of file, and the limits.

## Documentation

- [Getting Started](https://github.com/wimpysworld/Prontosaurus/wiki/Getting-Started): edit the built-in example and save a copy.
- [Supported Models and Formats](https://github.com/wimpysworld/Prontosaurus/wiki/Supported-Models-and-Formats): checks, features and limits for each kind of file.
- [Keyboard Shortcuts](https://github.com/wimpysworld/Prontosaurus/wiki/Keyboard-Shortcuts): keys and mouse actions on Linux and macOS.
- [File Formats](https://github.com/wimpysworld/Prontosaurus/wiki/File-Formats): notes for developers on how each file is built.

![The preview of a Pronto NG example, with the list of steps for one button press](packaging/screenshots/preview.png)

## What is not possible

- Prontosaurus cannot send a file to a remote, or read a file from a remote. You need the file on your computer.
- It never runs or checks a script.
- It cannot change a TSU9200 project.
- It cannot change a file for one model into a file for another model.
- It writes no new infrared codes in ProntoNEO, iPronto and Professional files.
- It adds no timers to ProntoNEO, iPronto and Professional files, and its gallery is empty for them.
- It cannot merge files for different kinds of remote. The exception is a `.ccf` file into a `.pcf` file.

## Development

Enter the development shell with `nix develop`, or run `direnv allow` once. The flake defines the shell for Linux, and for macOS on Apple silicon. Then build the application and run the checks. `just lint` needs a network connection:

```sh
just build
just test
just lint
```

`just build` writes `bin/prontosaurus`. None of these commands needs a remote control or a display. Run `bin/prontosaurus` to open the window, which needs a display. To open a configuration at the start, add its path: `bin/prontosaurus file.ccf`. On Linux, the file chooser needs GTK 3.

### Packages

`bash packaging/build.sh 0.1.0` writes the packages for your computer to `artifacts/`:

- On Linux, it makes a `.deb`, a `.rpm`, a `.pkg.tar.zst`, a `.tar.gz` and a Flatpak bundle. It needs `dpkg-deb`, `flatpak` and `appstreamcli` with its `compose` command.
- On macOS, it makes a `.zip` that holds the application.

`nix build` makes the Nix package. The workflow `build-go.yml` publishes a release only for a pushed version tag, such as `v0.1.0`.
