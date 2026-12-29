Read the configuration of a Classic Pronto over a serial port or a USB to serial adapter, and keep it as a backup.

> [!IMPORTANT]
> This function is experimental. Nobody has tested it with a real remote. It only reads, and it does not change the remote.

## Which remotes work

The function is made for the six Classic models: TS1000, TSU2000, TSU6000, RU890, RU940 and RU970. The published description of their protocol comes from one RU890.

The other models do not work:

- ProntoNEO models have a serial cable too, but their protocol is not known.
- Pronto NG and Professional models connect with USB, and iPronto models connect with Wi-Fi. A USB to serial adapter cannot reach them.

## Before you start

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

## When it does not work

### No permission for the port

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

Choose **Remote › Save Log…** and attach the log to an [issue](https://github.com/wimpysworld/Prontosaurus/issues). The log holds the port, the commands, the replies, times and counts. It holds nothing from your configuration except its size and its date. Do not attach the backup.
