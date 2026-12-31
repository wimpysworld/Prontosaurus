# Drawings of the remotes

`remote.go` holds our own drawing of each remote, and `remote_pro.go` those of the Professional remotes. The drawings are plain shapes in the colours of the theme. They have no logo.

The photos below are only references for measurement. Never trace one, and never commit one, because they have no licence for reuse.

| Drawing | Models | Published size, in mm | Source |
| --- | --- | --- | --- |
| `GreyRemote` | TS1000, TSU2000, RU890, RU940 | RU940: 92 x 138, screen 58 x 77. TSU2000: 89 wide at the top and 71 at the bottom | [Photo 4 of the TSU2000](https://www.remotecentral.com/tsu2000/photo4.htm), [review of the TSU2000](https://www.remotecentral.com/tsu2000/index2.htm), [leaflet of the RU940](https://www.manualslib.com/manual/129196/Philips-Pronto-Sbcru940.html) |
| `NGRemote` | TSU3000, TSU3500, TSU7000, TSU7500, RU950, RU960, RU980, RU990 | TSU3500, TSU7500, RU960 and RU990: 92.4 x 154.2. TSU7000: 92 x 156, screen 59 x 79 | [Photo 1 of the TSU3000](https://www.remotecentral.com/tsu3000/photo01.htm), [review of the TSU7000](https://www.remotecentral.com/tsu7000/index2.htm), [guide of the TSU3500 and RU960](https://www.documents.philips.com/assets/20231206/8d910a13a0c2490ebea1b0d000a87a76.pdf), [guide of the TSU7500 and RU990](https://www.documents.philips.com/assets/20231122/3fd44174a89e449d9f56b0c20121e5e8.pdf), [press photo of the TSU7500](https://www.remotecentral.com/news/photo/65.html) |
| `ColorRemote` | TSU6000, RU970 | TSU6000: 92 x 140, screen 56 x 74. RU970: 94 x 141 | [Photo 18 of the TSU6000](https://www.remotecentral.com/prontopro/photo18.htm), [review of the TSU6000](https://www.remotecentral.com/prontopro/index2.htm), [leaflet of the RU970](https://archive.org/details/manualsbase-id-459037) |
| `ProfessionalRemote`, type `9300` | TSU9300 | 60 x 215, screen 2.8 inch, so 42.7 x 56.9 | [Photos of the remotes](http://onlyoneremote.com/remote_models.html), [manual of the TSU9300](https://files.remotecentral.com/view/2512-4392-1/pronto_tsu9300_manual.html) |
| `ProfessionalRemote`, type `9400` | TSU9400 | 78 x 199.3, screen 3.5 inch, so 53.3 x 71.1 | The same photos, [guide of the TSU9400](https://www.documents.philips.com/assets/20231118/0865ac6765384c25a0adb0be012a17df.pdf) |
| `ProfessionalRemote`, type `9600` | TSU9600 | 157 x 100, screen 3.7 inch, so 75.2 x 56.4 | The same photos, [guide of the TSU9600](https://www.documents.philips.com/assets/20231204/a543a1d00aad46e69139b0ce00d79e6c.pdf) |
| `ProfessionalRemote`, type `9800` | TSU9800 | 224 x 141, screen 6.4 inch, so 130.0 x 97.5 | The same photos, [guide of the TSU9800](http://www.rfsystems.nl/wp-content/uploads/product-docs/gebruiksaanwijzing/TSU9800_E_.pdf) |
| `ProfessionalRemote`, type `TSW9500` | TSW9500 | 130 x 110, screen 3.5 inch, so 71.1 x 53.3 | [Photo 1 of the TSW9500](https://www.remotecentral.com/news/photo/181.html), [manual of the TSW9500](https://files.remotecentral.com/view/6826-18335-1/pronto_professional_tsw9500_manual.html) |
| `ProfessionalRemote`, type `9001` | Marantz RC9001 | 166.4 x 100, screen 3.7 inch, so 75.2 x 56.4 | The photos of the TSU9300 row, [guide of the RC9001](https://www.studio-22.com/pdf/e_rc9001_man.pdf) |
| `NEORemote`, `TSU9200Remote`, `PlainRemote` | ProntoNEO, TSU9200, iPronto, and a Professional page that is not the screen of its model | Not used | None. They are boxes without keys |

## Measurement

The photos are at an angle. We moved the four corners of the screen to a rectangle of 240 x 320 native pixels and then measured each part. A native pixel is about 0.24 mm.

- The sides of the TSU2000 are below its screen, so they look too narrow in the corrected photo. Its body is 9 native pixels wider on each side, which gives the published width.
- The layout of a Classic remote is 240 x 220 pixels. The remote draws its own parts in the 75 pixels above it and in the 25 pixels below it. These two numbers come from the photos of the TSU2000 and the TSU6000.
- A native pixel of the TSU6000 is about 0.225 mm, from the 113 pixels for each inch in its review. The opening of its screen is 250 x 332 native pixels in the corrected photo, which agrees with the published 56 x 74 mm. The leaflet of the RU970 gives a screen of 58 x 77 mm, as the leaflet of the RU940 does. The photo does not agree with that size, so the drawing does not use it.
- The sides and the ends of the TSU6000 are below its screen, and each photo is from its bottom end. So its body looks 6 native pixels too narrow and 13 too long in the corrected photo. The drawing has the published size. Its body is 3 pixels wider on each side. Its top edge is 10 pixels higher and its bottom edge is 23 pixels higher than in the photo. How the 13 pixels divide between the two ends is an estimate.
- The screen of the TSU6000 is 2 native pixels to the left of the middle of its body in two corrected photos.
- The keys on the right edge of the TSU6000 are on the slope of its body. Their real place is a few pixels nearer to the top than in the corrected photo. The drawing follows the photo.
- The photo of the TSU6000 shows the mute key at the top, then `P` above the two channel keys, then `Vol` above the two volume keys. The leaflet of the RU970 has a photo with the same body and the same keys.
- The cursor of a Pronto NG is one pad. The drawing divides it into four keys, because each direction has its own actions.
- The TSU7500 and the RU990 have the body of the TSU7000. One guide describes both models with one figure and one size, and the guide of the TSU3500 gives the same size. We compared the press photo of the TSU7500 with [photo 15 of the TSU7000](https://www.remotecentral.com/tsu7000/photo15.htm), with the silver ring around the screen as the measure. The opening of the screen, the firm keys and the keys on the right edge are at the same places, within 1 percent of the height of the ring. The press photo is not a measure for the screen, because its picture fills the whole opening.
- The manual of the TSU3000 puts the volume keys above the channel keys. The photo of a TSU3000 shows `CH` above the keys and `VOL` below them, as on the TSU7000, so the drawing follows the photo.

## Zoom to Fit

`View` is the size that Zoom to Fit uses. It is smaller than the drawings that have a real shape, so that the layout keeps its size on the screen. The person then scrolls to the rest of the remote.

## Professional remotes

No two models share a drawing. The TSU9600 and the RC9001 have the same key places, but the RC9001 has round keys and a wider body. The TSU9800 has two more keys. The TSU9300 and the TSU9400 differ in each part.

### Measurement

- Each photo of the TSU9300 row has a picture in place of the screen. We moved the four corners of that picture to the native screen. The bodies were then about 4 percent smaller than the published sizes, in both directions, so the picture is larger than the screen. We enlarged each measurement by 4 percent from the middle of the screen. For the TSU9300, the amount is 1 percent.
- The outline of each drawing has the published size. A native pixel is 0.178 mm on the TSU9300, 0.222 mm on the TSU9400 and the TSW9500, 0.117 mm on the TSU9600 and the RC9001, and 0.203 mm on the TSU9800.
- The photos of the TSU9600 and the TSU9800 show the right side of the body. The drawing has the black front in the middle of the published width.
- The photo of the RC9001 gives 159 mm for its width after this correction. The drawing has the published 166.4 mm, with wider black sides.
- The dock hides the lower end of the TSU9300 and the TSU9400. The photo of the TSU9300 gives 3 percent more than the published height, and the drawing has the published height.
- The photo of the TSW9500 is from the front, so it needs no correction. Its plate measures 130.2 x 109.4 mm on the scale of its screen.
- The chart in the first report about the TSU9400 gives 7.9 x 3.1 x 0.9 inches. Its guide gives the same numbers, and 199.3 x 78 x 23.5 mm.

### Keys

A key has a place only when a source gives its number and its place.

| Keys | Numbers | Source of the number | Source of the place |
| --- | --- | --- | --- |
| Firm keys 1 to 5 | 4, 5, 6, 7, 30 | Files of version 5.0 and 6.1 put the labels of these keys at 0, 1, 2, 3 and 4 fifths of the screen width. Files of version 4.1 have no such position. Their labels are in the same order, for example rewind on 4 and fast forward on 30 | The guides of the TSU9300 and the TSU9800 mark firm key 1 and 2 from the left. The manual of the TSW9500 counts five firm keys from the left |
| Page up, Page down | 2, 3 | In six of the seven files, key 2 of the system activity goes to the previous page and key 3 to the next page | The guide of the TSU9800 marks Page Up on the upper half of the key. The RC9001 has an arrow on each key |
| Volume, channel, cursor, OK, mute | 8 to 17 | The names of the functions and buttons that the keys send in each file | The signs on the keys |
| Home, Menu | 25, 31 | Key 25 goes home. Key 31 sends functions with the name Menu | The guides of the TSU9300 and the TSU9800 mark both keys |
| Guide, Power, Info, Back | 32, 33, 34, 35 | The names of the functions and buttons that the keys send | The words and the signs on the keys. The key with a book is Guide, because the guides name no other key |

The files are layouts that their authors published in the [file area of Remote Central](https://files.remotecentral.com/prontopro/2-1/index.html): one for the RC9001, two for the TSU9400 and one for the TSU9600 of version 4.1, one for the TSU9400 of version 5.0, and one each for the TSU9600 and the TSU9800 of version 6.1. They have no licence for reuse, so they are not in this repository. We found no file for a TSU9300 or a TSW9500. Their numbers come from the other models, because one editor writes the files of all models and [converts a file to another model](https://www.remotecentral.com/news/545/philips_prontoedit_professional_30_posted_for_all.html) with its keys.

These keys have no place:

- The rotary wheel is one part with two numbers, 998 and 999, for the two directions. A direction has no place, so the drawing shows the wheel without a key.
- The page keys and the backlight key of the TSU9300 and the TSU9400 are on the left side.
- The TSU9600 and the RC9001 have no Info key and no Back key.
- The TSW9500 has the firm keys only.
