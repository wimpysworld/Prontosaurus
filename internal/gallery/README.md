# Gallery artwork

`raised.go` draws the gallery set “Prontosaurus” when the window first needs it. It has the same keys for each of the eight screens in the table under [Colours](#colours). The sets of Philips have [their own page](philips/README.md).

- **Author:** The Prontosaurus contributors
- **Licence:** [Blue Oak Model License 1.0.0](https://blueoakcouncil.org/license/1.0.0) (`BlueOak-1.0.0`) for the code
- **Design of the raised key:** Dale Crawford, in the gallery shared with owners of a Pronto in 1999. Remote Central still has [that gallery](https://files.remotecentral.com/view/5764-14897-1/dale_crawfords_gallery.html)

## The key

The Classic sets use the key of Dale Crawford. `pattern.go` holds its two smallest keys, one light and one dark, with the shadow that later layouts give them. `raised.go` makes the other sizes from them, and each dotted line stays as in the original. In 4 greys, the 16 keys of the set differ from the originals in 10 of 56,392 pixels. The original keys of 147 and 187 pixels have no shadow, so the comparison leaves it out for them.

The Pronto NG sets have the same form and sizes, but a shaded face and a smooth edge. The sets for an iPronto and for a Professional page of 640 × 480 pixels have that key at 1.8 times the size.

A ProntoNEO screen has 100 × 129 pixels, so its set has five sizes of its own. Two or three keys fill a row. A page of it holds only buttons, so the set has no frames.

## Style

- A light key is for most functions. A dark key is for OK. Power, Play and Record are red and green on a colour screen, and dark on the others.
- On a Classic remote, a pressed key changes between light and dark. On the others, the light comes from the other side. A ProntoNEO key does both.
- Each key has a label with the letters and symbols of the Philips screen font, so you can change it. Symbols and numbers have 14 points, as in the gallery of Dale Crawford, and most words have 10. The sizes differ on a ProntoNEO (12 and 8) and on the large pages (24 and 16).
- A key has a border of 3 pixels at the normal size, and its shadow falls in it. So keys can touch on the page.
- The corners are clear on a Pronto NG and on a Professional remote. They are white on the others, which have no clear pixels in our sets.

## Colours

Each image uses only the levels that its screen has, so the conversion to a remote changes no pixel.

| Screen | Levels |
|---|---|
| Classic, 4 greys | 0, 80, 176, 255 |
| Classic, colour | Multiples of 51 in red, green and blue |
| Pronto NG, 16 greys | Multiples of 17 |
| Pronto NG with colour, and a Professional page of 240 × 320 pixels | 24-bit colour with alpha |
| Professional page of 320 × 240 or 640 × 480 pixels | 24-bit colour with alpha |
| iPronto | 24-bit colour |
| ProntoNEO | 0, 85, 170, 255 |
