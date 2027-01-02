# Pronto NG reference example

The files in the parent directory are test data for a Pronto NG (PCF) configuration:

- `ng-example.pcf`: a configuration with the comment `Type:007`, `Version:003.001`.
- `ng-example.expected.txt`: its devices, controls, actions and images, in the order of the pages.

`build.py` writes both files from one description. The expected text comes from that description, and never from the Go reader. The script needs only the Python standard library:

```
python3 -I build.py ..
```

Prontosaurus wrote the labels, images and layout.

## Source of each structure

No vendor specification of the format is public. Each structure below follows real PCF files from the Remote Central archive. Those files have no licence, so they are not in this repository.

| Structure | Real files that show it |
| --- | --- |
| 25-byte archive comment, `ConfigEdit.xml` first, deflate, no directory entries | All six files that we examined |
| Leading slash in member names | The four files with version `003.001` |
| Tables, their order, and references by `id` | All six files |
| Gaps in the ids | The files with version `001.000` and `003.000`, and two others |
| `\xNN` escapes in strings | All six files |
| Position, size, colour and font as direct text | The five files with versions `003.000` and `003.001` |
| Frame with item references. The page also lists each of these items, before the frame | The three files that have frames |
| `ChannelID` and `ExtenderID` | Four files, always with the value 0 |
| PNG with `AlphaTransparency`, 24-bit BMP with `NoTransparency` | The colour files |
| IR `Code` form: a decimal count, then that number of hexadecimal bytes | All six files |

The bytes in the example `Code` are invented and are not a valid signal. The example has fewer keys for each device than the 17 that a real file has.

No action and no action list of the example has two users. ProntoProEdit NG writes a shared record once for each user, all with the same id, and its converter then stops with an access violation. Real files can have shared records, and Prontosaurus keeps them, but an edit must not make new ones.

# ProntoNEO reference example

`neo-example.ncf` is test data for a ProntoNEO (NCF) configuration, with the comment `Type:002`, `Version:001.000`. `neo.py` writes it, and needs only the Python standard library:

```
python3 -I neo.py ..
```

Prontosaurus wrote the labels, images and layout. The bytes of the learned code and the numbers of the code database are invented. Each structure follows real NCF files, which are not in this repository, with these exceptions:

| Structure | Source |
| --- | --- |
| Action `0D33` | The vendor editor can write it. No real file has one |
| Action `0DFF` | Invented, to test that an unknown action keeps its bytes |

# iPronto reference example

`ipronto-example.icf` is test data for an iPronto (ICF) configuration, with the comment `Type:004`, `Version:003.100`. `ipronto.py` writes it, and needs only the Python standard library:

```
python3 -I ipronto.py ..
```

Prontosaurus wrote the labels, images and layout. The network name `example-extender` and the numbers of the code database are invented. Each structure follows real ICF files, which are not in this repository, with this exception:

| Structure | Source |
| --- | --- |
| Elements `glow` and `hint` of the button "Power" | Invented, to test that unknown elements keep their bytes and their places |

A new device gets the code settings `2328` (code set), `d` (type) and `15b` (brand). These are the initial values in the program code of iProntoEdit 2.6.3, and it writes them for the home device of a new file. In 11 real files, 80 of the 146 devices other than the home device have all three. No iPronto was available to test what the remote does with them.

# Version 4.1 reference example

`pro41-example.xcf` is test data for a Pronto Professional (XCF) configuration of version 4.1, with the comment `Type:9600`, `Version:004.001`. `pro41.py` writes it, and needs only the Python standard library:

```
python3 -I pro41.py ..
```

Prontosaurus wrote the names, the labels, the image, the script and the layout. The infrared codes, the numbers of the code database, the network name and the Wi-Fi key are invented. Each structure follows real files of this version, which are not in this repository, with these exceptions:

| Structure | Source |
| --- | --- |
| A value in `HexKey` | Invented, to test the warning. The element is empty in every real file |
| Two keys in each device | A real file has 22 to 26 |
