# Prontosaurus

Edit Philips Pronto remote control configurations on Linux and macOS 🦕

Prontosaurus is in early development. It makes a new configuration for the model that you choose. It opens a configuration (`.ccf`) for a TS1000, an RU890, a TSU2000 or an RU940, or for an RU970 or a TSU6000 in colour. It also opens a Pronto NG configuration (`.pcf`) with version `001.000`, `003.000` or `003.001`, a ProntoNEO configuration (`.ncf`) for a TSU500, an RU930, an RC3200 or a TSU501, and an iPronto configuration (`.icf`) for a TSi6400. It opens a configuration (`.xcf`) of version 4.1 for a TSU9400, a TSU9600 or an RC9001, and saves it as version 4.1. It opens a Pronto Professional configuration (`.xcf`) from version 5.0 for a TSU9300, a TSU9400, a TSU9600, a TSU9800 or a TSW9500. It shows a TSU9200 project (`.mcf`) without edits. No real project was available, so none has confirmed that Prontosaurus reads this form correctly. It shows the panels, and changes the labels, positions, sizes, images and actions of buttons, and the names and actions of hard keys. It also adds, copies, moves and deletes devices, panels, pages, frames and buttons, and it hides devices, panels and pages. It adds, changes and deletes timers, with one timer at most in a `.pcf` file, and it changes the write protection of a `.ccf` file. You can undo each edit. It imports a PNG or BMP image for a button or a frame, and exports an image as a PNG file. In a colour `.ccf` file and in a `.pcf` file, it also chooses infrared or an RF extender for each device, and changes the RF channel. A gallery has ready-made buttons, frames and symbols for each kind of screen, and it keeps your own images and buttons. A list shows every infrared code of a `.ccf` or `.pcf` file, with a search. It imports and exports codes as CSV files. File > Merge Devices from File… copies devices from another file of the same kind, or from a `.ccf` file into a `.pcf` file. Between two `.xcf` files for the same model, it copies activities, with the devices, images and libraries that they use. It shows first what comes across and what stays behind. A preview shows what each button and hard key does, step by step. Prontosaurus sends no infrared or radio signals. When you choose the remote in the status line, it warns you if a `.ccf` file is too large for that model, and it keeps your choice in the settings, not in the file. It saves the configuration in the same file or in another one, and it keeps the last good file when a save fails.

Prontosaurus does not make a new iPronto file. In an iPronto file, these parts are read-only: the type, code set and brand of a device, network names, the watch device, the tools bar, the image settings of the vendor editor, learned and database codes, the functions of feature buttons, sounds and timeouts, web content, and each action or element that Prontosaurus does not know. A save keeps them. To add a device, duplicate one that is in the file.

In a Pronto Professional file, Prontosaurus edits activities, pages, panels, buttons, hard keys, firm keys and actions, and the names and the extender of a device. It draws the text of a page with a substitute font, so the place and the width of the text on the remote can differ. View > Script shows the script of an activity, a page, a button or a hard key, and you can change it. Prontosaurus saves the text exactly as you type it, and it never runs or checks a script. The same view adds, replaces, exports and removes the script libraries of an activity. Such a file can hold a Wi-Fi password that anyone who has the file can read. Prontosaurus warns you when you open one, and it cannot remove the password. A save needs the extension `.xcf`, because the file does not open again with another one. Prontosaurus refuses these edits:

- make a new file for a TSU9300 or a TSW9500
- copy, move or delete the activities `System`, `Home` and `Macros`
- add a page to `System`, or delete the only page of an activity
- copy or delete a status field, or move an item into or out of a group
- add a group or a device
- change the actions of a button with a link to a key, or of a hard key in a file with such a button
- change the layout of an activity for the screen of another remote
- change the text of a library, or a protected library with the extension `.pjs`
- add a library in a file of version 5.0
- change functions, codes, the settings of the remote or its model
- take a stored image out of the file, so an image that you replace stays in it
- use the gallery
- merge activities from a file for another model, or from a file of a newer version

## Development

Enter the development shell with `nix develop`, or run `direnv allow` once. The shell supports Linux, and macOS on Apple silicon. Then build the application and run the offline checks:

```sh
just build
just test
just lint
```

`just build` writes `bin/prontosaurus`. None of these commands needs a remote control or a display. Run `bin/prontosaurus` to open the window, which needs a display. To open a configuration at the start, add its path: `bin/prontosaurus file.ccf`. On Linux, the file chooser needs GTK 3.

### Packages

`bash packaging/build.sh 0.1.0` writes the packages for your computer to `artifacts/`. On Linux, it makes a `.deb`, a `.rpm`, a `.pkg.tar.zst`, a `.tar.gz` and a Flatpak bundle, and it needs `dpkg-deb`, `flatpak` and `appstreamcli` with its `compose` command. On macOS, it makes a `.zip` that holds the application. `nix build` makes the Nix package. A pushed tag such as `v0.1.0` builds and checks every package on GitHub, then publishes the release.
