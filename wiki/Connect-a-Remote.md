Back up a Classic Pronto over a serial port or a USB to serial adapter, and write a changed configuration to it. On Linux, you can also identify a Pronto NG over USB.

> [!IMPORTANT]
> These functions are experimental. Nobody has tested them with a real remote. **Identify** and **Back Up** only read. **Write** replaces the whole configuration, and a write that fails can leave the remote without a usable one.

## Which remotes it is made for

**Identify**, **Back Up** and **Write** are made for the six Classic models: TS1000, TSU2000, TSU6000, RU890, RU940 and RU970. The published description of their protocol comes from one RU890.

On Linux, **Identify** is also made for the eight Pronto NG models with USB: TSU3000, TSU3500, TSU7000, TSU7500, RU950, RU960, RU980 and RU990. Prontosaurus cannot back up or write a Pronto NG yet. See [Identify a Pronto NG over USB](#identify-a-pronto-ng-over-usb).

The other models do not work:

- ProntoNEO models have a serial cable too, but their protocol is not known.
- Professional models connect with USB, and iPronto models connect with Wi-Fi. A USB to serial adapter cannot reach them.

## Before you start with a Classic remote

You need the serial cable of the remote. If your computer has no serial port, you also need a USB to serial adapter. The [Remote Central FAQ](https://www.remotecentral.com/pronto/pfaq-b3.htm) shows how to make a cable, and reports that not every adapter works.

1. Connect the adapter to the computer and the cable to the adapter.
2. Turn the remote on.
3. Push the cable into the remote quickly and fully. The Remote Central FAQ reports that a slow push can give a bad connection.
4. Close other programs that use the port.

## Back up the remote

1. Choose **Remote › Identify…** and choose the port. The list shows the name of a USB adapter when the computer gives one. You can also type the path of a port, such as `/dev/ttyUSB0`.
2. Select **Identify**. The window shows the models that match, the size of the configuration, and its date.
3. Choose **Remote › Back Up…**, select **Back Up…**, and choose a file name. A full RU940 takes about two minutes.
4. Select **Open** to look at the configuration.

Keep the first backup, and make your changes in a copy.

When the copy stops or is damaged, Prontosaurus tries again, three times at most. A copy that is not complete never replaces a file.

## Write to the remote

First identify the remote and back it up. When both work, try a write.

1. Open the configuration for this remote and save your changes. **Remote › Write…** is off while the file has changes, or when it is not a Classic file.
2. Put new batteries in the remote, or charge it. Do not let the computer go to sleep.
3. Choose **Remote › Write…**, then choose the port and the model.
4. Select **Back Up and Continue…** and choose a new name for the backup. Prontosaurus reads the remote two times, and compares the copies.
5. Check the model, the port and both configurations in the question. Up to here, **Cancel** stops the work and the remote does not change.
6. Select **Write to the** model. Nothing can stop the write after this. Do not touch the cable, the remote or the computer until the window shows the result.

Prontosaurus refuses the write when the capability code of the remote does not match the file, or when the file is too large for the model. The TS1000, RU890 and RU940 give the same code, so check the model yourself.

### The result of the write is not known

When the remote does not confirm the write, Prontosaurus cannot tell what the remote holds. It does not try again.

1. Do not remove the batteries.
2. Wait one minute, then look at the remote.
3. If the remote works, back it up again and compare the copy with the file that you sent.
4. If the remote does not work, select **Restore the Backup…**. After you closed the window, open the backup and choose **Remote › Write…**, where **Restore the Backup…** stays available until you close Prontosaurus.

If the remote does not answer, see [The remote does not answer](#the-remote-does-not-answer).

## Identify a Pronto NG over USB

This needs Linux and the USB cable of the remote. It only asks questions, and it changes nothing on the remote.

1. Give your account [access to the remote](#access-to-a-pronto-ng). You do this one time.
2. Turn the remote on and connect its USB cable to the computer.
3. Close other programs that use the remote, such as a virtual machine with a Philips editor.
4. Choose **Remote › Identify…**. The USB remotes are at the top of the list. The list shows the kind of screen, because only the remote itself knows its model.
5. Choose the remote and select **Identify**. The window shows the model, a battery number, and the size of the configuration. For a colour model, it also shows the start address of the configuration.

Nobody knows the scale of the battery number yet, so it is not a percentage.

Nobody has seen a real reply of these remotes yet. Please choose **Remote › Save Log…** and [send the log](#report-a-fault), also when the function works.

### Access to a Pronto NG

Linux needs a rule that gives you access to the remote. Without the rule, the window says "You do not have permission to use" and the path of the remote.

| System | What to do |
| --- | --- |
| Debian, Ubuntu, Fedora, Arch Linux | The package of Prontosaurus installs the rule. |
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

Choose **Remote › Save Log…** and attach the log to an [issue](https://github.com/wimpysworld/Prontosaurus/issues). The log holds the port, the commands, the replies, times and counts. For a USB remote, it also holds the USB description of the connection, but not the serial number. It holds nothing from your configuration except its size, its place and its date. Do not attach the backup.
