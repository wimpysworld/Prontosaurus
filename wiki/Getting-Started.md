Edit a built-in example, look at the result in the preview, and save a copy. You need no remote and no file of your own.

> [!IMPORTANT]
> Nobody has written an edited file to a real remote yet. The only test wrote the built-in example and a backup to an RU940. Before you edit a file of your own, keep a copy of it.

## Before you start

Install Prontosaurus first. The [Install section of the README](https://github.com/wimpysworld/Prontosaurus#install) has the steps for each system. Then open Prontosaurus from your application menu.

## Edit the example

The keys are for Linux. For macOS, see [Keyboard Shortcuts](Keyboard-Shortcuts).

1. Choose **Help › Open the Example**.
2. In the tree, open **TV**, then **Main**, and select the button **Power**.
3. In the properties, change **Label** to `TV power`, then press <kbd>Enter</kbd>.
4. Press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>A</kbd> and choose **Wait**. The list of actions gets **Wait 0.1 seconds**.
5. Press <kbd>Ctrl</kbd>+<kbd>4</kbd> for the preview, then click the button. The list **Steps** shows **Would send IR code Power** and **Would wait 0.1 seconds**.
6. Press <kbd>Esc</kbd> to leave the preview.
7. Press <kbd>Ctrl</kbd>+<kbd>Z</kbd> until the file is as before. Press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>Z</kbd> to get your changes back.
8. Press <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>S</kbd> and save a copy with the extension `.ccf`.

![The preview of a layout for an RU980, with the list of steps for one button press](https://raw.githubusercontent.com/wimpysworld/Prontosaurus/main/packaging/screenshots/preview.png)

## Edit your own file

1. Find your remote in [Supported Models and Formats](Supported-Models-and-Formats). The page also lists the limits of each kind of file.
2. Copy the configuration file of your remote to your computer. For a Classic remote, you can also [read it from the remote](Connect-a-Remote).
3. Choose **File › Open** and select the copy.
4. Make your changes, then choose **File › Save As** and give the file a new name.
