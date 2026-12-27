"""Write neo-example.ncf to the given directory."""
import pathlib
import struct
import sys
import zipfile

KEYS = [("3505", "Hard button midleft"), ("3506", "Hard button midright"), ("3908", "Volume +"), ("3909", "Volume -"),
        ("390a", "Channel +"), ("390b", "Channel -"), ("390c", "Up"), ("390d", "Down"), ("390e", "Left"),
        ("390f", "Right"), ("3910", "OK"), ("3911", "Mute"), ("3912", "f-key")]
COMMENTS = {"0A07": "Delay", "0A09": "Beep", "0D05": "Button Alias", "0D06": "Hardkey Alias", "0D0A": "Jump Alias",
            "0D30": "Learned IR", "0D31": "Normal IR"}
CODE = "0 f 6c 2 6d a 15 40 3f 4f af 21 df 0"

# The devices are 1 and 2, and the pages are 1 to 3. The action of type
# 0DFF is invented, so no program knows it. Item 18 is the button of page 3.
BUTTONS = {
    # page: [(type, label, position, size, image, function, actions)]
    1: [("3101", "Lamp", (2, 23), (46, 22), True, None, [("0D0A", 'moduleptr id="2"', 'pageptr id="2"')]),
        ("3181", "disc", (52, 23), (40, 18), False, None, None)],
    2: [("3101", "Power", (2, 23), (30, 18), False, "3", [("0D31", "duration", "0;0")]),
        ("3101", "Watch + 1", (2, 49), (46, 22), True, None, [
            ("0A07", "duration", "100"),
            ("0DFF", "secret", "7;1"),
            ("0A07", "duration", "200"),
            ("0D05", 'moduleptr id="2"', 'pageptr id="3"', 'buttonptr id="18"'),
            ("0D06", 'moduleptr id="2"', 'keyid id="8"'),
        ])],
    3: [("3101", "", (2, 75), (96, 31), False, None, [
            ("0D30", "duration", "0;0"),
            ("0A09", "frequency", "900", "volume", "42", "duration", "2"),
            ("0D33", 'extdata id="40"', "duration", "0;0"),
        ])],
}
DEVICES = {1: ("8004", "Home", [1], 2, None), 2: ("8008", "Hi-fi", [2, 3], None, 1)}
PAGES = {1: "Home", 2: "Main", 3: "More"}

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


def action(kind, *fields):
    lines = [f"<type>{kind}</type>"]
    if kind in COMMENTS:
        lines.append(f"<!-- Action {COMMENTS[kind]}! -->")
    fields = list(fields)
    while fields:
        name = fields.pop(0)
        lines.append(f"<{name}/>" if "=" in name else f"<{name}>{fields.pop(0)}</{name}>")
    if kind == "0D30":
        lines += [f"<code>{byte}</code>" for byte in CODE.split()]
    return record("Actions", "action", lines)


def action_list(actions):
    return record("ActionLists", "actionlist", [f'<action id="{action(*a)}"/>' for a in actions])


def button(kind, text, position, size, image, function, actions):
    lines = [f"<type>{kind}</type>", "<color_normal>2</color_normal>", "<color_txt_normal>0</color_txt_normal>",
             "<color_pressed>0</color_pressed>", "<color_txt_pressed>3</color_txt_pressed>", "<font>1</font>",
             f"<position_x>{position[0]}</position_x>", f"<position_y>{position[1]}</position_y>",
             f"<dimension_width>{size[0]}</dimension_width>", f"<dimension_height>{size[1]}</dimension_height>"]
    if image:
        lines += ['<bitmap_normal id="1"/>', '<bitmap_pressed id="1"/>']
    lines.append(f'<label id="{label(text)}"/>')
    if function:
        lines.append(f"<udp_functionid>{function}</udp_functionid>")
    lines.append("<gid>1</gid>" if actions is None else f'<actionlist id="{action_list(actions)}"/>')
    return record("Items", "item", lines)


def key(kind, comment):
    lines = [f"<type>{kind}</type>", f"<!-- KeyType : {comment} -->"]
    lines.append(f'<actionlist id="{action_list([("0A07", "duration", "100")] if kind == "3908" else [])}"/>')
    if kind.startswith("35"):
        lines.append(f'<label id="{label("")}"/>')
    return record("Items", "item", lines)


def device(number, kind, name, pages, following, settings):
    parts.append("<!--  Start of Module -->\n")
    for n, page in enumerate(pages):
        items = [button(*b) for b in BUTTONS[page]]
        lines = ["<type>4101</type>", f'<name id="{label(PAGES[page])}"/>'] + [f'<item id="{i}"/>' for i in items]
        record("Pages", "page", lines + [f'<next id="{p}"/>' for p in pages[n + 1:n + 2]], page)
    keys = [key(*k) for k in KEYS]
    lines = [f"<type>{kind}</type>", "<position_x>0</position_x>", "<position_y>0</position_y>",
             "<dimension_width>1</dimension_width>", "<dimension_height>1</dimension_height>",
             f'<name id="{label(name)}"/>', f'<firstpage id="{pages[0]}"/>']
    if following:
        lines.append(f'<next id="{following}"/>')
    if settings:
        lines.append(f'<extdata id="{settings}"/>')
    record("Modules", "module", lines + [f'<key id="{k}"/>' for k in keys], number)
    parts.append("<!--  End of Module -->\n\n")


def bitmap(width, height):
    """A frame of black around light grey, with 8 bits for each pixel."""
    palette = b"".join(bytes((g, g, g, 0)) for g in (0, 85, 170, 255))
    rows = b""
    for y in range(height):
        edge = y in (0, height - 1)
        row = bytes(0 if edge or x in (0, width - 1) else 2 for x in range(width))
        rows += row + bytes(-width % 4)
    start = 54 + len(palette)
    return (struct.pack("<2sIHHI", b"BM", start + len(rows), 0, 0, start)
            + struct.pack("<IiiHHIIiiII", 40, width, height, 1, 8, 0, len(rows), 0, 0, 4, 0) + palette + rows)


record("Bitmaps", "bitmap", ["<type>1800</type>", r"<data>.\Bitmaps\Bitmap_id1.bmp</data>"])
parts.append("\n")
for number, code_set in ((1, "1f"), (40, "2a")):
    record("ExtendedData", "extdata", [f"<udp_rcscodesetid>{code_set}</udp_rcscodesetid>",
                                       "<udp_rcsdeviceid>2</udp_rcsdeviceid>", "<udp_rcsbrandid>3</udp_rcsbrandid>"], number)
for number, value in DEVICES.items():
    device(number, *value)
record("SegHeaders", "segheader", ["<version>Example</version>", "<size>AAAA</size>", "<creationdate>000;2026/12/27</creationdate>",
                                   "<creationtime>12:00:00</creationtime>"], 0)
values = {"flags": "18", "lcdtimeout": "a", "settings": "98", "buttonbacklighttimeout": "5", "lcdbacklighttimeout": "5",
          "keypresssound_duration": "2", "keypresssound_frequency": "7000", "keypresssound_volume": "128",
          "successsound_duration": "2", "successsound_frequency": "9000", "successsound_volume": "128",
          "failuresound_duration": "4", "failuresound_frequency": "4000", "failuresound_volume": "128"}
record("Settings", "settings", [f"<{name}>{value}</{name}>" for name, value in values.items()], 0)
record("CFRoots", "cfroot", ["<version_major>1</version_major>", "<version_minor>7</version_minor>", "<oemid>89ab</oemid>",
                             "<productid>12ef</productid>", '<segheader id="0"/>', '<settings id="0"/>',
                             '<homemodule id="1"/>', '<devicemodule id="2"/>'], 0)
text = '<?xml version="1.0" encoding="UTF-8"?>\n<!--written by Prontosaurus neo.py-->\n<ConfigurationFile>\n' + "".join(parts) + "</ConfigurationFile>\n"


def member(name):
    info = zipfile.ZipInfo(name, (2026, 12, 27, 12, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 0
    return info


with zipfile.ZipFile(pathlib.Path(sys.argv[1]) / "neo-example.ncf", "w") as archive:
    archive.writestr(member("ConfigEdit.xml"), text)
    archive.writestr(member("Bitmaps/Bitmap_id1.bmp"), bitmap(46, 22))
    archive.comment = b"Type:002\nVersion:001.000\n"
