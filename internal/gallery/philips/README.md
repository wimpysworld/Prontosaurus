# Philips gallery artwork

`sets.zip` holds the gallery artwork of the Philips editors. The maintainer of Prontosaurus approved it for this repository, because Philips no longer makes or supports these remotes and their software.

- **Author and rights:** Philips. The licence of Prontosaurus does not cover this artwork. Some icons show the marks of other companies: TiVo, VOOM, Xbox and XM.
- **Changes:** none to a pixel. Each image is a PNG file here, and was a PNG, BMP or CCF image in the editor.

## Origin

| Sets | Remote | Source |
|---|---|---|
| Philips Default | Classic, 4 greys | `B&W_gallery.ccf` of ProntoEdit 4.0.5 |
| Philips Smooth, Violet, Tubes | Classic, colour | `Color_ph1_gallery.ccf`, `Color_ph2_gallery.ccf` and `Color_xt1_gallery.ccf` of ProntoEdit 4.0.5 |
| Philips Default | Pronto NG, 16 greys | The gallery of ProntoEdit NG 3.1.3 |
| All others | Pronto NG, colour | The gallery of ProntoProEdit NG 2.1.8 |

Philips gave names only to its categories, so the names of the items are ours. The group boxes of the Classic sets are pictures of the frames that the Philips gallery builds from four thin frames.

These images are not here:

- six keys that are wider than the screen
- a key of `Color_xt1_gallery.ccf` with a pressed image that is larger than the normal one
- images that another item has already

## Format

The files in the archive are not compressed again, so the program reads each image in place. `index.json` lists the sets, and each item has the fields of `gallery.Item` with the name of a file in place of an image.
