"""Write ipronto-example.icf to the given directory."""
import pathlib
import struct
import sys
import zipfile
import zlib

KEYS = [("3908", "Volume +"), ("3909", "Volume -"), ("390a", "Channel +"), ("390b", "Channel -"), ("390c", "Mute")]
WHITE, BLACK, GREY, BLUE = "255 255 255", "0 0 0", "170 170 170", "30 102 245"

parts = []
count = {}


def record(section, name, lines, number=None):
    if number is None:
        number = count[name] = count.get(name, 0) + 1
    body = "".join(f"\t\t\t\t{line}\n" for line in lines)
    parts.append(f'\t\t<{section}>\n\t\t\t<{name} id="{number}">\n{body}\t\t\t</{name}>\n\t\t</{section}>\n')
    return number


def label(text):
    if text.isalnum() or not text:
        return record("Labels", "label", ["<type>15</type>", f"<chars>{text}</chars>"])
    return record("Labels", "label", ["<type>15</type>"] + [f"<extended_char>{c}</extended_char>" for c in text.encode("latin-1")])


def place(font, x, y, width, height):
    return [f"<font>{font}</font>", f"<position_x>{x}</position_x>", f"<position_y>{y}</position_y>",
            f"<dimension_width>{width}</dimension_width>", f"<dimension_height>{height}</dimension_height>"]


def panel(text, font, box, image=None):
    lines = ["<type>F000</type>", f"<color_normal_RGB>{WHITE}</color_normal_RGB>", f"<color_txt_normal_RGB>{BLACK}</color_txt_normal_RGB>"]
    lines += [f'<bitmap_normal id="{image}"/>'] if image else []
    return record("Items", "item", lines + place(font, *box) + [f'<label id="{label(text)}"/>'])


def button(text, box, action, image=None, unknown=("", "")):
    lines = ["<type>3101</type>", f"<color_txt_normal_RGB>{WHITE}</color_txt_normal_RGB>", f"<color_txt_pressed_RGB>{BLACK}</color_txt_pressed_RGB>",
             f"<color_normal_RGB>{BLUE}</color_normal_RGB>", f"<color_pressed_RGB>{GREY}</color_pressed_RGB>"]
    lines += [f'<bitmap_normal id="{image}"/>'] if image else []
    lines += place(16, *box) + [unknown[0], f'<label id="{label(text)}"/>', unknown[1]]
    steps = record("ActionLists", "actionlist", [f'<action id="{record("Actions", "action", action)}"/>'])
    return record("Items", "item", [line for line in lines if line] + [f'<actionlist id="{steps}"/>'])


def page(number, name, items):
    record("Pages", "page", ["<type>4101</type>", f'<name id="{label(name)}"/>'] + [f'<item id="{i}"/>' for i in items], number)


def key(kind, name):
    steps = record("ActionLists", "actionlist", [f'<action id="{record("Actions", "action", delay(100))}"/>'])
    return record("Items", "item", [f"<type>{kind}</type>", f"<!-- KeyType : {name} -->", f'<actionlist id="{steps}"/>'])


def delay(time):
    return ["<type>0A07</type>", "<!-- Action Delay! -->", f"<duration>{time}</duration>"]


def device(number, kind, name, settings, links, keys):
    record("Modules", "module", [f"<type>{kind}</type>", "<position_x>0</position_x>", "<position_y>0</position_y>",
                                 "<dimension_width>5</dimension_width>", "<dimension_height>4</dimension_height>",
                                 f'<name id="{label(name)}"/>', *links, f'<extdata id="{settings}"/>', *(f'<key id="{k}"/>' for k in keys)], number)


def png(width, height):
    """A blue frame around white."""
    rows = b""
    for y in range(height):
        rows += b"\0" + b"".join(bytes((30, 102, 245) if x in (0, width - 1) or y in (0, height - 1) else (255, 255, 255)) for x in range(width))
    chunks = (b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)), (b"IDAT", zlib.compress(rows)), (b"IEND", b"")
    return b"\x89PNG\r\n\x1a\n" + b"".join(struct.pack(">I", len(d)) + n + d + struct.pack(">I", zlib.crc32(n + d)) for n, d in chunks)


def jpeg(columns, rows):
    """A dark frame around light grey. Each block of 8 x 8 pixels has one grey."""
    bits, last = "", 0
    for y in range(rows):
        for x in range(columns):
            level = -98 if x in (0, columns - 1) or y in (0, rows - 1) else 72
            change, last = level - last, level
            size = abs(change).bit_length()
            # The code of the size, the change, and the end of the block.
            bits += f"{size:04b}" + (f"{change if change > 0 else change + (1 << size) - 1:0{size}b}" if size else "") + "0"
    bits += "1" * (-len(bits) % 8)
    data = int(bits, 2).to_bytes(len(bits) // 8, "big").replace(b"\xff", b"\xff\0")

    def segment(marker, content):
        return bytes((0xFF, marker)) + struct.pack(">H", len(content) + 2) + content

    return (b"\xff\xd8" + segment(0xE0, b"JFIF\0\1\1\0\0\1\0\1\0\0") + segment(0xDB, b"\0" + b"\x08" * 64)
            + segment(0xC0, struct.pack(">BHHBBBB", 8, 8 * rows, 8 * columns, 1, 1, 0x11, 0))
            + segment(0xC4, b"\x00" + bytes((0, 0, 0, 9)) + bytes(12) + bytes(range(9)))
            + segment(0xC4, b"\x10" + bytes((1,)) + bytes(15) + b"\0") + segment(0xDA, b"\1\1\0\0\x3f\0") + data + b"\xff\xd9")


images = {"Jpg_id1.jpg": jpeg(15, 5), "Bitmap_id2.png": png(160, 60)}
text = "".join(f'\t\t\t<bitmap id="{n}">\n\t\t\t\t<type>1800</type>\n\t\t\t\t<data>.\\Bitmaps\\{name}</data>\n\t\t\t</bitmap>\n'
               for n, name in enumerate(images, 1))
parts.append(f"\t\t<Bitmaps>\n{text}\t\t</Bitmaps>\n\n")
codes = ["<udp_rcscodesetid>1f</udp_rcscodesetid>", "<udp_rcsdeviceid>2</udp_rcsdeviceid>", "<udp_rcsbrandid>3</udp_rcsbrandid>"]
record("ExtendedData", "extdata", codes, 1)
record("ExtendedData", "extdata", codes + ["<netx_hostname>example-extender</netx_hostname>"], 2)

parts.append("<!--  Start of Module -->\n")
jump = ["<type>0D0A</type>", "<!-- Action Jump Alias! -->", '<moduleptr id="2"/>', '<pageptr id="2"/>']
page(1, "Home", [panel("Welcome", 20, (40, 40, 160, 60), 2), button("Hi-fi", (40, 140, 120, 40), jump, 1)])
device(1, "8004", "Home", 1, ['<firstpage id="1"/>', '<next id="2"/>'], [key(*k) for k in KEYS])
parts.append("<!--  End of Module -->\n\n<!--  Start of Module -->\n")
# The two elements around the label are invented, so no program knows them.
page(2, "Main", [panel("Hi-fi", 0, (0, 0, 582, 40)),
                 button("Power", (40, 80, 120, 40), delay(200), None, ("<glow>7;1</glow>", '<hint level="2">keep</hint>'))])
device(2, "8008", "Hi-fi", 2, ["<watchdevice>1</watchdevice>", "<Hidden>false</Hidden>", '<firstpage id="2"/>'], [])
parts.append("<!--  End of Module -->\n\n")

record("SegHeaders", "segheader", ["<version>Example</version>", "<size>AAAA</size>", "<creationdate>000;2026/12/27</creationdate>",
                                   "<creationtime>12:00:00</creationtime>", "<toolsenable>1</toolsenable>"], 0)
values = {"flags": "18", "lcdtimeout": "a", "settings": "98", "buttonbacklighttimeout": "4", "lcdbacklighttimeout": "4",
          "keypresssound_duration": "2", "keypresssound_frequency": "7000", "keypresssound_volume": "128",
          "successsound_duration": "2", "successsound_frequency": "9000", "successsound_volume": "128",
          "failuresound_duration": "4", "failuresound_frequency": "4000", "failuresound_volume": "128"}
record("Settings", "settings", [f"<{name}>{value}</{name}>" for name, value in values.items()], 0)
record("CFRoots", "cfroot", ["<version_major>1</version_major>", "<version_minor>8</version_minor>", "<oemid>89ab</oemid>",
                             "<productid>12ef</productid>", '<segheader id="0"/>', '<settings id="0"/>', '<homemodule id="1"/>',
                             "<Optimization_type>0</Optimization_type>", "<threshold_size>4</threshold_size>"], 0)
text = '<?xml version="1.0" encoding="UTF-8"?>\n<!--written by Prontosaurus ipronto.py-->\n<ConfigurationFile>\n' + "".join(parts) + "</ConfigurationFile>\n"


def member(name):
    info = zipfile.ZipInfo(name, (2026, 12, 27, 12, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 0
    return info


with zipfile.ZipFile(pathlib.Path(sys.argv[1]) / "ipronto-example.icf", "w") as archive:
    archive.writestr(member("ConfigEdit.xml"), text)
    for name, data in images.items():
        archive.writestr(member("Bitmaps/" + name), data)
    archive.comment = b"Type:004\nVersion:003.100\n"
