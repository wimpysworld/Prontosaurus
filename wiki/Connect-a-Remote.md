Back up your remote, and write a changed configuration to it. A Classic model uses a serial port or a USB to serial adapter. A Pronto NG model uses its USB cable, and needs Linux.

> [!IMPORTANT]
> **Write** and **Restore** replace the whole configuration. When one of them fails, the remote can be without a usable configuration. **Back Up** only reads, but on a Pronto NG the read has [effects that you must know](#what-the-backup-does-to-the-remote).

## Which remotes it works with

| Remote | Identify and Back Up | Write | Restore |
| --- | :-: | :-: | :-: |
| **Classic:** RU890, RU940, TS1000, TSU2000 | ✅ | ✅ | With Write |
| **Classic:** RU970, TSU6000 | 🧪 | 🧪 | With Write |
| **Pronto NG:** RU980, TSU7000 | ✅ | ✅ | 🧪 |
| **Pronto NG:** RU960 | ✅ | 🧪 | 🧪 |
| **Pronto NG:** RU950, RU990, TSU3000, TSU3500, TSU7500 | 🧪 | ❌ | ❌ |

- ✅ worked with a real remote, or with one that has the same hardware. The Classic test was with an RU940, and the RU890, TS1000 and TSU2000 differ from it mostly in memory. The write to a Pronto NG was to an RU980, and the TSU7000 is the same device.
- 🧪 is experimental, and not tested with a real remote.
- ❌ is not possible.

Nobody has used **Send Again…**, **Restore the Backup…** or **Clear Configuration** with a real remote.

ProntoNEO, iPronto and Professional models do not work. The protocol of the ProntoNEO is not known. A Professional model connects with USB and an iPronto with Wi-Fi, so a USB to serial adapter cannot reach them.

### Firmware versions

Over USB, Prontosaurus accepts only the firmware that we analysed. **Identify** shows the version, and Prontosaurus checks it again before each backup and each write.

| Remote | Back Up | Write and Restore |
| --- | --- | --- |
| RU960 | `App. 3.6.7`, `3.9.8`, `3.9.12` | `App. 3.9.8` |
| RU980 | `App. 3.8.11`, `3.8.14`, `3.8.16`, `3.8.17` | `App. 3.8.17` |
| TSU7000 | `App. 3.8.11`, `3.8.14`, `3.8.16`, `3.8.17` | `App. 3.8.11`, `3.8.14`, `3.8.16`, `3.8.17` |
| RU950, TSU3000, TSU3500 | `App. 3.6.7`, `3.9.8`, `3.9.12` | None |
| RU990, TSU7500 | `App. 3.8.11`, `3.8.14`, `3.8.16`, `3.8.17` | None |

`App. 3.8.17` needs `Boot V4.31`. The other `App. 3.8` versions need `Boot V4.30`. With `App. 3.6.7`, a TSU3500 can name itself TSU3000, and an RU960 can name itself RU950.

Prontosaurus refuses older firmware, because no Philips updater holds its read program and we cannot check it. It also refuses `App. 3.4.16` and `App. 3.7.7` on a colour model. When a part of the memory is worn out, a backup can make such a remote lose the next change that it stores.

## Before you start with a Classic remote

You need the serial cable of the remote. If your computer has no serial port, you also need a USB to serial adapter. The [Remote Central FAQ](https://www.remotecentral.com/pronto/pfaq-b3.htm) shows how to make a cable, and reports that not every adapter works.

1. Connect the adapter to the computer and the cable to the adapter.
2. Turn the remote on.
3. Push the cable into the remote quickly and fully. The Remote Central FAQ reports that a slow push can give a bad connection.
4. Close other programs that use the port.

## Back up a Classic remote

1. Choose **Remote › Identify…** and choose the port. The list shows the name of a USB adapter when the computer gives one. You can also type the path of a port, such as `/dev/ttyUSB0`.
2. Select **Identify**. The window shows the models that match, the size of the configuration, and its date.
3. Choose **Remote › Back Up…**, select **Back Up…**, and choose a file name. A full RU940 takes about two minutes.
4. Select **Open** to look at the configuration.

Keep the first backup, and make your changes in a copy.

Some remotes leave out the checksum at the end of the configuration. Prontosaurus then computes it and adds it to the file, and the log tells you.

When the copy stops or is damaged, Prontosaurus tries again, three times at most. A copy that is not complete never replaces a file.

## Write to a Classic remote

First identify the remote and back it up. When both work, try a write.

1. Open the configuration for this remote and save your changes. **Remote › Write…** is off while the file has changes. For a `.pcf` file, see [Write to a Pronto NG over USB](#write-to-a-pronto-ng-over-usb).
2. Put new batteries in the remote, or charge it. Do not let the computer go to sleep.
3. Choose **Remote › Write…**, then choose the port and the model.
4. Select **Continue…**. Prontosaurus asks the remote what it holds, and changes nothing.
5. Check the port, the model and both configurations.
6. Decide about **Back up the remote first**. A full RU940 needs about two minutes for a backup. See [When to back up first](#when-to-back-up-first).
7. Select **Write**. You can cancel during the backup. Nothing can stop the write after it starts. Do not touch the cable, the remote or the computer until the window shows the result.

Prontosaurus refuses the write when the capability code of the remote does not match the file, or when the file is too large for the model. The TS1000, RU890 and RU940 give the same code, so check the model yourself. It also refuses the write when the remote or its configuration changes after step 4.

### When to back up first

**Back up the remote first** starts on, unless both of these are true:

- The remote reports no change since its last transfer.
- Its size, date and time are the same as at the last **Back Up** or **Write** of Prontosaurus with this kind of remote, and the copy from that time is still on your disk without a change.

You can always change the choice. Turn it on when you used another program, another computer or another remote of the same kind since then. A transfer with another program clears the sign of a change in the remote, so Prontosaurus can then miss a change, such as a learned code.

When you turn it off and Prontosaurus knows no copy, changes that you made on the remote are lost.

The backup goes to the folder `Prontosaurus Backups` in your `Documents` folder, or in your home folder when you have no `Documents` folder. Its name holds the model, the date and the time, and it never replaces a file. After each write, Prontosaurus also saves a copy of what it sent there, with a name that starts with `written`. It uses this copy to recognise the remote at the next write. If it cannot save the copy, the result tells you, and the next write starts with a backup. Prontosaurus never deletes these files.

### The result of the write is not known

When the remote does not confirm the write, Prontosaurus cannot tell what the remote holds. It does not try again.

1. Do not remove the batteries.
2. Wait one minute, then look at the remote.
3. If the remote works, back it up again and compare the copy with the file that you sent.
4. If the remote does not work, select **Send Again…** to send the same file. When there is a backup or a known copy, you can select **Restore the Backup…** instead. Both work when the remote has no readable configuration.

After you closed the window, open a Classic configuration and choose **Remote › Write…**. Both buttons stay there until a write works or you close Prontosaurus.

If the remote does not answer, see [The remote does not answer](#the-remote-does-not-answer).

## Identify a Pronto NG over USB

This needs Linux and the USB cable of the remote. It only asks questions, and it changes nothing on the remote.

1. Give your account [access to the remote](#access-to-a-pronto-ng). You do this one time.
2. Turn the remote on and connect its USB cable to the computer.
3. Close other programs that use the remote, such as a virtual machine with a Philips editor.
4. Choose **Remote › Identify…**. The USB remotes are at the top of the list. The list shows the kind of screen, because only the remote itself knows its model.
5. Choose the remote and select **Identify**. The window shows the model, the firmware, the battery level as a meter from 0 to 6, and the size of the configuration with the largest possible size. For a grey model, it also shows the date and time of the configuration. For a colour model, it also shows the version of the boot loader and the start address of the configuration.

The window also tells you whether **Back Up** accepts the remote, or why it does not.

For a model with 🧪 in the [first table](#which-remotes-it-works-with), please choose **Remote › Save Log…** and [send the log](#report-a-fault), also when the function works.

## Back up a Pronto NG over USB

This needs Linux, the USB cable of the remote, and one of the [firmware versions](#firmware-versions) that Prontosaurus accepts.

### What the backup does to the remote

The read uses only commands that erase nothing. It still has an effect that depends on the screen of the remote:

| Models | What can happen |
| --- | --- |
| TSU3000, TSU3500, RU950, RU960 (grey) | The remote restarts after the backup, and its clock can lose the time. |
| TSU7000, TSU7500, RU980, RU990 (colour) | The remote can repair a block of its storage during a read, as it also does in normal use. When the power fails at that moment, that block is lost. |

So charge the battery first, and do not take it out during the backup. Prontosaurus needs battery level 2 or more of 6.

### Make the backup

1. [Identify the remote](#identify-a-pronto-ng-over-usb), and check that **Back Up** accepts it.
2. Do not let the computer go to sleep.
3. Choose **Remote › Back Up…**, then choose the remote at the top of the list. Read the warning for your remote.
4. Do not touch the remote now, because it saves its own changes for some seconds.
5. Select **Back Up…**. Prontosaurus checks the remote, and then asks for a file name. It proposes a name with the model and the date.
6. Leave the remote alone until the window shows the result. The remote does not react to its keys during the read. Prontosaurus reads the configuration two times and compares the reads, so a large configuration can take many minutes.
7. For a grey model, wait until the remote has restarted, then check its clock.

Prontosaurus saves the file only when both reads are the same. When the data does not start as a known configuration, the window tells you. The copy then gets a new name that ends with `.unknown`, and no other file changes.

### What the file is

The file holds the raw data of the remote, and it is for safe keeping. It is not a `.pcf` file. Prontosaurus can [open a converted copy](#open-the-backup). It can send the `.bin` file itself to [some remotes](#restore-a-pronto-ng-over-usb). For a colour model, the window also shows the start address of the data.

For a grey model, the last byte of the file is always `FF`. Prontosaurus writes it, as the Philips editor does, and does not read it from the remote.

### Open the backup

You do not need the remote or Linux for this.

1. Select **Open** when the backup is complete, or choose **File › Open…** later and select the `.bin` file.
2. Choose the model of your remote. The backup does not name it reliably, so Prontosaurus asks each time. You cannot change the model later.
3. Choose **File › Save** and give the copy a name that ends in `.pcf`.

Prontosaurus never changes the `.bin` file, and it does not save over it. Keep that file, because the copy can have less than the backup:

- The copy leaves out the stored label, function and actions of disabled keys. The window tells you how many keys that are.
- The pictures of a colour remote have fewer colours than the original artwork, because the remote stores them in this way.

A backup does not open yet when its configuration has one of these parts:

- a button with several states
- a hidden item
- an active timer

Other parts that Prontosaurus does not know also stop it. The window then names the part, and the backup is still good for safe keeping.

### When the backup stops

When you select **Cancel** or the read fails, no backup is saved, and a file that you chose to replace stays as it was.

1. Leave the battery in. The remote returns to its normal screen by itself.
2. Wait until it does, for at least 10 seconds.
3. Select **Try Again**, or choose **Remote › Back Up…** again after **Cancel**.

If Prontosaurus does not know the firmware of the remote, the read does not start, and the window shows the version. Please [send the log](#report-a-fault).

## Write or restore over USB

> [!WARNING]
> On an RU960, a loss of power during the erase, which takes about one second, can leave the remote unable to start. Continue only with a well charged battery, and read [what to do then](#the-ru960-does-not-start) first.

**Write** sends a `.pcf` file, and **Restore** sends a `.bin` file from [**Back Up**](#back-up-a-pronto-ng-over-usb). Both work in the same way, and both need Linux and one of the [firmware versions](#firmware-versions) that Prontosaurus accepts. As your first write, restore a backup of your own remote.

Before you start:

1. Charge the battery, and leave it in until the end. Do not let the computer go to sleep.
2. Turn the remote on and connect its USB cable. Disconnect each other Pronto NG.

### Write to a Pronto NG over USB

1. Open the `.pcf` file and save your changes. **Remote › Write…** is off while the file has changes, and for a model that Prontosaurus cannot write to.
2. Choose **Remote › Write…**. Prontosaurus converts the file to the raw data of the remote. When it cannot convert a part, it names the reason and sends nothing.
3. Choose the remote, then continue with [Check and send](#check-and-send).

Prontosaurus refuses a file for another model, so a file for the RU980 never goes to a TSU7000, or the reverse.

### Restore a Pronto NG over USB

1. Choose **Remote › Restore…**. You do not need an open file.
2. Choose the remote. Select **Choose File…** and choose the backup.
3. Continue with [Check and send](#check-and-send).

### Check and send

1. Select **Continue…**. Prontosaurus checks the remote and the file, and changes nothing.
2. Check the model, the firmware, the battery and both sizes. For a backup, check that the file is from this remote, because the file does not name its model. For a `.pcf` file, select **Show detail** to read what the conversion changes. For example, an RU960 shows images in 16 greys.
3. Select **Write** or **Restore**. Prontosaurus first backs up the remote with two reads, and you cannot turn this off. It stops before the erase when this backup could not go back to the remote. A remote without a configuration has no backup.
4. Wait for the result. You can cancel until the erase starts. After that, nothing can stop the work, and the window stays open. Do not touch the battery, the cable, the remote or the computer.
5. When the work is complete, check the clock of the remote. An RU960 restarts after the backup and after the write, so its clock can lose the time.

The work is complete only when Prontosaurus read the new configuration back and it is the same as the data that it sent. When the window says "Nothing was written", it also gives the reason. The configuration in the remote is then as it was before this try.

Sometimes the USB connection of a colour remote needs a new start after the write. The window then asks you to take the USB cable out of the remote and put it in again. Leave the battery in. Prontosaurus then compares the configuration.

When you do not do this in two minutes, the window says "The remote accepted the configuration, but Prontosaurus could not compare it." Take the cable out, then try the remote. When it works, you do not need to write again. When the comparison fails for another reason, follow the steps in the window.

The backup from step 3 goes to the folder `Prontosaurus Backups`, as with [a Classic remote](#when-to-back-up-first), and it never replaces a file. Prontosaurus saves no `written` copy for a Pronto NG.

For a `.pcf` file, the window also tells you when the file lacks pages that the remote needs at its start. Without a page in the home device, the remote starts with a blank screen. Without system pages, it shows no status bar and no menus, and on an RU960 a touch on the screen can do nothing. A new file from **File › New** has no system pages.

### The result over USB is not known

When the work fails after the erase started, the remote can be without a usable configuration. Prontosaurus does not try again by itself. The window shows where the backup is.

1. Leave the battery in. On an RU960, do not press RESET.
2. Wait one minute. An RU960 can erase a part of its memory again in that time.
3. Select **Send Again…**. This starts the same work with the same file, and asks all the questions again.

If you closed the window, choose **Remote › Write…** or **Remote › Restore…** and the same file again.

After a write, you can also send the backup from before the write. Select **Close**, choose **Remote › Restore…**, and choose the backup that the window named.

### The colour remote does not start

This is only for a colour model. For a grey one, see [The RU960 does not start](#the-ru960-does-not-start).

When a colour model gives no answer, the window also shows **Remote Does Not Start…**. Use it only when the remote does not start any more, because it erases the configuration in the remote. Nobody has tested it with a real remote.

1. Disconnect the USB cable, and take the battery out of the remote.
2. Put the battery back.
3. Connect the USB cable. Connect no other Pronto NG.
4. Select **Start Countdown**, and wait 20 seconds. Do not touch the remote. If the remote starts, select **Cancel**, because it needs no clearing.
5. Select **Clear Configuration**.
6. Take the battery out, then put it back. Wait until the remote has started.
7. Select **Restore…** to send the backup. After a [write](#write-to-a-pronto-ng-over-usb), the button is **Send Again…**, and it sends the file.

When the window says that the remote started, nothing was erased. Leave out step 6, and continue with step 7.

### The RU960 does not start

1. Wait one minute with the battery in, then try **Send Again…**.
2. When the remote still gives no answer, use the Philips firmware updater for the RU960 on a Windows computer. The user guide of the TSU3000 gives the same advice for a blank screen: send the configuration again, then the firmware. The updater can ask you to press the RESET button. It replaces the configuration with one from Philips.
3. When the remote starts again, restore your backup with Prontosaurus.

We have not tested these steps with a real remote. Prontosaurus does not include the updater, and it does not write firmware.

## Learn a code with a Pronto NG

A grey Pronto NG (RU950, RU960, TSU3000 or TSU3500) can receive the signal of another remote while it is connected over USB. Prontosaurus then puts the code in the open file. The configuration in the Pronto does not change.

> [!NOTE]
> This is 🧪, and not tested with a real remote. A colour Pronto NG cannot learn a code this way yet.

1. Connect the Pronto to the computer with its USB cable, and turn it on.
2. Open your file. It can be a Classic or a Pronto NG file, for any model.
3. Select the button or the hard key, then choose **Add IR code** under **Actions**. To replace a code, select its action in the list.
4. At **Learn with**, select **Pronto NG over USB…**, choose the remote, and select **Learn**.
5. When the window tells you, point the other remote at the Pronto and press the button to learn.

Prontosaurus waits for the signal for one minute. **Cancel** stops only the wait of Prontosaurus, because no command stops the remote.

Some remotes alternate between two signals, one for each press. A Pronto NG file keeps both signals. A Classic file holds only one, so Prontosaurus can refuse such a code there. Learn it on the Classic remote itself.

## Access to a Pronto NG

Linux needs a rule that gives you access to the remote. Without the rule, the window says "You do not have permission to use" and the path of the remote.

| System | What to do |
| --- | --- |
| Debian, Ubuntu, Fedora, openSUSE, Arch Linux | The package of Prontosaurus installs the rule. |
| NixOS | Add the package to `services.udev.packages`, as below. |
| Flatpak, or a build of your own | Install the rule yourself, as below. |

After the rule is there, disconnect the remote and connect it again.

On NixOS, add this to your configuration, where `prontosaurus` is the input of your flake for this repository. Then rebuild:

```nix
services.udev.packages = [
  inputs.prontosaurus.packages.${pkgs.stdenv.hostPlatform.system}.default
];
```

Do not use `services.udev.extraRules` for this rule. NixOS puts those rules in a file that comes too late.

A Flatpak cannot install a rule on your computer. Run these commands in a terminal outside the Flatpak:

```sh
curl -LO https://raw.githubusercontent.com/wimpysworld/Prontosaurus/main/packaging/70-prontosaurus.rules
sudo install -D -m 644 70-prontosaurus.rules /etc/udev/rules.d/70-prontosaurus.rules
```

## When it does not work

### No permission for the port

This is about a serial port. For a USB remote, see [Access to a Pronto NG](#access-to-a-pronto-ng).

On Linux, only the members of a group can use a serial port. The window names the group. On Debian, Ubuntu and Fedora it is `dialout`, and on Arch Linux it is `uucp`. Add yourself to the group, then log out and log in again:

```sh
sudo usermod -aG dialout "$USER"
```

On NixOS, add the group to your account in the configuration instead, then rebuild:

```nix
users.users.NAME.extraGroups = [ "dialout" ];
```

### The adapter is not in the list

Connect the adapter again and select **List Again**. On Linux, `sudo dmesg` shows whether the computer found it. The program `brltty` for Braille displays can take an adapter away. If you do not use a Braille display, remove `brltty`.

### The remote does not answer

Try these in this order:

1. Pull the cable out of the remote, then push it in quickly and fully.
2. Touch the screen, so that the remote is on, and try again.
3. Select another port.
4. Hold the left and the right button of the remote while you push the cable in, then try again. This starts another mode of the remote that also accepts commands.
5. Try another adapter.

### Report a fault

Choose **Remote › Save Log…** and attach the log to an [issue](https://github.com/wimpysworld/Prontosaurus/issues). The log holds the port, the commands, the replies, times and counts. For a USB remote, it also holds the USB description of the connection, but not the serial number. It holds nothing from your configuration except its size, its place and its date. For a backup of a Pronto NG, it also holds the firmware version and the name of the backup file. After **Learn**, it also holds the learned code. Do not attach the backup.
