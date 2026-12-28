# Prontosaurus

Edit Philips Pronto remote control configurations on your computer.

![Prontosaurus with a selected button, its properties and its actions](packaging/screenshots/main-mocha.png)

Prontosaurus is an offline editor for the layout of a Philips Pronto remote. Open a configuration file, change its buttons, pages and actions, then save it. Prontosaurus runs on Linux. A macOS package is also built, but nobody has checked its window on a Mac. The project is in early development, and no release exists yet.

> [!IMPORTANT]
> Prontosaurus edits files only. It connects to no remote and sends no infrared or radio signals. Nobody has loaded a saved file on a real remote, so keep a copy of your original file.

## Models

Find your remote in this table. A file does not always name its model, so some models share a row.

| Model | File | New | Open | Edit | Save | Checked with |
| --- | --- | --- | --- | --- | --- | --- |
| TS1000, RU890 or RU940 | `.ccf` grey | Yes | Yes | Yes | Yes | Tonto. ProntoEdit 4.0.5: pass, real and authored |
| TS1000, RU890, TSU2000 or RU940 (early files) | `.ccf` grey | Yes | Yes | Yes | Yes | Tonto. ProntoEdit 4.0.5: pass, real early RU890 file |
| TSU2000 | `.ccf` grey | Yes | Yes | Yes | Yes | Tonto. ProntoEdit 4.0.5: pass, real |
| TSU6000 or RU970 | `.ccf` colour | Yes | Yes | Yes | Yes | Tonto. ProntoEdit 4.0.5: pass, real and authored |
| RU950 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass as RU980, after its conversion |
| RU960 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass as RU980, new file only |
| RU980 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass, real and new file |
| RU990 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass, new file only |
| TSU3000 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass as TSU7000, new file only |
| TSU3500 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass as TSU7000, new file only |
| TSU7000 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass, real, authored and new file |
| TSU7500 | `.pcf` | Yes | Yes | Yes | Yes | Our scripts. ProntoProEdit NG 2.1.8: pass, new file only |
| RC3200 | `.ncf` | No | Yes | Yes | Yes | Our scripts. Not tested with the Philips editor |
| RU930 | `.ncf` | Yes | Yes | Yes | Yes | Our scripts. NEOedit 2.0.7: pass, authored |
| TSU500 | `.ncf` | Yes | Yes | Yes | Yes | Our scripts. NEOedit 2.0.7: pass, new file only |
| TSU501 | `.ncf` | No | Not tested | Not tested | Not tested | Not tested |
| TSi6400 | `.icf` | No | Yes | Yes | Yes | Our scripts. iProntoEdit 2.6.3: pass, real and authored, also merged |
| RC9001 | `.xcf` 4.1 | No | Yes | Yes | Yes | Our scripts. Not tested with the Philips editor |
| TSU9400 | `.xcf` 4.1 | No | Yes | Yes | Yes | Our scripts. Not tested with the Philips editor |
| TSU9600 | `.xcf` 4.1 | No | Yes | Yes | Yes | Our scripts. ProntoEdit Professional 2.4.23 and 3.0.23: pass, converted to 6.1, real and authored, also merged |
| TSU9300 | `.xcf` 5.0 to 6.1 | No | Yes | Yes | Yes | Our scripts. Not tested with the Philips editor |
| TSU9400 | `.xcf` 5.0 to 6.1 | Yes | Yes | Yes | Yes | Our scripts. ProntoEdit Professional 2.4.23 and 3.0.23: pass, real 5.0 and new file |
| TSU9600 | `.xcf` 5.0 to 6.1 | Yes | Yes | Yes | Yes | Our scripts. ProntoEdit Professional 2.4.23 and 3.0.23: pass, real 5.0 to 6.1, authored and new file, also merged |
| TSU9800 | `.xcf` 5.0 to 6.1 | Yes | Yes | Yes | Yes | Our scripts. ProntoEdit Professional 2.4.23 and 3.0.23: pass, new file only |
| TSW9500 | `.xcf` 5.0 to 6.1 | No | Yes | Yes | Yes | Our scripts. Not tested with the Philips editor |
| TSU9200 | `.mcf`, `.mtf` | No | View only | No | No | Our scripts. Not tested with the Philips editor |

What the cells mean:

- **Yes** under "New": Prontosaurus makes a new file for this model. A new file for a TSU9400 or a TSU9600 has version 6.1. A new grey `.ccf` file never has the early form.
- **Yes** under "Open": Prontosaurus opened at least one file that we did not make.
- **Yes** under "Edit": you can change the file. We checked the edits on one example file and, for each edit, one real file of each kind of file, not on each model.
- **Yes** under "Save": a file that you save without an edit stays identical, byte for byte.
- **Example only**: only a file that Prontosaurus made was tried. No model has this result now.
- **View only**: Prontosaurus shows the file, but cannot change it.
- **Not tested**: nobody tried it. We have no TSU501 file.

How we checked the saved files:

- [Tonto](https://github.com/stewartoallen/tonto) is a `.ccf` editor from another author. "Our scripts" are test programs that share no code with Prontosaurus.
- "pass" means that the Philips editor opened, showed and saved the file. The copy that the Philips editor saves can differ.
- "real" is a file that we did not make, "authored" is one of our examples, "new file" is a file that Prontosaurus made, and "merged" is a file that got parts of another file.
- The Philips editors opened files from an earlier development version, and did not try each kind of edit.

For the TSU9200, the window says "Prontosaurus can show a TSU9200 project, but no real project was available to test a save". Nobody has confirmed that Prontosaurus reads this form correctly. We tried an empty template of the Philips editor and an example of our own. **Save As** writes an equal copy, and Prontosaurus does not show the infrared codes. To open a `.mtf` file, choose **All files** in the file chooser.

## First steps

Build Prontosaurus first, as [Development](#development) shows. These steps use the built-in example, so you need no file of your own. The keys are for Linux. For macOS, see [Keyboard shortcuts](#keyboard-shortcuts).

1. Choose **Help › Open the Example**.
2. In the tree, open **TV**, then **Main**, and select the button **Power**.
3. In the properties, change **Label** to `TV power`, then press <kbd>Enter</kbd>.
4. Press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>A</kbd> and choose **Wait**. The list of actions gets **Wait 0.1 seconds**.
5. Press <kbd>Ctrl</kbd>+<kbd>4</kbd> for the preview, then click the button. The list **Steps** shows **Would send IR code Power** and **Would wait 0.1 seconds**.
6. Press <kbd>Esc</kbd> to leave the preview.
7. Press <kbd>Ctrl</kbd>+<kbd>Z</kbd> until the file is as before. Press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Z</kbd> to get your changes back.
8. Press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>S</kbd> and save a copy with the extension `.ccf`.

![The preview of a Pronto NG example, with the list of steps for one button press](packaging/screenshots/preview.png)

## What is not possible

- Prontosaurus cannot send a file to a remote, or read a file from a remote. You need the file on your computer.
- It never runs or checks a script.
- It cannot change a TSU9200 project.
- It cannot change a file for one model into a file for another model.
- It writes no new infrared codes in ProntoNEO, iPronto and Professional files.
- It adds no timers to ProntoNEO, iPronto and Professional files, and its gallery is empty for them.
- It cannot merge files for different kinds of remote. The exception is a `.ccf` file into a `.pcf` file.

## What you can edit

In each kind of file, except a TSU9200 project, you can:

- change names, labels, positions, sizes, fonts and colours
- import a PNG image for a button or a frame, export it as a PNG file, or remove it
- add, copy, paste, reorder and delete parts, such as pages and buttons
- change the actions of buttons and hard keys
- copy devices from another file with **File › Merge Devices from File…**, after a list of what comes across and what stays behind. For Professional files from version 5.0, you copy activities with **File › Merge Activities from File…**
- undo each edit

In `.ccf`, `.pcf`, `.ncf`, `.icf` and version 4.1 `.xcf` files, an image sets the size of its button or frame on the screen.

A preview shows what each button and hard key does, step by step. When a save fails, the last good file stays in place. The window draws text with a substitute font, so the place and the width of the text on the remote can differ. The **View** menu has a dark theme, **Mocha**, and a light theme, **Latte**.

![The same button in the light theme](packaging/screenshots/main-latte.png)

### Classic files (`.ccf`)

You can also:

- add macro groups and hide panels
- add, change and delete timers
- list, search and change infrared codes, and import and export them as CSV files
- use the gallery of ready-made buttons, frames and symbols, and keep your own in it
- change the settings and the write protection
- in a colour file, choose infrared or an RF extender for each device, and change the RF channel

<details>
<summary>Limits of Classic files</summary>

- Text has no alignment setting.
- A grey file has no radio settings.
- A name cannot have letters outside the character set of the file, such as Japanese letters. A name can have 255 characters at most.
- A code from the code database of the remote cannot change, and a CSV export leaves it out.
- An early grey file has no timers: "This early kind of file has no place for a timer."
- A merge does not copy timers.
- A grey file and a colour file cannot merge.
- A `.pcf` file cannot go into a `.ccf` file.

</details>

### Pronto NG files (`.pcf`)

Prontosaurus opens versions `001.000`, `003.000` and `003.001`. You can also:

- hide devices and pages, and align text
- add, change and delete one timer
- list, search and change infrared codes, and import and export them as CSV files
- use the gallery
- choose infrared or an RF extender for each device, and change the RF channel
- copy devices from a `.ccf` file

<details>
<summary>Limits of Pronto NG files</summary>

- A second timer is not possible: "Prontosaurus can write only one timer in a Pronto NG file."
- A file of version `001.000` cannot get a new timer.
- A code from the code database of the remote cannot change, and a CSV export leaves it out.
- You cannot add macro groups or change write protection.
- A name cannot have letters outside the character set of the file, such as Japanese letters.
- A `.ccf` file can go only into version `003.000` or `003.001`.
- Version `001.000` merges only with version `001.000`.
- Version `003.001` cannot go into version `003.000`.
- A grey file and a colour file cannot merge.

</details>

### ProntoNEO files (`.ncf`)

You can also list, search and export infrared codes.

> [!WARNING]
> The Philips editor NEOedit makes the Home page again each time that it saves a file. Your edits of that page are then lost.

<details>
<summary>Limits of ProntoNEO files</summary>

- You cannot import or change infrared codes.
- An action with a learned code cannot change. You can move it or remove it.
- There are no frames and no macro groups.
- You cannot hide devices or pages, align text or change radio settings.
- A label has one line of 100 characters at most.
- You cannot delete the only page of a device.
- A merge needs two files for remotes with the same hard keys.

</details>

### iPronto files (`.icf`)

You can also hide devices. To add a device, duplicate one that is in the file.

<details>
<summary>Limits of iPronto files</summary>

- A new device is not possible: "Prontosaurus does not know the code settings of a new iPronto device. Duplicate a device in place of this."
- You cannot delete the device that the programme guide uses to change the channel.
- You cannot delete the only page of a device.
- You cannot add macro groups, hide pages or align text.
- A label has one line of 100 characters at most.
- No action can press a hard key.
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
- A script cannot hold `]]>`.
- No action can press a hard key.

</details>

### Professional files of version 5.0 to 6.1 (`.xcf`)

You edit activities, pages, panels, buttons, hard keys and firm keys, and the names and the extender of a device. You can also:

- hide pages and align text
- add actions that go to a page or an activity, go home, go back, go to the next or previous page, or send a device function
- change the script of an activity, a page, a button or a hard key
- read, add, replace, export and remove the script libraries of an activity

Prontosaurus saves a script exactly as you type it.

![The script of a button in a Professional file, with its script library](packaging/screenshots/script.png)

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

## Keyboard shortcuts

**Help › Keyboard Shortcuts** shows the keys and mouse actions in the application.

<details>
<summary>Keys and mouse actions</summary>

On macOS, <kbd>⌘</kbd> is Command, <kbd>⌥</kbd> is Option, <kbd>⇧</kbd> is Shift and <kbd>⌃</kbd> is Control. We checked the macOS keys on Linux only, not on a Mac.

| Command | Linux | macOS |
| --- | --- | --- |
| File › New | <kbd>Ctrl</kbd>+<kbd>N</kbd> | <kbd>⌘</kbd>+<kbd>N</kbd> |
| File › Open | <kbd>Ctrl</kbd>+<kbd>O</kbd> | <kbd>⌘</kbd>+<kbd>O</kbd> |
| File › Save | <kbd>Ctrl</kbd>+<kbd>S</kbd> | <kbd>⌘</kbd>+<kbd>S</kbd> |
| File › Save As | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>S</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>S</kbd> |
| File › Close | <kbd>Ctrl</kbd>+<kbd>W</kbd> | <kbd>⌘</kbd>+<kbd>W</kbd> |
| File › Quit | <kbd>Ctrl</kbd>+<kbd>Q</kbd> | <kbd>⌘</kbd>+<kbd>Q</kbd> |
| Edit › Undo | <kbd>Ctrl</kbd>+<kbd>Z</kbd> | <kbd>⌘</kbd>+<kbd>Z</kbd> |
| Edit › Redo | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Z</kbd>, <kbd>Ctrl</kbd>+<kbd>Y</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>Z</kbd> |
| Edit › Cut | <kbd>Ctrl</kbd>+<kbd>X</kbd> | <kbd>⌘</kbd>+<kbd>X</kbd> |
| Edit › Copy | <kbd>Ctrl</kbd>+<kbd>C</kbd> | <kbd>⌘</kbd>+<kbd>C</kbd> |
| Edit › Paste | <kbd>Ctrl</kbd>+<kbd>V</kbd> | <kbd>⌘</kbd>+<kbd>V</kbd> |
| Edit › Duplicate | <kbd>Ctrl</kbd>+<kbd>D</kbd> | <kbd>⌘</kbd>+<kbd>D</kbd> |
| Edit › Delete | <kbd>Delete</kbd> | <kbd>⌫</kbd> |
| Edit › Select All | <kbd>Ctrl</kbd>+<kbd>A</kbd> | <kbd>⌘</kbd>+<kbd>A</kbd> |
| Edit › Deselect | <kbd>Esc</kbd> | <kbd>Esc</kbd> |
| Edit › Rename | <kbd>F2</kbd> | <kbd>Return</kbd> |
| Edit › Hide on the Remote | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>E</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>E</kbd> |
| Edit › Move Up | <kbd>Alt</kbd>+<kbd>Up</kbd> | <kbd>⌥</kbd>+<kbd>↑</kbd> |
| Edit › Move Down | <kbd>Alt</kbd>+<kbd>Down</kbd> | <kbd>⌥</kbd>+<kbd>↓</kbd> |
| Edit › Find in Structure | <kbd>Ctrl</kbd>+<kbd>F</kbd> | <kbd>⌘</kbd>+<kbd>F</kbd> |
| View › Layout | <kbd>Ctrl</kbd>+<kbd>1</kbd> | <kbd>⌘</kbd>+<kbd>1</kbd> |
| View › Script | <kbd>Ctrl</kbd>+<kbd>2</kbd> | <kbd>⌘</kbd>+<kbd>2</kbd> |
| View › Codes | <kbd>Ctrl</kbd>+<kbd>3</kbd> | <kbd>⌘</kbd>+<kbd>3</kbd> |
| View › Preview | <kbd>Ctrl</kbd>+<kbd>4</kbd>, <kbd>F5</kbd> | <kbd>⌘</kbd>+<kbd>4</kbd>, <kbd>F5</kbd> |
| View › Start the Preview Again | <kbd>Ctrl</kbd>+<kbd>R</kbd> | <kbd>⌘</kbd>+<kbd>R</kbd> |
| View › Structure Pane | <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>1</kbd> | <kbd>⌥</kbd>+<kbd>⌘</kbd>+<kbd>1</kbd> |
| View › Gallery | <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>2</kbd> | <kbd>⌥</kbd>+<kbd>⌘</kbd>+<kbd>2</kbd> |
| View › Properties Pane | <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>3</kbd> | <kbd>⌥</kbd>+<kbd>⌘</kbd>+<kbd>3</kbd> |
| View › Problems | <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>4</kbd> | <kbd>⌥</kbd>+<kbd>⌘</kbd>+<kbd>4</kbd> |
| View › Zoom In | <kbd>Ctrl</kbd>+<kbd>=</kbd> | <kbd>⌘</kbd>+<kbd>=</kbd> |
| View › Zoom Out | <kbd>Ctrl</kbd>+<kbd>-</kbd> | <kbd>⌘</kbd>+<kbd>-</kbd> |
| View › Zoom to Fit | <kbd>Ctrl</kbd>+<kbd>0</kbd> | <kbd>⌘</kbd>+<kbd>0</kbd> |
| View › Actual Size | <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>0</kbd> | <kbd>⌥</kbd>+<kbd>⌘</kbd>+<kbd>0</kbd> |
| View › Remote Outline | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>R</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>R</kbd> |
| View › Pressed Images | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>P</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>P</kbd> |
| View › Grid | <kbd>Ctrl</kbd>+<kbd>'</kbd> | <kbd>⌘</kbd>+<kbd>'</kbd> |
| View › Snap to Grid | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>'</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>'</kbd> |
| View › Snap to Guides | <kbd>Ctrl</kbd>+<kbd>;</kbd> | <kbd>⌘</kbd>+<kbd>;</kbd> |
| Insert › Device | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>D</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>D</kbd> |
| Insert › Panel | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>N</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>N</kbd> |
| Insert › Frame | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>F</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>F</kbd> |
| Insert › Button | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>B</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>B</kbd> |
| Insert › Action | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>A</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>A</kbd> |
| Arrange › Align Left | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Left</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>←</kbd> |
| Arrange › Align Centre | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>H</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>H</kbd> |
| Arrange › Align Right | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Right</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>→</kbd> |
| Arrange › Align Top | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Up</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>↑</kbd> |
| Arrange › Align Middle | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>M</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>M</kbd> |
| Arrange › Align Bottom | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Down</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>↓</kbd> |
| Arrange › Bring to Front | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>]</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>]</kbd> |
| Arrange › Bring Forward | <kbd>Ctrl</kbd>+<kbd>]</kbd> | <kbd>⌘</kbd>+<kbd>]</kbd> |
| Arrange › Send Backward | <kbd>Ctrl</kbd>+<kbd>[</kbd> | <kbd>⌘</kbd>+<kbd>[</kbd> |
| Arrange › Send to Back | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>[</kbd> | <kbd>⇧</kbd>+<kbd>⌘</kbd>+<kbd>[</kbd> |
| Help › Keyboard Shortcuts | <kbd>Ctrl</kbd>+<kbd>/</kbd> | <kbd>⌘</kbd>+<kbd>/</kbd> |
| Next control | <kbd>Tab</kbd> | <kbd>Tab</kbd> |
| Previous control | <kbd>Shift</kbd>+<kbd>Tab</kbd> | <kbd>⇧</kbd>+<kbd>Tab</kbd> |
| Next pane | <kbd>F6</kbd> | <kbd>F6</kbd> |
| Previous pane | <kbd>Shift</kbd>+<kbd>F6</kbd> | <kbd>⇧</kbd>+<kbd>F6</kbd> |
| Open the menu bar | <kbd>F10</kbd> | <kbd>⌃</kbd>+<kbd>F2</kbd> |
| Open the menu of the tree or the canvas | <kbd>Shift</kbd>+<kbd>F10</kbd> | <kbd>⇧</kbd>+<kbd>F10</kbd> |
| Open, close a branch | <kbd>Right</kbd>, <kbd>Left</kbd> | <kbd>→</kbd>, <kbd>←</kbd> |
| Next control or hard key on the canvas | <kbd>Page Down</kbd> | <kbd>Page Down</kbd> |
| Previous control or hard key on the canvas | <kbd>Page Up</kbd> | <kbd>Page Up</kbd> |
| Add the next control to the selection | <kbd>Shift</kbd>+<kbd>Page Down</kbd> | <kbd>⇧</kbd>+<kbd>Page Down</kbd> |
| Add the previous control to the selection | <kbd>Shift</kbd>+<kbd>Page Up</kbd> | <kbd>⇧</kbd>+<kbd>Page Up</kbd> |
| Add or remove a control | <kbd>Shift</kbd>+click | <kbd>⇧</kbd>+click |
| Select the controls in a rectangle | Drag from an empty place | Drag from an empty place |
| Move the selection by 1 pixel | Arrow keys | Arrow keys |
| Move the selection by a step of the grid | <kbd>Shift</kbd>+arrow keys | <kbd>⇧</kbd>+arrow keys |
| Resize a control by 1 pixel | <kbd>Shift</kbd>+<kbd>Alt</kbd>+arrow keys | <kbd>⌥</kbd>+<kbd>⇧</kbd>+arrow keys |
| Copy the selection | <kbd>Ctrl</kbd>+drag | <kbd>⌥</kbd>+drag |
| Move or resize without snapping | <kbd>Alt</kbd>+drag | <kbd>⌘</kbd>+drag |
| Undo a drag before its end | <kbd>Esc</kbd> | <kbd>Esc</kbd> |
| Zoom | <kbd>Ctrl</kbd>+wheel | <kbd>⌘</kbd>+wheel |
| Keep an entry | <kbd>Enter</kbd> | <kbd>Return</kbd> |
| Put back the old entry | <kbd>Esc</kbd> | <kbd>Esc</kbd> |
| New line in a label | <kbd>Shift</kbd>+<kbd>Enter</kbd> | <kbd>⇧</kbd>+<kbd>Return</kbd> |
| Leave the text of a script | <kbd>F6</kbd> or <kbd>Shift</kbd>+<kbd>Tab</kbd> | <kbd>F6</kbd> or <kbd>⇧</kbd>+<kbd>Tab</kbd> |
| Next, previous page of a script | <kbd>Page Down</kbd>, <kbd>Page Up</kbd> | <kbd>Page Down</kbd>, <kbd>Page Up</kbd> |
| One more, one less in a number field | <kbd>Up</kbd>, <kbd>Down</kbd> | <kbd>↑</kbd>, <kbd>↓</kbd> |
| Insert the selected gallery item | <kbd>Enter</kbd> | <kbd>Return</kbd> |

On Linux, you can also drag the row of an action to move it.

</details>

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
