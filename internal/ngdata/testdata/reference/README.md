# Raw configuration data of a Pronto NG remote: reference examples

The files in the parent directory are test data for the raw data that Back Up saves:

- `grey-example.bin` and `colour-example.bin`: the same layout in the two forms. The grey one ends with the byte FF that Back Up adds.
- `grey-example.expected.txt` and `colour-example.expected.txt`: the devices, keys, pages, controls, actions and images that a conversion must give, and the number of records.

`build.py` writes the four files from one description. The expected text comes from that description, and never from the Go code. The script needs only the Python standard library:

```
python3 -I build.py ..
```

Prontosaurus wrote the labels, images and layout. The bytes of the infrared codes and the numbers of the code database are invented.

## Evidence

No vendor specification is public. Four kinds of evidence confirm a field. None of these files is in this repository.

- **Pairs**: backups of an RU960, a TSU7000 and an RU980, each with the PCF file of its layout. The RU980 has an older version of the layout, with two buttons fewer.
- **Factory**: the factory configurations of a TSU3000, an RU950, a TSU7000 and an RU980, each with the PCF file from the vendor.
- **Converter**: the output of the Philips converter for changed copies of the four factory PCF files, in both directions. It ran without a remote. Without a change, its output differs from the four factory configurations and from the TSU7000 backup only in the dates, the times, the check sum of the header and the bytes without a meaning.
- **Editor**: the data that the two Philips editors, ProntoEdit NG 3.1.3 and ProntoProEdit NG 2.1.8, sent to a simulated remote for real PCF files and for changed copies of an example. An editor writes its own XML file from its model, and gives this file to the converter.

A comparison of each converted file with its PCF file found no difference in a field below, except in the notes.

## Form

All numbers are little-endian. An offset has 32 bits and counts from the start of the root record. The offset 0 means that there is no record. A record starts at an even offset. A position is a signed 16-bit number, and the pairs have negative ones.

Colour data starts with a header of 0x38 bytes: `SEGHEAD`, its 8-bit sum, the tag `CF1` with FF up to 7 bytes, its 8-bit sum, a version, a date and a time, the header size at 0x2C, the total size at 0x2D, and the 16-bit sum of the first 0x35 bytes at 0x35. Grey data has no header.

| Record | Fields | Evidence |
| --- | --- | --- |
| Root, 0x40 bytes | 0x00 `PCCF`. 0x09 version, 2 for grey and 3 for colour. 0x0A 0x89AB. 0x0E product number, or 0 for a file without a product text. Offsets: 0x12 version record, 0x16 settings, 0x22 home device, 0x26 system device, 0x2A first device, 0x2E timers, 0x32 first template device. 0x3A size of the data. 0x3E mode, 1 for `ADVANCED` | Both. Template devices and the product number: factory. Another mode than 1: only the vendor converter |
| Version record | 0x14 the size again. 0x18 the date and 0x1C the time of the conversion, in the form of a timer | Both |
| Settings | 0x00 flags: bit 1 `CFReadOnly`, bit 15 `CFModified`. Bit 14 tells that the two margins at 4 and 6 are valid, and they are always 0 | Both. Bit 1: only the vendor converter |
| Device, 0x2C bytes | 0x00 bit 4 hidden. 0x02 height, width, y, x. 0x0A next device. 0x0E name. 0x16 action list. 0x1A first page. 0x1E number of keys, 0x20 their table. 0x24 code database | Both. Hidden and the action list: factory |
| Page, 0x1C bytes | 0x02 next page. 0x0B number of items, 0x0C their table. 0x14 name. 0x00 bit 3 hidden | Both. Hidden: converter |
| Button, panel, status field | See `layout` in `item.go`. The table of images follows the item, and that of a button always has two places. Flags in byte 0: bits 3 and 4 horizontal alignment, bits 5 and 6 vertical alignment, bit 7 a system function in place of the action list | Both. `BOTTOM`: only the vendor converter |
| Frame, 0x14 bytes | 0x02 y, x, height, width: always 0, 0, 320 and 240. 0x0A image, always 0. 0x0E number of items, 0x10 their table, which follows the frame, or 0 without items. An item can be a frame, and the page can have the same item too | Converter, for grey and colour, with changed copies and real files |
| Colour | Grey: a level from 0 to 15, and level x 17 in the PCF file. Colour: red, green, blue, 0 | Both. Levels 0, 1, 5, 10 and 15 |
| Key | Byte 0: the key ID and bit 7 for a system function. Firm key: 0x04 label, 0x08 action list. Hard key: 0x02 function in the code database, 0x04 action list. Disabled: bit 6 of byte 0 in colour, and the last 16-bit number of the record in grey | Both |
| Text | Length, 0x14, the bytes, 00 | Both |
| Action list | Number of actions, and the offset of their table. An empty list has its own offset there | Both |
| Code database | Type, a byte that is always 0, code set, brand, radio channel + 1, extender + 1. The last two are 0 without a value, so 0 and no value are different | Both. Channel and extender: converter, and always 0 in the pairs and the factory data |
| Timer | A table of 20 places of 0x20 bytes after 2 bytes, also in data without a timer. Bit 4 of byte 0 tells that a place is free. 0x02 start date, 0x06 start time, 0x0A stop time, 0x0E and 0x12 action lists, 0x18 end date, 0x1C name. A date is the year, and month x 64 + day. A time is the hour, and minute x 1024 + second x 16 | Factory, one timer that is not active and does not repeat. Hours and seconds: only the vendor converter |

The second byte of a record tells its kind.

The blocks of the data follow each other in the order of `block` in `encode.go`. The converter stores the records of a chain from the last to the first. With the date of the raw data, `Encode` gives the same bytes that the editors sent for two files of an RU960 and for eleven files of an RU980, except for bytes without a meaning: unused bits and bytes at the end of an image row, and one byte before the duration of an infrared code. That byte also differs between two transfers of one file.

The editors change a file before the conversion, so `Encode` does the same:

| Part | Rule | Evidence |
| --- | --- | --- |
| Product number and mode | 0, and 1 for `ADVANCED`. The editors do not read the two texts | Editor, grey and colour |
| `CFModified` | Always false. `CFReadOnly` stays | Editor, grey and colour |
| Device | The position 0, 0 and the size 240 x 320, also when the file has others | Editor, grey and colour |
| Name | `System` for the system device and `Home` for the home device | Editor. The home device: only colour |
| First device | A file with only the system and the home device has the offset 0 | Editor, colour |
| Images | One copy of the images with an equal file and an equal transparency | Editor, grey and colour |
| Transparency of a button, only colour | The two images have that of the normal image. If this is `NoTransparency`, they have that of the pressed image. A button with only a pressed image has `AlphaTransparency` | Editor, colour, with each pair of a PNG or BMP image and the first three settings. For grey, `Encode` keeps the setting of each image: a real RU960 has a button with the transparent levels 4 and 0, each that of the first pixel. The code of the grey editor also shares the setting, but no recording has a file with two settings |
| `AlphaTransparency` of a BMP image | The same data as `NoTransparency`, but no merge with such an image. An opaque PNG image keeps the setting | Editor, colour. Not known for grey, so `Encode` refuses it |

The editors also make changes that `Encode` does not make:

- A button, a panel or a status field with an image gets the size of the image.
- A device gets the hard and firm keys that the file does not have, and a system device gets the system pages of the editor.
- The colour editor stops with an error, and sends nothing, when two lists have the same action, or two owners have the same list.

| Action | Value | Evidence |
| --- | --- | --- |
| 0x05 button link, 0x0A jump | Offset of the offsets of a device and of a button or a page | Both |
| 0x06 key link | Offset of the offset of a device, and a key ID | Factory |
| 0x07 delay | Milliseconds | Both |
| 0x30 infrared code | Offset of the offset of a name, a repeat value, a length and the bytes. The repeat value 0 is `WhilePressed`. With 0x8000, the action has 4 more bytes, and the last two are the duration in milliseconds | Both. The duration: pairs, 7 codes in each, all with 2000 |
| 0x31 code of the device | The repeat value 0 | Factory |
| 0x33 code of another database | Offset of a function, a repeat value 0 and the offset of a code database | Factory |

An image has 0x1800, the low 16 bits of its size without 4 bytes, `BM`, 100, the width, the height, the bytes in a row, the form, the number of colours, the transparent colour + 1, the palette and the rows from the top. The form has the bits of a pixel, 0x40 when the colour of the first pixel is transparent, and 0x80 for an alpha value.

| Bits | Pixel | Evidence |
| --- | --- | --- |
| 1, 2, 4 | Index into the palette | Both, for grey and colour |
| 8, and 8 with alpha | Index into the palette | Factory, colour |
| 16 | 5, 6 and 5 bits for red, green and blue | Factory, colour |
| 24 with alpha | The same, and 8 bits for alpha | Both, colour |

The place of the transparent colour tells the setting of an image with 0x80: 1 or 0xFFFF for `AlphaTransparency`, and 0 for `NoTransparency`. An image with 0x40 has `UpperLeftTransparency`, also with 0x80. Its transparent colour is the place of the first pixel in the palette + 1, or the 16 bits of its colour when the image has no palette.

The number in `TransparentColorIndex` is the grey level of the transparent colour, and not its index.

## Notes

- In an emulator, the firmware of an RU960 and an RU980 shows the third page of the system device behind each page, also when it is hidden. Without a third page, the screen behind a page is white. An RU980 draws only each second line of a button without a function.
- The actions, the label and the system function of a disabled key are in the data. The vendor converter leaves them out, and so does Prontosaurus. In the factory PCF files, these keys have an empty action list.
- The converter disables a key without a system function, an action or a label, when the system device has a key with the same ID that has a system function or an action list. It then stores a copy of what the key of the system device does. A firm key also gets a copy of its label. All pairs confirm this, so `Encode` restores what `Convert` leaves out.
- Some grey images have a transparent colour without 0x40 where the PCF file of the pair has `UpperLeftTransparency`. The converter gives this form to each image that needs 16 greys. The conversion gives `TransparentColorIndex`, which makes the same pixels transparent.
- Some grey images of the factory configurations have fewer greys than their PCF files. They differ by at most 51 of 255. The converter spreads the error of each pixel to its neighbours, as `dither` does.
- The converter gives the form with alpha values to each PNG image of a colour file with `NoTransparency` or `UpperLeftTransparency`, also when all its pixels are opaque or the PNG file has no alpha channel. Evidence: converter, with the 12 such images with `NoTransparency` of six real files, with one image with `UpperLeftTransparency` in each of five others, and with small images that we made with a palette, with RGB and with RGBA. The converter makes a greyscale PNG image completely transparent, and `Encode` keeps its picture. All image records of the six files, and the image in each of the five others, agree with `Encode`. No output shows a PNG image in a grey file, so `Encode` refuses one that is not opaque.
- The palette of such a PNG image has the order of the pixels. When all pixels are completely transparent, and their colours are in the 2, 4 or 16 evenly spaced greys, the palette holds all these greys. The five images with `UpperLeftTransparency` confirm this. In an emulator, the firmware of an RU980 draws the forms 0xC8 and 0xD8 without their alpha values, and hides each pixel with the colour of the first one.
- An image with 5 or 6 bits for each colour differs by at most 7 of 255 from the original.
- Two bytes before the duration of an infrared code have no known meaning. The converter always writes 0 in the first one, and the second one differs between codes with the same PCF text.
- No real PCF file gives a frame a position, a size or an image, so both directions refuse them. The converter would store them. It drops an alignment and a name of a frame, and keeps only the low 8 bits of the number of items, so `Encode` refuses these too.
- The converter stores the items of a frame before the frame. It stores an item again each time that it meets it, and all offsets go to the last copy. `Encode` stores one copy, so its data can be smaller.
- The converter also stores a text, a code database, an action list and an action again for each of its users, and so does `Encode`. Evidence: converter, with an example file that has shared records.
- The largest configuration is 0x240000 bytes for a TSU3000 and a TSU3500, and 0x210000 for an RU950 and an RU960, from their firmware. One RU980 reported 29,491,144 bytes without the header. The size is not known for a TSU7000, a TSU7500 and an RU990.
