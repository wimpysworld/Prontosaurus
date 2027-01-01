# Philips screen fonts

Philips used these three fonts in its editors. The licence of Prontosaurus does not cover them, or the two files that `make.py` makes from them. The maintainer approved them for this repository, because Philips stopped the products and the software long ago, and a page must look the same here as on the remote.

| File | Origin | Notice in the file |
|---|---|---|
| `Pronto.ttf` | ProntoEdit 4.0.5 | "Philips Screen Font Bold - Pronto", version 1.2, August 1999, Monotype, all rights reserved |
| `PRONTONE.FON` | ProntoEdit NG 3.1.3 | "Philips N.V." and "Royal Philips Electronics. v 1.1" |
| `ProntoMaestro.ttf` | ProntoEdit Professional 3.0.23 | "Copyright © 2001, Fsm plus. All rights reserved.", version 001.005 |
| `classic.fnt` | The pixels of `Pronto.ttf` at six sizes, for Classic models | |
| `page.fnt` | The seven sizes of `PRONTONE.FON`, for Pronto NG, ProntoNEO and iPronto models | |

The program contains `classic.fnt`, `page.fnt` and `ProntoMaestro.ttf`. To make the first two again, run `python3 make.py` with Pillow.

## Sizes

- **Classic:** the height of a letter in pixels is the points x 96 / 72, rounded down. The width of each letter equals the one in the `hdmx` table of the font. The `ProntoEmulator.exe` of ProntoEdit 4.0.5 uses this rule, and it draws without smoothing.
- **Pages:** the font has the sizes 7, 9, 11, 13, 15, 17 and 19. At 96 dots per inch, Windows selects them for the sizes 8, 10, 12, 14, 16, 18 and 20 of a file.
- **Professional:** `ProntoMaestro.ttf` has an outline for each letter, so it has all sizes. The other models also use it for a size that their own font lacks.

## Symbols

Each byte of a label is a code of the font, so a symbol has a code of its own. The codes 0x7F to 0xBF hold most symbols, and others are between the accented letters, such as 0xC9 for Enter. Size 8 of `PRONTONE.FON` has no symbols, and shows a box. `ProntoMaestro.ttf` has the same symbols at 0xF000 plus the code.
