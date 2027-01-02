"""Write ng-example.pcf, ng-example.expected.txt and ng-version2-example.pcf to the given directory."""
import pathlib
import re
import struct
import sys
import zipfile
import zlib


def png(width, height, pixel):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = b"".join(b"\0" + bytes(pixel) * width for _ in range(height))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


def bmp(width, height, pixel):
    red, green, blue = pixel
    row = bytes((blue, green, red)) * width
    data = (row + bytes(-len(row) % 4)) * height
    return (struct.pack("<2sIHHI", b"BM", 54 + len(data), 0, 0, 54)
            + struct.pack("<IiiHHIIiiII", 40, width, height, 1, 24, 0, len(data), 0, 0, 0, 0) + data)


# id: (extension, width, height, pixel, transparency, content)
BITMAPS = {
    2: ("png", 6, 4, (20, 120, 220, 128), "AlphaTransparency", png),
    5: ("bmp", 5, 3, (200, 40, 10), "NoTransparency", bmp),
}
SETTINGS = {1: ("2", "3", "3", None), 4: ("2", "1f", "a", ("0", "0"))}
STRINGS = {1: "System", 2: "Home", 3: "TV", 4: "DVD", 7: "Main", 8: "Discs", 9: "Power",
           10: "Watch\r\nDVD", 11: "TV & more", 12: "Play", 13: "Menu", 14: "TV power", 15: ""}
CODE = "4 0 f 6c a"
# id: (kind, fields)
ACTIONS = {
    1: ("ir", 14, CODE), 2: ("button", 3, 20), 3: ("delay", 200), 6: ("jump", 9, 5),
    7: ("button", 9, 24), 8: ("key", 3, 8),
    9: ("ir", 14, CODE), 10: ("button", 3, 20), 11: ("delay", 200), 12: ("button", 9, 24), 13: ("jump", 9, 5),
}
# The Philips editor cannot convert a file where two lists share an action, or two
# controls share a list.
LISTS = {1: [1], 2: [2, 3, 7, 6], 5: [8], 6: [9], 7: [10, 11, 12, 13]}
# id: (kind, position, size, label, bitmaps, action list) or ("FRAME", items)
ITEMS = {
    18: ("PANEL", (0, 0), (240, 40), 11, [5], None),
    20: ("BUTTON", (10, 60), (105, 45), 9, [2, 2], 1),
    21: ("FRAME", [20]),
    22: ("BUTTON", (-2, 120), (105, 45), 10, [2], 2),
    24: ("BUTTON", (10, 60), (60, 30), 12, [], 5),
}
# id: (kind, KeyID, label, action list)
KEYS = {1: ("FIRMKEY", 4, 13, 7), 3: ("HARDKEY", 8, None, 6), 4: ("HARDKEY", 9, None, None)}
# id: (name, items, next)
PAGES = {2: (7, [18, 20, 21, 22], None), 5: (8, [24], None)}
# id: (name, first page, next, settings, keys)
DEVICES = {1: (1, None, None, 1, []), 2: (2, None, None, 1, []),
           3: (3, 2, 9, 4, [1, 3]), 9: (4, 5, None, 1, [4])}


def escape(text):
    return "".join(c if c == " " or c.isalnum() else f"\\x{ord(c):02x}" for c in text)


def ref(name, target):
    return "" if target is None else f'<{name} id="{target}"/>\n'


def table(name, record, records, write, attributes=""):
    body = "".join(f'<{record} id="{key}">\n{write(key, value)}</{record}>\n' for key, value in records.items())
    return f"<{name}{attributes}>\n{body}</{name}>\n"


def bitmap(key, value):
    return f"<FileName>.\\Bitmaps\\Bitmap_id{key}.{value[0]}</FileName>\n<{value[4]}/>\n"


def settings(_, value):
    kind, code_set, brand, rf = value
    text = (f"<UDP_RCSDeviceID>{kind}</UDP_RCSDeviceID>\n<UDP_RCSCodeSetID>{code_set}</UDP_RCSCodeSetID>\n"
            f"<UDP_RCSBrandID>{brand}</UDP_RCSBrandID>\n")
    return text + (f"<ChannelID>{rf[0]}</ChannelID>\n<ExtenderID>{rf[1]}</ExtenderID>\n" if rf else "")


def action(_, value):
    kind, *fields = value
    if kind == "ir":
        return (f"<IRCODE>\n<BASICIRCODE>\n<Duration>\n<WhilePressed/>\n</Duration>\n<Code>{fields[1]}</Code>"
                f"{ref('Name', fields[0])}</BASICIRCODE>\n</IRCODE>\n")
    if kind == "delay":
        return f"<Delay>{fields[0]}</Delay>\n"
    alias, target = {"button": ("BUTTONALIAS", ref("ButtonRef", fields[1])),
                     "jump": ("JUMPALIAS", ref("PageRef", fields[1])),
                     "key": ("KEYALIAS", f"<KeyId>{fields[1]}</KeyId>\n")}[kind]
    return f"<{alias}>\n{ref('ModuleRef', fields[0])}{target}</{alias}>\n"


def item(_, value):
    if value[0] == "FRAME":
        return "<FRAME>\n" + "".join(ref("Item", i) for i in value[1]) + "</FRAME>\n"
    kind, position, size, label, bitmaps, actions = value
    button = kind == "BUTTON"
    text = (f"<{kind}><Position>{position[0]} {position[1]}</Position>\n<Dimension>{size[0]} {size[1]}</Dimension>\n"
            "<TextColor>211 254 253</TextColor>\n<BGColor>170 0 85</BGColor>\n")
    if button:
        text += "<TextColorPressed>63 82 107</TextColorPressed>\n<BGColorPressed>0 0 0</BGColorPressed>\n"
    text += "<Font>STANDARD 10</Font>\n"
    names = ["BitmapNormal", "BitmapPressed"] if button else ["Bitmap"]
    text += "".join(ref(name, target) for name, target in zip(names, bitmaps))
    text += ref("Label", label) + ref("ActionList", actions)
    return text + f"</{kind}>\n<TextAlignment>CENTER CENTER</TextAlignment>\n<SystemObject></SystemObject>\n"


def key_record(_, value):
    kind, key_id, label, actions = value
    return f"<{kind}>\n{ref('Label', label)}{ref('KeyActionList', actions)}</{kind}><KeyID>{key_id}</KeyID>"


def page(_, value):
    name, items, following = value
    return ref("Name", name) + "<Hidden>false</Hidden>\n" + "".join(ref("Item", i) for i in items) + ref("Next", following)


def device(_, value):
    name, first_page, following, setting, keys = value
    return ("<Position>\n0 0</Position>\n<Dimension>\n240 320</Dimension>\n<Hidden>false</Hidden>\n" + ref("Name", name)
            + ref("FirstPage", first_page) + ref("Next", following) + ref("ModuleExtData", setting)
            + "".join(ref("Key", k) for k in keys))


def config():
    return ('<?xml version="1.0" encoding="UTF-8"?>\n<!--written by Prontosaurus build.py-->\n'
            '<ConfigurationFile Mode="ADVANCED" Version = "3">\n<UserComments></UserComments>\n'
            + table("Bitmaps", "BITMAP", BITMAPS, bitmap)
            + table("ModuleExtDatas", "MODULEEXTDATA", SETTINGS, settings)
            + table("Actions", "ACTION", ACTIONS, action)
            + table("ActionLists", "ACTIONLIST", LISTS, lambda _, v: "".join(ref("Action", a) for a in v))
            + table("Strings", "STRING", STRINGS, lambda _, v: f"<Value>{escape(v)}</Value>", ' xml:space="preserve"')
            + table("Items", "ITEM", ITEMS, item)
            + table("Keys", "KEY", KEYS, key_record)
            + table("Pages", "PAGE", PAGES, page)
            + table("Modules", "MODULE", DEVICES, device)
            + "<Roots>\n<ROOT>\n<OEMID>PHILIPS</OEMID>\n<ProductID></ProductID>\n<UserCF>\n<SETTINGS>\n"
            "<CFReadOnly>false</CFReadOnly>\n<CFModified>false</CFModified>\n</SETTINGS>\n"
            '<SystemModule id="1"/>\n<Home id="2"/>\n<Device id="3"/>\n</UserCF>\n</ROOT>\n</Roots>\n</ConfigurationFile>\n')


def quote(string):
    return '"' + STRINGS[string].replace("\r", "\\r").replace("\n", "\\n") + '"'


def expected():
    lines = []

    def actions(depth, target):
        for a in LISTS.get(target, []):
            kind, *fields = ACTIONS[a]
            text = {"ir": lambda: f"BASICIRCODE {quote(fields[0])} {fields[1]}",
                    "delay": lambda: f"Delay {fields[0]}",
                    "button": lambda: f"BUTTONALIAS {quote(DEVICES[fields[0]][0])} {quote(ITEMS[fields[1]][3])}",
                    "jump": lambda: f"JUMPALIAS {quote(DEVICES[fields[0]][0])} {quote(PAGES[fields[1]][0])}",
                    "key": lambda: f"KEYALIAS {quote(DEVICES[fields[0]][0])} key {fields[1]}"}[kind]()
            lines.append("  " * depth + text)

    def items(depth, targets):
        for i in targets:
            value = ITEMS[i]
            if value[0] == "FRAME":
                lines.append("  " * depth + "FRAME")
                items(depth + 1, value[1])
                continue
            kind, position, size, label, bitmaps, target = value
            text = f"{kind} {quote(label)} at {position[0]},{position[1]} size {size[0]}x{size[1]}"
            for b in bitmaps:
                _, width, height, pixel, mode, _ = BITMAPS[b]
                red, green, blue, alpha = (*pixel, 255)[:4]
                text += f" bitmap {b} {width}x{height} {red:02x}{green:02x}{blue:02x}{alpha:02x} {mode}"
            lines.append("  " * depth + text)
            actions(depth + 1, target)

    for name, first_page, _, setting, keys in DEVICES.values():
        kind, code_set, brand, rf = SETTINGS[setting]
        text = f"device {quote(name)} database {kind} {code_set} {brand}"
        lines.append(text + (f" channel {rf[0]} extender {rf[1]}" if rf else ""))
        for k in keys:
            kind, key_id, label, target = KEYS[k]
            lines.append(f"  {kind} {key_id}" + (f" {quote(label)}" if label else ""))
            actions(2, target)
        while first_page:
            title, targets, first_page = PAGES[first_page]
            lines.append(f"  page {quote(title)}")
            items(2, targets)
    return "\n".join(lines) + "\n"


def member(name):
    info = zipfile.ZipInfo(name, (2026, 12, 27, 12, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 0
    return info


def version2(text):
    """Return the text with the forms of version 002.000."""
    text = text.replace('Version = "3"', 'Version = "2"').replace("<SystemObject></SystemObject>\n", "").replace(".png", ".bmp")
    text = re.sub("<(Alpha|No)Transparency/>\n", "", text)
    return re.sub(r'<Name (id="\d+"/>\n</BASICIRCODE>)', r"<Label \1", text)


def write_archive(path, folder, text, bitmaps, comment):
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr(member(folder + "ConfigEdit.xml"), text)
        for number, (extension, width, height, pixel, _, write) in bitmaps.items():
            archive.writestr(member(f"{folder}Bitmaps/Bitmap_id{number}.{extension}"), write(width, height, pixel))
        archive.comment = comment


out = pathlib.Path(sys.argv[1])
write_archive(out / "ng-example.pcf", "/", config(), BITMAPS, b"Type:007\nVersion:003.001\n")
write_archive(out / "ng-version2-example.pcf", "", version2(config()),
              {number: ("bmp", width, height, pixel[:3], None, bmp) for number, (_, width, height, pixel, _, _) in BITMAPS.items()},
              b"Type:003\nVersion:002.000\n")
(out / "ng-example.expected.txt").write_text(expected(), encoding="ascii")
