# Gallery artwork

`raised.go` draws the gallery set “Prontosaurus” when the program starts. It has the same keys for each of the four screens: Classic with 4 greys, Classic with colour, Pronto NG with 16 greys and Pronto NG with colour. The sets of Philips have [their own page](philips/README.md).

- **Author:** The Prontosaurus contributors
- **Licence:** [Blue Oak Model License 1.0.0](https://blueoakcouncil.org/license/1.0.0) (`BlueOak-1.0.0`) for the code
- **Design of the raised key:** Dale Crawford, in the gallery shared with owners of a Pronto in 1999. Remote Central still has [that gallery](https://files.remotecentral.com/view/5764-14897-1/dale_crawfords_gallery.html)

## The key

The Classic sets use the key of Dale Crawford. `pattern.go` holds its two smallest keys, one light and one dark, with the shadow that later layouts give them. `raised.go` makes the other sizes from them, and each dotted line stays as in the original. In 4 greys, the 16 keys of the set differ from the originals in 10 of 56,392 pixels. The original keys of 147 and 187 pixels have no shadow, so the comparison leaves it out for them.

The Pronto NG sets have the same form and sizes, but a shaded face and a smooth edge.

## Style

- A light key is for most functions. A dark key is for OK. Power, Play and Record are red and green on a colour screen, and dark on the others.
- On a Classic remote, a pressed key changes between light and dark. On a Pronto NG, the light comes from the other side.
- Each key has a label with the letters and symbols of the Philips screen font, so you can change it. Symbols and numbers have 14 points, as in the gallery of Dale Crawford, and most words have 10.
- A key has a border of 3 pixels, and its shadow falls in it. So keys can touch on the page.
- The corners are clear on a Pronto NG, and white on a Classic remote, which has no clear pixels.

## Colours

Each image uses only the levels that its screen has, so the conversion to a remote changes no pixel.

| Screen | Levels |
|---|---|
| Classic, 4 greys | 0, 80, 176, 255 |
| Classic, colour | Multiples of 51 in red, green and blue |
| Pronto NG, 16 greys | Multiples of 17 |
| Pronto NG, colour | 24-bit colour with alpha |
