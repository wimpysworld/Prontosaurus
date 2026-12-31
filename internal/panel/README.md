# Drawings of the remotes

`remote.go` holds our own drawing of each remote. The drawings are plain shapes in the colours of the theme. They have no logo.

The photos below are only references for measurement. Never trace one, and never commit one, because they have no licence for reuse.

| Drawing | Models | Published size, in mm | Source |
| --- | --- | --- | --- |
| `GreyRemote` | TS1000, TSU2000, RU890, RU940 | RU940: 92 x 138, screen 58 x 77. TSU2000: 89 wide at the top and 71 at the bottom | [Photo 4 of the TSU2000](https://www.remotecentral.com/tsu2000/photo4.htm), [review of the TSU2000](https://www.remotecentral.com/tsu2000/index2.htm), [leaflet of the RU940](https://www.manualslib.com/manual/129196/Philips-Pronto-Sbcru940.html) |
| `NGRemote` | TSU3000, TSU3500, TSU7000, TSU7500, RU950, RU960, RU980, RU990 | TSU3500, TSU7500, RU960 and RU990: 92.4 x 154.2. TSU7000: 92 x 156, screen 59 x 79 | [Photo 1 of the TSU3000](https://www.remotecentral.com/tsu3000/photo01.htm), [review of the TSU7000](https://www.remotecentral.com/tsu7000/index2.htm), [guide of the TSU3500 and RU960](https://www.documents.philips.com/assets/20231206/8d910a13a0c2490ebea1b0d000a87a76.pdf), [guide of the TSU7500 and RU990](https://www.documents.philips.com/assets/20231122/3fd44174a89e449d9f56b0c20121e5e8.pdf), [press photo of the TSU7500](https://www.remotecentral.com/news/photo/65.html) |
| `ColorRemote` | TSU6000, RU970 | TSU6000: 92 x 140, screen 56 x 74. RU970: 94 x 141 | [Photo 18 of the TSU6000](https://www.remotecentral.com/prontopro/photo18.htm), [review of the TSU6000](https://www.remotecentral.com/prontopro/index2.htm), [leaflet of the RU970](https://archive.org/details/manualsbase-id-459037) |
| `NEORemote`, `TSU9200Remote`, `PlainRemote` | All other models | Not used | None. They are boxes without keys |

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
