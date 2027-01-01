#!/usr/bin/env python3
"""Write classic.fnt and page.fnt from the two Philips fonts. It needs Pillow.

Each output is a row of Windows 2.0 font resources. Those of page.fnt come from
PRONTONE.FON without a change. Those of classic.fnt hold the pixels of Pronto.ttf
at the sizes that the Philips emulator uses, with the hints of the font.
"""
import pathlib
import struct

from PIL import Image, ImageDraw, ImageFont

HERE = pathlib.Path(__file__).parent
FIRST, LAST, BOX = 0x1E, 0xFF, 0x1F
HEADER, ENTRY = 118, 4


def resources(data):
    """Return the font resources of a 16-bit Windows font file."""
    header = struct.unpack_from("<I", data, 0x3C)[0]
    table = header + struct.unpack_from("<H", data, header + 0x24)[0]
    shift = struct.unpack_from("<H", data, table)[0]
    at, found = table + 2, []
    while kind := struct.unpack_from("<H", data, at)[0]:
        count = struct.unpack_from("<H", data, at + 2)[0]
        at += 8
        for _ in range(count):
            if kind == 0x8008:
                start = struct.unpack_from("<H", data, at)[0] << shift
                size = struct.unpack_from("<I", data, start + 2)[0]
                found.append(data[start : start + size])
            at += 12
    return found


def render(points):
    """Return a font resource with the pixels of one size."""
    face = ImageFont.truetype(
        HERE / "Pronto.ttf", points * 96 // 72, encoding="symb",
        layout_engine=ImageFont.Layout.BASIC,
    )
    ascent, descent = face.getmetrics()
    height = ascent + descent
    table, pixels = b"", b""
    start = HEADER + ENTRY * (LAST - FIRST + 2)
    for code in range(FIRST, LAST + 1):
        # The font has no glyph for a code below 0x20, so these get its box.
        glyph = chr(0xF000 | code)
        width = round(face.getlength(glyph, mode="1"))
        cell = Image.new("1", (width, height))
        draw = ImageDraw.Draw(cell)
        draw.fontmode = "1"
        draw.text((0, ascent), glyph, font=face, fill=1, anchor="ls")
        rows, stride = cell.tobytes(), (width + 7) // 8
        table += struct.pack("<HH", width, start + len(pixels))
        pixels += b"".join(rows[column::stride] for column in range(stride))
    table += struct.pack("<HH", 0, start + len(pixels))
    head = bytearray(HEADER)
    struct.pack_into("<HI", head, 0, 0x200, start + len(pixels))
    struct.pack_into("<HHHH", head, 68, points, 96, 96, ascent)
    struct.pack_into("<H", head, 88, height)
    head[95:98] = FIRST, LAST, BOX - FIRST
    return bytes(head) + table + pixels


fonts = {}
for font in resources((HERE / "PRONTONE.FON").read_bytes()):
    # The file has the three small sizes twice.
    fonts.setdefault(struct.unpack_from("<H", font, 68)[0], font)
(HERE / "page.fnt").write_bytes(b"".join(fonts.values()))
(HERE / "classic.fnt").write_bytes(b"".join(map(render, (8, 10, 12, 14, 16, 18))))
