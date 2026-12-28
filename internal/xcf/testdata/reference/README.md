# Pronto Professional reference example

The files in the parent directory are test data for a Pronto Professional (XCF) configuration:

- `xcf-example.xcf`: a configuration for type `9600`, version 6.1.
- `xcf-example.expected.txt`: its records in file order.

`build.py` writes both files from one description. The expected text comes from that description, and never from the Go reader. The script needs only the Python standard library:

```
python3 -I build.py ..
```

Prontosaurus wrote the names, scripts, library, codes, colours, images and layout. The code words are invented and are not a valid signal. The network name `example-network` and the password `example-password` are invented too.

## Expected text

- Text is in double quotes with the escapes of JSON. The Go verb `%+q` writes the same form for the text in this example.
- A line shows a reference as the name of its target, and an image as its id. Two spaces of indent mark each level.
- `colours` gives the background, then the pressed background of a button or a firm key, then the text.
- `own` marks a hard key with `NoPunchThrough`. `linked` marks a button with `HardKeyLinkEnabled` set to `True`.
- An absent value has no text. A `script` line is present when the script or its name has content.
- There is no line for `ControlPanelSettings`, so no test prints a password.

## Source of each structure

No vendor specification of the format is public. Each structure below follows real files of version 6.1. Those files have no licence, so they are not in this repository. The numbers refer to 32 distinct files.

| Structure | Real files that show it |
| --- | --- |
| UTF-8, CRLF and two spaces of indent between elements, no line end after the root | All 32 |
| Archive comment with `Type`, `Version`, `MyDb` and `Comments` | All 32 |
| `Images`, `Extenders`, `Devices` and `Activities`, in this order | 18. The others leave out `Extenders`, `Devices` or both |
| `ExtenderId` with the `Id` attribute of an extender, not its `ExtenderID` | All 16 files with such a reference |
| Protected code: `Protected`, and a code that starts with `eecf` | 19 files. The rest of the code here is invented |
| Serial function | One file |
| Library in `Libraries/`, listed in `Includes` | All 14 files that list a library |
| `ChannelMacro` | Four files |
| `HardKey` record with `NoPunchThrough` before each `FirmKey` record, with the same ids | All files with a firm key. The vendor editors drop a firm key without it |
| `ProntoType`, `HardKeyLinkEnabled`, `KeyId` | The 15 files from version 3 of the editor |
| Linked button with a copy of the action list of its key, with the same `Id` | The two files for the TSW9500 |
| `]]>` in a script as `]]]]><![CDATA[>` | None. The form comes from an analysis of the vendor editor |

The example differs from real files in three ways. It has no `Home` activity, fewer keys, and a linked button in a file that is not for a TSW9500.
