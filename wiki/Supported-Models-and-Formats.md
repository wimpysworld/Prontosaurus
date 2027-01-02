This page lists each remote that Prontosaurus knows, what you can edit in its files, and the limits. It is about files. For a backup or a write, see [Connect a Remote](Connect-a-Remote).

## Models

| Models | File | New | Edit | Opens in the Philips editor |
| --- | --- | :-: | :-: | --- |
| RU890, RU940, TS1000, TSU2000 (grey) | `.ccf` | ✅ | ✅ | ✅ |
| RU970, TSU6000 (colour) | `.ccf` | ✅ | ✅ | ✅ |
| RU980, RU990, TSU7000, TSU7500 | `.pcf` | ✅ | ✅ | ✅ |
| RU950, RU960 | `.pcf` | ✅ | ✅ | ✅ as RU980 |
| TSU3000, TSU3500 | `.pcf` | ✅ | ✅ | ✅ as TSU7000 |
| RU930, TSU500 | `.ncf` | ✅ | ✅ | ✅ |
| TSU501 | `.ncf` | ✅ | ✅ | ✅ |
| RC3200 | `.ncf` | ✅ | ✅ | ❌ NEOedit and FreedomEdit refuse this model |
| TSi6400 | `.icf` | ✅ | ✅ | ✅ |
| TSU9600 | `.xcf` 4.1 to 6.1 | ✅ | ✅ | ✅ |
| TSU9800 | `.xcf` 5.0 to 6.1 | ✅ | ✅ | ✅ |
| TSU9400 | `.xcf` 4.1 to 6.1 | ✅ | ✅ | ✅ but version 4.1 is not tested |
| TSU9300, TSW9500 | `.xcf` 5.0 to 6.1 | ✅ | ✅ | ✅ |
| RC9001 | `.xcf` 4.1 | ✅ | ✅ | ✅ as TSU9600, and the editor saves version 6.1 |
| TSU9200 | `.mcf`, `.mtf` | ❌ | 👁️ View only | Not tested |

- **New:** a new Professional file has version 6.1, or 4.1 for the RC9001. A new grey `.ccf` file never has the early form.
- **Edit:** a file that you save without an edit stays identical, byte for byte. We checked the edits on real files of each kind, but not on each model.
- **Opens in the Philips editor:** the Philips editor opened, showed and saved a file from an earlier development version of Prontosaurus. We used ProntoEdit 4.0.5, ProntoProEdit NG 2.1.8, NEOedit 2.0.7, FreedomEdit 1.0.11, iProntoEdit 2.6.3, and ProntoEdit Professional 2.4.23 and 3.0.23. We did not try each kind of edit.

For a TSU9200, **Save As** writes an equal copy, and Prontosaurus does not show the infrared codes. We had no real project to test, so the picture can be wrong. To open a `.mtf` file, choose **All files** in the file chooser.

## What you can edit

In each kind of file, except a TSU9200 project, you can:

- change names, labels, positions, sizes, fonts and colours
- import a PNG image for a button or a frame, export it as a PNG file, or remove it
- add, copy, paste, reorder and delete parts, such as pages and buttons
- change the actions of buttons and hard keys
- copy devices from another file with **File › Merge Devices from File…**, after a list of what comes across and what stays behind. For Professional files from version 5.0, you copy activities with **File › Merge Activities from File…**
- use the gallery of ready-made buttons, frames and symbols, and keep your own in it. See [Gallery](#gallery)
- import items into the gallery with **File › Import Gallery…** and **File › Import Gallery Folder…**. See [Import into the gallery](#import-into-the-gallery)
- undo each edit

With each kind of file, these limits apply:

- You cannot change a file for one model into a file for another model.
- You cannot merge files for different kinds of remote. The exception is a `.ccf` file into a `.pcf` file.

In `.ccf`, `.pcf`, `.ncf`, `.icf` and version 4.1 `.xcf` files, an image sets the size of its button or frame on the screen.

In a file for a Pronto NG model, the third page of the system device has the status bar and the background. Each page of the other devices shows it behind its own content, as the remote does. When the file has no such page, the empty part of a page is white.

A colour Pronto NG has one transparency for the two images of a button. An opaque image can thus get transparent parts when the pressed image has them, and the layout and the preview show this.

### Fonts and symbols

The window draws the text of a page with the Philips screen font of the remote, so you also see its symbols.

- Lists and messages show the name of a symbol, such as “Power”. A symbol that touches a letter keeps its letter code.
- To put a symbol in a label, choose the power button next to the **Label** field, then choose the symbol. It goes at the cursor of the label. The list shows the symbols of the font, and you can type a part of a name to filter it.
- The **Label** field shows the letter that the file has for the symbol.
- Some fonts have no symbols, such as **8 points** on a Pronto NG, ProntoNEO or iPronto remote. Choose a larger font first.
- A Professional file keeps a symbol apart from the text, so the **Label** field does not show it, and has no list of symbols.
- A Professional file can name another font. Its text has the Philips font here, so its place and width on the remote can differ.

### Classic files (`.ccf`)

You can also:

- add macro groups and hide panels
- add, change and delete timers
- list, search and change infrared codes, and import and export them as CSV files
- on Linux, [learn a code](Connect-a-Remote#learn-a-code-with-a-pronto-ng) from another remote with a grey Pronto NG 🧪
- change the settings and the write protection
- in a colour file, choose infrared or an RF extender for each device, and change the RF channel

<details>
<summary>Limits of Classic files</summary>

- Text has no alignment setting.
- A grey file has no radio settings.
- A name cannot have letters outside the character set of the file, such as Japanese letters. A name can have 255 characters at most.
- A code from the code database of the remote cannot change, and a CSV export leaves it out.
- An early grey file has no timers, and some files for the TSU2000 have this early form: "This early kind of file has no place for a timer."
- A merge does not copy timers.
- A grey file and a colour file cannot merge.
- A `.pcf` file cannot go into a `.ccf` file.

</details>

### Pronto NG files (`.pcf`)

Prontosaurus opens versions `001.000`, `002.000`, `003.000` and `003.001`. Version `002.000` is known only for the TSU3000, and version `001.000` only for the TSU3000 and the RU950. You can also:

- hide devices and pages, and align text
- add, change and delete one timer
- list, search and change infrared codes, and import and export them as CSV files
- choose infrared or an RF extender for each device, and change the RF channel
- on Linux, [learn a code](Connect-a-Remote#learn-a-code-with-a-pronto-ng) from another remote with a grey Pronto NG 🧪
- copy devices from a `.ccf` file
- open a raw backup (`.bin`) of a Pronto NG remote as a new `.pcf` configuration, with [some limits](Connect-a-Remote#open-the-backup)
- on Linux, [write a file for the RU960, RU980 or TSU7000](Connect-a-Remote#write-to-a-pronto-ng-over-usb) to the remote over USB

<details>
<summary>Limits of Pronto NG files</summary>

- A second timer is not possible: "Prontosaurus can write only one timer in a Pronto NG file."
- A file of version `001.000` or `002.000` cannot get a new timer.
- A code from the code database of the remote cannot change, and a CSV export leaves it out.
- You cannot add macro groups or change write protection.
- A name cannot have letters outside the character set of the file, such as Japanese letters.
- A `.ccf` file can go only into version `003.000` or `003.001`.
- Version `001.000` merges only with version `001.000` for the same model, and version `002.000` only with version `002.000`.
- Version `003.001` cannot go into version `003.000`.
- A grey file and a colour file cannot merge.
- A raw backup (`.bin`) cannot merge. Open it, save it as a `.pcf` file, then merge that file.

</details>

### Gallery

![The gallery beside a layout for an RU940, in the light theme](https://raw.githubusercontent.com/wimpysworld/Prontosaurus/main/packaging/screenshots/main-latte.png)

Choose a set at the top of the **Gallery** pane. A search looks in all sets, for the name of an item, a category or a set.

| Set | Remotes |
|---|---|
| Prontosaurus | All models that you can edit |
| Philips Default | Classic with 4 greys |
| Philips Smooth, Violet, Tubes | Classic with a colour screen |
| Philips Default | Pronto NG with 16 greys |
| Philips Default, Fancy, Chrome, Candy, Wood and Leather, Mercury, Pyro, Pearl and Fuzzy, Icons, Wallpapers | Pronto NG with a colour screen, and a Professional remote with a page of 240 × 320 pixels |
| My items | The items that you add or import |

The Prontosaurus set has raised keys for power, sources, volume, channels, navigation, numbers, playback, text, picture, lighting and devices, and group boxes, dividers, a title bar and captions. A ProntoNEO page holds only buttons, so its set has no group boxes, dividers, title bar or captions. Its design comes from the gallery that Dale Crawford shared with owners in 1999. The symbols on the keys are letters of the label, so you can change them. The gallery shows each key with its label.

The Philips sets hold the artwork of the Philips editors. A button from **Clear buttons** in Philips Wallpapers shows only its label, so you can put it on a picture.

### Import into the gallery

**File › Import Gallery…** takes one file:

- a gallery file (`.json`)
- a PNG or BMP image
- a layout (`.ccf`, `.pcf`, `.ncf`, `.icf` or `.xcf`). Each different button or frame with an image becomes an item, without its actions. The layout does not change
- a ZIP file with images and layouts of these kinds, also in its subfolders. It ignores all other files, also a ZIP file in the ZIP file

**File › Import Gallery Folder…** takes the images and the layouts in a folder and its subfolders. It does not follow symbolic links.

The category of an item is the name of its layout. For an image in a ZIP file or a folder, and for the only layout in a ZIP file, it is the name of the ZIP file or the folder. An item from a single image goes in **My items**.

An item shows only when the open file is for the same kind of screen. The kinds are 4 greys, 16 greys, colour, ProntoNEO, iPronto, and Professional with 320 × 240 or 640 × 480 pixels. The items of a layout are for the screen of that layout. Images are for the screen of the open file.

After the import, a message says what was added, and how many images and layouts were refused. A damaged file in a ZIP file or a folder does not stop the import.

<details>
<summary>Limits of the import</summary>

- A ZIP file or a folder can have 10,000 files and folders at most.
- Each image can have 8 MiB at most. A `.ccf` file can have 8 MiB at most.
- The images and layouts of one ZIP file or folder can have 64 MiB together at most.
- A single image cannot be larger than the screen. An image in a layout can have 640 × 640 pixels at most.
- A pressed image cannot be larger than the normal image.
- The gallery holds 10,000 items and 64 MiB at most. An import that exceeds one of these limits adds nothing.

</details>

### ProntoNEO files (`.ncf`)

You can also list, search and export infrared codes.

> [!WARNING]
> The Philips editor NEOedit makes the Home page again each time that it saves a file. Your edits of that page are then lost.

<details>
<summary>Limits of ProntoNEO files</summary>

- You cannot import or change infrared codes.
- There are no timers.
- An action with a learned code cannot change. You can move it or remove it.
- There are no frames and no macro groups.
- You cannot hide devices or pages, align text or change radio settings.
- A label has one line of 100 characters at most.
- You cannot delete the only page of a device.
- A merge needs two files for remotes with the same hard keys.

</details>

### iPronto files (`.icf`)

You can also hide devices.

<details>
<summary>Limits of iPronto files</summary>

- You cannot delete the device that the programme guide uses to change the channel.
- You cannot delete the only page of a device.
- You cannot add macro groups, hide pages or align text.
- A label has one line of 100 characters at most.
- No action can press a hard key.
- You cannot add new infrared codes or timers.
- Files with different page widths cannot merge.
- Version `003.100` cannot go into version `003.000`.

</details>

### Professional files of version 4.1 (`.xcf`)

Prontosaurus saves these files as version 4.1. You can also hide devices and pages, align text, and change the script of a button or a page.

> [!WARNING]
> ProntoEdit Professional 2.4.23 and 3.0.23 convert a version 4.1 file to version 6.1. The file that they save loses direct infrared codes and codes from the Philips database. Keep the original file.
>
> A version 4.1 file can also hold a Wi-Fi password that anyone who has the file can read. Prontosaurus warns you, but cannot remove the password.

<details>
<summary>Limits of Professional 4.1 files</summary>

- It merges only with another file of version 4.1 for the same model.
- It has no script libraries.
- You cannot add new infrared codes or timers.
- A script cannot hold `]]>`.
- No action can press a hard key.

</details>

### Professional files of version 5.0 to 6.1 (`.xcf`)

You edit activities, pages, panels, buttons, hard keys and firm keys, and the names and the extender of a device. You can also:

- hide pages and align text
- add actions that go to a page or an activity, go home, go back, go to the next or previous page, or send a device function
- change the script of an activity, a page, a button or a hard key
- read, add, replace, export and remove the script libraries of an activity

Prontosaurus saves a script exactly as you type it. It never runs or checks a script.

![The script of a button in a Professional file, with its script library](https://raw.githubusercontent.com/wimpysworld/Prontosaurus/main/packaging/screenshots/script.png)

A Professional file can hold a Wi-Fi password that anyone who has the file can read. Prontosaurus warns you with "This file holds a Wi-Fi password." It cannot remove the password.

<details>
<summary>Limits of Professional 5.0 to 6.1 files</summary>

Activities and pages:

- You cannot copy, move or delete the activities `System`, `Home` and `Macros`.
- `System` can have only one page.
- You cannot delete the only page of an activity.
- An activity for another screen keeps its layout: "the activity was designed for a remote with another screen".

Buttons, devices and actions:

- You cannot copy or delete a status field or a firm key: "it has a system function".
- You cannot add a group, or move an item into or out of a group.
- You cannot add, copy, delete or hide a device.
- You cannot add new infrared codes or timers.
- You cannot change the actions of a button with a link to a key. A file with such a button also locks the actions of its hard keys.
- A hard key that uses the actions of `System` cannot change until you clear its check box.
- No action can press a button or a key, and there is no RF channel setting.

Scripts and images:

- The TSU9300 does not run scripts, so you cannot edit one.
- You cannot change the text of a library.
- A protected library (`.pjs`) cannot be shown, changed or added.
- A file of version 5.0 cannot have a library.
- A new library needs a file name that ends in `.js`, and a header comment (`/*!` to `*/`) with `@title`, `@author` and `@version`.
- You cannot take a stored image out of the file, so an image that you replace stays in it.

Save and merge:

- The name of a saved file must end in `.xcf`. This is also true for version 4.1.
- A file for another model cannot merge.
- A file of a newer version of ProntoEdit Professional cannot go into one of an older version.

</details>
