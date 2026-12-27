# Prontosaurus

Edit Philips Pronto remote control configurations on Linux and macOS 🦕

Prontosaurus is in early development. It opens an RU940 configuration (`.ccf`) and shows its panels, but it cannot edit or save one yet.

## Development

Enter the development shell with `nix develop`, or run `direnv allow` once. Then build the application and run the offline checks:

```sh
just build
just test
just lint
```

`just build` writes `bin/prontosaurus`. None of these commands needs a remote control or a display. Run `bin/prontosaurus` to open the window, which needs a display. To open a configuration at the start, add its path: `bin/prontosaurus file.ccf`. On Linux, the Open button needs GTK 3.
