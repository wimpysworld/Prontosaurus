# Prontosaurus

Edit Philips Pronto remote control configurations on Linux and macOS 🦕

Prontosaurus is in early development. It opens an RU940 configuration (`.ccf`), shows its panels, and changes the labels, positions, sizes, images and actions of buttons, and the actions of hard keys. It saves the configuration in the same file or in another one, and it keeps the last good file when a save fails.

## Development

Enter the development shell with `nix develop`, or run `direnv allow` once. The shell supports Linux, and macOS on Apple silicon. Then build the application and run the offline checks:

```sh
just build
just test
just lint
```

`just build` writes `bin/prontosaurus`. None of these commands needs a remote control or a display. Run `bin/prontosaurus` to open the window, which needs a display. To open a configuration at the start, add its path: `bin/prontosaurus file.ccf`. On Linux, the file chooser needs GTK 3.
