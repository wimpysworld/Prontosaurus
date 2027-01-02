# RU940 and RU970 reference examples

The files in the parent directory are test data for a Classic (CCF) configuration:

- `ru940-example.ccf`: an RU940 configuration that Tonto's object model and writer produced.
- `ru940-example.expected.txt`: what Tonto's own reader finds in that file. An id such as `Icon#1@76` is one object at file offset 76, and a repeated id is the same object.
- `ru940-invalid-dangling-icon.ccf`: the same file with one defect. The active unselected icon pointer of button `Play`, at offset 1316, is 65536 and the file has 1858 bytes. The CRC is correct for the changed bytes, so a reader must report the pointer and not the CRC.

- `ru970-example.ccf`: an RU970 configuration in colour, also from Tonto. The devices have the extender values 0, 1 and 7, and the RF channel value is 2. Two buttons share each 256-colour image, one button has a grey image, one frame has background bytes that differ, and two infrared codes have a prefix that is not zero.
- `ru970-example.expected.txt`: what Tonto's own reader finds in that file. For a colour image, `pixels.sha256` covers one palette index for each pixel, which is the first index with the colour that Tonto shows.

Expected values come from Tonto, never from the Go reader. Run `./build.sh` to author the examples again and compare them with the committed files, and `./dump.sh <file.ccf>` to print Tonto's reading of any Classic file. Both need Nix and a network connection. `build.sh` clones [Tonto](https://github.com/stewartoallen/tonto) at `be1657a50dec084be4e736be08d8ca980be46cc5` and compiles it without its serial code. Neither script opens a port or a display.

## Rights

Prontosaurus wrote the labels, bitmaps, layout and infrared codes. Clause 6 of Tonto's Clarified Artistic License says that files produced as output "do not automatically fall under the copyright of this Package, but belong to whoever generated them". No Tonto source or compiled class is in this repository.

## Differences: `ccf-schema.txt` against the Java source

"Real file" means that the archive file confirms the statement. "Code only" means that only the Java source supports it.

### Header

| Topic | Schema | Java source | Use in Go |
| --- | --- | --- | --- |
| Length of the grey header with timers | `reserved4` is N2 at 72, so 74 bytes | `CCFHeader.gray_timers` has N4, so 76 bytes | 74. Real file: the first icon starts at 74. Accept 76 because Tonto writes it. |
| Grey header without timers, after `attributes` | `reserved4`, then `macroPanel` | `CCFHeader` has `macroPanel`, then `_reserve_4`. `CCFHeaderAttr`, which is unused, agrees with the schema. | `macroPanel` at 64, then 2 bytes, so 70 bytes. Files of ProntoEdit with the codes `0x00000001` and `0x00060001` (TSU2000) have it, and their first record starts at 70. |
| Header selection | Prose says `version1` and `version2`, which are not fields | `preDecode` reads `capability` at 36 and `attrPos` at 44. 64 selects the timer header. Any other value selects the header without timers. | Use `attrPos` |
| RU940 header | Listed under both grey headers | The writer always sets `attrPos` to 64 | Write 64 |
| Capability bits | "bit 1 timers, bit 2 UDB, bit 16 always set, bit 24 colour, bit 25, bit 27" | Timers `1<<17`, UDB `1<<18`, always set `1<<0`, colour `1<<8`, `1<<9`, Marantz `1<<11` | Java values. The schema counts with the two 16-bit halves swapped. |
| Attributes | Bit 1 configuration read only, bit 2 home read only | The same, zero-based (`0x02`, `0x04`), plus bit 0 factory CCF (`0x01`) | Java values |
| `crc1Pos`, `crc2Pos` | No description | Both are the CRC offset. The file length is that offset plus 2. | Require both to match the length, but accept and keep 0 in `crc1Pos`. The [transfer that H. Majoor published](https://majority.nl/files/pronto.pdf) of an RU890 file has 0 there, and so has a transfer from a real RU940. That RU940 also left out the checksum: it reported and sent only the bytes before it. |
| Date | Not described | Local time with no zone. Month is 1 to 12. The comment "day of week" is wrong. | Day of the month |
| `reserved2`, `reserved3` | Unused | CUSTOM model only: transparent colour and screen size | Preserve |

After a load, `postDecode` calls `setCapability`. That call sets `attrPos` to 64, clears `_reserve_4`, and removes every attribute bit above bit 2. The dump shows the values after this change. For a file without the timer header, read `attrPos` from the hex dump, not from the dump output.

### CRC and file end

- The schema omits the algorithm. `CRC16.java` uses polynomial `0x1021`, initial value 0, most significant bit first, with no reflection and no final XOR. The common name is CRC-16/XMODEM.
- It covers bytes 0 to `crc1Pos - 1`, including the header and the pad byte. It is stored big-endian. Real file.
- When the content length is odd, one pad byte comes before the CRC. Tonto writes `0x00`. The real file has `0xff`. Accept any value.
- Tonto never compares the CRC on load. It logs a difference between `crc1Pos` and `crc2Pos` only at debug level 1.

### Compressed files

- The schema omits a container. When offset 8 holds `MLZO` (`0x4d4c5a4f`), `CCFNodeState.checkLZO` decompresses first. Code only.
- Layout: N4 block size, N4 decompressed length, N4 magic. Then, for each block, N4 compressed length and LZO1X data, padded to 4 bytes. A length of 0 or less ends the list.
- Detect this magic and give a clear "compressed CCF" diagnostic if Go does not support it.

### Pointers and alignment

- Every pointer is absolute from byte 0, 4 bytes, big-endian. 0 is null. Real file.
- In a `Z*` field, Tonto treats a pointer with the high bit set as null, with no log. The high bit has a meaning only in the panel name pointer.
- Tonto accepts a pointer when it is above 0, not below `attrPos`, and below the file length. It does not check that a record fits before the end of the file.
- There is no padding between records. Strings, action lists, frames, panels and devices start at odd offsets in the real file. All icons, IR codes and buttons start at even offsets in the real file and in the example. Tonto does not enforce this, and one file cannot prove a device rule.
- The format has no type tags. The type of a record comes only from the field that points to it. Tonto does not detect one offset that is used as two types.
- Next-pointer lists have no cycle check in Tonto. Go needs one.

### Strings

- One length byte, then that many bytes. No terminator. The maximum is 255.
- The Tonto writer does not check the length. A longer string gets a truncated length byte and corrupts the read.
- Tonto maps each byte to the same Unicode code point (Latin-1) and drops the high byte on write. The schema names no encoding. The real file contains `0xea` for "ê", and it also contains `0x81`, `0x83` and `0x90`, which are probably symbols in the device font. Preserve raw bytes.
- Tonto turns a null panel name into an empty string, because it reads a string at offset 0. Other null names stay null.
- Equal strings share one record.

### Panels, frames and children

- The schema text for `CCFChild.type` says "0=frame and 1=panel". `CCFChild.java` has 1 = **button**. Real file.
- Hidden panels: the high bit of `namePos`. Both sources agree. The real file has 6 hidden panels.
- `count1` and `count2` are single bytes, so the limit is 255. Tonto writes a larger count modulo 256.
- When the counts differ, Tonto uses the smaller count with a maximum of 10. A correct reader reports an error.
- Child positions are relative to the containing panel or frame. Tonto reads N2 values as signed, except icon size and type.
- Later children draw on top (`CCFChild.raise` moves a child towards the end). Preserve the order.
- The colour frame has `N3 reserved` and `N1 textOpt` in Java, and `N4 reserved` in the schema. The bytes are the same. RU940 is not affected.

### Devices

- The schema counts device attribute bits from 1. Java values are read only `0x01`, separator `0x20` and template `0x40`. Java adds timer group `0x02` and needs programming `0x10`. The real file has one device with `0x02`.
- The RU940 device record is 65 bytes. Key order is Left, Right, Vol-, Vol+, Chan-, Chan+, Mute. Only Left and Right have names.
- The Marantz record differs. The schema has `attributes`, `rfExtender` and `reserved2` after `reserved1`. Java has a second N4 reserved field there, and puts the three fields after `firstPanel`. Unresolved, and outside RU940.
- Java has a fourth record, `custom`, that the schema omits.

### Buttons, fonts and colours

- The RU940 button record is 38 bytes. State order is inactive unselected, inactive selected, active unselected, active selected.
- Active means that the action list is not empty.
- Font values, which the schema omits: 0 none, 1 = 8 pt, 2 = 10, 3 = 12, 4 = 14, 5 = 16, 6 = 18.
- A grey colour byte is `BG BG BG FG` in two-bit pairs. Both sources agree. Java reads the background only from bits 2 and 3 and writes three equal pairs.
- The real file has 32 frames with colour `0x68`, where the three background pairs differ. Preserve the raw byte until the user edits the colour.
- Levels are 0 black, 1 dark grey, 2 light grey, 3 white. Tonto shows them as RGB 0, 80, 176 and 255.

### Images

| Topic | Schema | Java source or real file |
| --- | --- | --- |
| Bit numbers of `type` | Bit 0 grey, 2-3 foreground, 4-5 background, 7 compressed, 8 colour | `0x0100` four levels, `0x0600` foreground, `0x1800` background, `0x8000` compressed. 256 colours is `0x0701`. |
| `size` | N2 | Includes its own 8-byte header. Unsigned, so the maximum data is 65,527 bytes. |
| Row padding, four levels | "Padded to the byte boundary" | Padded to a **16-bit** boundary. Real file: all 413 uncompressed four-level icons fit this rule, and 184 of them do not fit the byte rule. |
| Row padding, two levels | Byte boundary | Byte boundary. One extra byte makes the total data length even. Real file: widths 35 and 135. |
| Two-level bits | 1 = foreground | `load2Color` maps 1 to the **background** value. Real file: the drawings are negatives with the schema's meaning, so the reader follows Tonto. The example has no two-level icon. |
| Compressed run | High bit set, bits 2-6 are the count minus 4, colour in bits 0-1 | The same, 4 to 35 pixels. Tonto's encoder stops at 32. |
| Compressed literal | Three pixels in bits 5-4, 3-2 and 1-0 | The same. Bit 6 is ignored. |

- Pixel order is left to right, with the first pixel in the highest bits.
- Compressed data has no row padding, and runs continue across rows. A `0x00` byte pads odd data to an even length. Stop when width times height pixels are decoded.
- Tonto's decoder ignores a literal when 3 or fewer pixels remain, so it can lose the last pixels. The example ends in a run and is not affected. The Go decoder must keep them.
- Tonto limits width and height to 2000 on load.
- Colour icons can also be compressed in Java, which the schema denies. The CUSTOM model has an N4 size and gzip ARGB data. RU940 uses neither.

### Actions

- Each action is 9 bytes: N1 type, N4 `p1`, N4 `p2`. The schema's types 1 to 9 match Java. Java also has type 0, an empty action, which it writes for a missing timer action.
- For types 1, 4, 7 and 8, `p1` is 0. Real file: true for all 637 actions of types 1, 4 and 7.
- A special jump is a type 3 action with a value such as `0xcccccccc` in `p2`. Tonto tests only the low four bits of the first byte, so a real pointer such as `0x0b000000` would match. Test for the five exact values.
- On save, Tonto replaces the device pointer of a type 2 or 3 action when it is not the parent of the target. Report a mismatch in Go.
- On save, Tonto silently removes actions whose target is no longer in the configuration. Go must not lose data silently.
- The delay is N4 in milliseconds.
- There is no timeout field in this format.
- The macro editing panel (`macroPanel`) is not a macro. Macros are buttons in the devices of the `firstMacro` list.

### Timers

- Both sources agree on the 30-byte record. `Z1` means an inline record, which the schema legend omits.

### IR codes

- `size` includes its own 6-byte header, so the data length is `size - 6`. Tonto reads `size` as signed, so a value above 32,767 fails.
- The data is Pronto Hex as big-endian 16-bit words, with no other encoding.
- On UDB models (capability bit 18), 6 extra bytes come before the code. The schema omits this. RU940 does not have UDB, so there is no prefix.
- The schema describes a pair as an "off" time and an "on" time. Pronto Hex is on time first, then off time. This comes from the general Pronto Hex convention. Tonto's code does not state it. The example uses on, then off.
- The two sequence counts are numbers of pairs, so each sequence has count times 4 bytes. The schema says "* 2 for # bytes". `Pronto.java` reads count times 2 words.
- Schema "unknown" types `0x7000`, `0x8000` and `0x9000` are named RC7, RC8 and RC9 in Java. The real file uses `0x0000` (281), `0x6000` (38) and `0x5000` (1).

### Shared objects and rewriting

- Tonto keeps one object for each file offset, so equal pointers give the same object. This applies to icons, action lists, IR codes, buttons, panels, devices and strings.
- The writer emits each object once. It merges equal strings, but it does not merge equal icons or IR codes.
- On save, Tonto replaces the size of a button or frame with the size of its icon. In the real file this changed one button height from 34 to 37. Preserve the stored size in Go.

### Limits from `ProntoModel.java`

| Model | Capability | Memory (KiB) | Panel |
| --- | --- | --- | --- |
| RC5000 | `0x00000001` | 380 | 240x220 |
| RC5000i | `0x00000001` | 1404 | 240x220 |
| RC5200 | `0x00000a01` | 1220 | 240x270 |
| RC9200 | `0x00000b01` | 6900 | 240x270 |
| TS1000 | `0x00020001` | 380 | 240x220 |
| TSU2000 | `0x00060001` | 960 | 240x220 |
| TSU6000 | `0x00060301` | 5952 | 240x220 |
| RU890 | `0x00020001` | 380 | 240x220 |
| **RU940** | `0x00020001` | **1404** (1,437,696 bytes) | 240x220 |
| RU970 | `0x00060301` | 5667 | 240x220 |
| USR5 | `0x00060201` | 697 | 240x220 |
| RAV2000 | `0x00060001` | 444 | 240x220 |
| RAV2000Z | `0x00060001` | 772 | 240x220 |
| CUSTOM | `0x01020301` | 99999 | 240x320 |

Tonto checks the memory limit only on download to a remote, not on save. It does not check that objects fit inside the panel. `getModel()` returns the first match, so it calls an RU940 file "TS1000".

## Colour files

Nine real files for the TSU6000 and the RU970, which are not in this repository, disagree with Tonto here. The Go reader follows the files.

- The header without timers (`attrPos` 60) has 76 bytes. Tonto and the schema give 69. The place of the RF channel in it is unknown.
- The data of a `0x0701` image can be longer than width times height. The rows have no padding, and the extra bytes come after the last row.
- The three background bytes of a colour can differ.
- A special jump can have a device pointer in `p1`, where the schema has 0.
- Image type `0x1f00` occurs once, without data. No source explains it.

## Not verified

- No physical remote and no Philips editor has opened the examples.
- The sources disagree about the extender ID and the RF channel that each stored value selects.
- The palette comes only from Tonto. No Philips source confirms the indexes from 216.
- "Real file" above "Colour files", without another name, means one RU940 configuration from the Remote Central archive. It has no licence, so it is not in this repository.
