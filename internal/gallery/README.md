# Gallery artwork

`set.json` holds the gallery set “Prontosaurus”, with 30 items for each of the three screens: 4 greys, 16 greys and colour. The sets of Philips have [their own page](philips/README.md).

- **Author:** The Prontosaurus contributors
- **Licence:** [Blue Oak Model License 1.0.0](https://blueoakcouncil.org/license/1.0.0) (`BlueOak-1.0.0`)
- **Vendor material:** none

## How the set was made

Each glyph is a pixel mask that was made for Prontosaurus from a blank grid. A throwaway program drew each mask in the three palettes and wrote `set.json`. The program is not in the repository.

Nobody opened, traced or copied a vendor image, a screenshot of a vendor editor, a channel logo, a brand mark or an icon font. The letters of Input, OK and Menu are pixel masks too, so the set uses no font.

## Items

| Category | Items |
|---|---|
| Power and source | Power, Input |
| Volume and channel | Volume up, Volume down, Mute, Channel up, Channel down |
| Navigation | Up, Down, Left, Right, OK, Menu, Back |
| Playback | Play, Pause, Stop, Rewind, Fast forward, Previous, Next, Record |
| Plain buttons | Small, Wide |
| Frames | Group box, Title bar |
| Symbols | Power, Volume, Channel, Play |

| Item | Size in pixels |
|---|---|
| Button | 40 × 32 |
| Wide button | 80 × 32 |
| Group box | 140 × 80 |
| Title bar | 240 × 20 |
| Symbol | 24 × 24 |

A group box holds three buttons in a row and two rows, with 4 pixels between the buttons and 6 pixels around them.

## Style

A button is a flat key with round corners, an edge of 1 pixel and a lip of 2 pixels at the bottom. A pressed key is 2 pixels lower: the glyph moves down, the lip goes under the shadow of the top edge, and the light and dark tones change places.

- A line of a glyph is at least 2 pixels wide. No image has smoothing or dither.
- Each image is an opaque rectangle. The pixels outside the round corners are white, as the empty screen is.
- The glyph has a contrast of at least 4.5:1 with its key, in both states.
- Plain buttons have the label "Button" and the title bar has the label "Title", both at 10 points. The other items hide their label.

## Colours

Each image uses only the levels that its screen has, so the conversion to a remote changes no pixel.

| Screen | Levels | Key | Pressed key |
|---|---|---|---|
| 4 greys | 0, 80, 176, 255 | White face, lip 176, black edge and glyph | Face 80, black shadow, white glyph |
| 16 greys | Multiples of 17 | Face 221, lip 153, edge 51, black glyph | Face 68, shadow 17, black edge, white glyph |
| Colour | Multiples of 51 in red, green and blue | A pale face for each category, navy edge and glyph | Navy face, glyph in the pale colour |

The faces of the colour set:

| Category | Face | Lip |
|---|---|---|
| Power and source | `#FFCCCC` | `#CC9999` |
| Volume and channel | `#CCFFCC` | `#99CC99` |
| Navigation | `#CCCCFF` | `#9999CC` |
| Playback | `#FFFFCC` | `#CCCC99` |
| Plain buttons | `#FFFFFF` | `#CCCCCC` |

Navy is `#003366`. Two keys have red ink, and are red when pressed: Power (`#990000`) and Record (`#CC0000`). The symbols are navy, except Power (`#CC0000`) and Play (`#006633`). The line of a group box is `#336699`.
