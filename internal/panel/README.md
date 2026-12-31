# Drawings of the remotes

`remote.go` holds our own drawing of each remote. The drawings are plain shapes in the colours of the theme. They have no logo.

The photos below are only references for measurement. Never trace one, and never commit one, because they have no licence for reuse.

| Drawing | Models | Published size, in mm | Source |
| --- | --- | --- | --- |
| `GreyRemote` | TS1000, TSU2000, RU890, RU940 | RU940: 92 x 138, screen 58 x 77. TSU2000: 89 wide at the top and 71 at the bottom | [Photo 4 of the TSU2000](https://www.remotecentral.com/tsu2000/photo4.htm), [review of the TSU2000](https://www.remotecentral.com/tsu2000/index2.htm), [leaflet of the RU940](https://www.manualslib.com/manual/129196/Philips-Pronto-Sbcru940.html) |
| `NGRemote` | TSU3000, TSU3500, TSU7000, RU950, RU960, RU980 | TSU3500 and RU960: 92.4 x 154.2. TSU7000: 92 x 156, screen 59 x 79 | [Photo 1 of the TSU3000](https://www.remotecentral.com/tsu3000/photo01.htm), [review of the TSU7000](https://www.remotecentral.com/tsu7000/index2.htm), [guide of the TSU3500 and RU960](https://www.documents.philips.com/assets/20231206/8d910a13a0c2490ebea1b0d000a87a76.pdf) |
| `ColorRemote` | TSU6000, RU970 | Not used | The manual of the TSU6000 gives the side, the row and the order of the keys |
| `NGColorRemote` | TSU7500, RU990 | Not used | The manual of the TSU7500 gives the side, the row and the order of the keys |
| `NEORemote`, `TSU9200Remote`, `PlainRemote` | All other models | Not used | None. They are boxes without keys |

## Measurement

The photos are at an angle. We moved the four corners of the screen to a rectangle of 240 x 320 native pixels and then measured each part. A native pixel is about 0.24 mm.

- The sides of the TSU2000 are below its screen, so they look too narrow in the corrected photo. Its body is 9 native pixels wider on each side, which gives the published width.
- The layout of a grey Classic remote is 240 x 220 pixels. The remote draws its own parts in the 75 pixels above it and in the 25 pixels below it. These two numbers come from the photo.
- The cursor of a Pronto NG is one pad. The drawing divides it into four keys, because each direction has its own actions.
- The manual of the TSU3000 puts the volume keys above the channel keys. The photo of a TSU3000 shows `CH` above the keys and `VOL` below them, as on the TSU7000, so the drawing follows the photo.

## Zoom to Fit

`View` is the size that Zoom to Fit uses. It is smaller than the drawings that have a real shape, so that the layout keeps its size on the screen. The person then scrolls to the rest of the remote.
