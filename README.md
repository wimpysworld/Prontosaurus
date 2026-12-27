# Prontosaurus

Edit Philips Pronto remote control configurations on Linux and macOS 🦕

Prontosaurus is in early development. It opens a window with a light and a dark theme, but it cannot open or edit a configuration yet.

## Development

Enter the development shell with `nix develop`, or run `direnv allow` once. Then build the application and run the offline checks:

```sh
just build
just test
just lint
```

`just build` writes `bin/prontosaurus`. None of these commands needs a remote control or a display. Run `bin/prontosaurus` to open the window, which needs a display.
