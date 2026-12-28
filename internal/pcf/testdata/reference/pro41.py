"""Write pro41-example.xcf to the given directory."""
import pathlib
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


# The names of the devices, the pages and the extender. The other parts add theirs.
STRINGS = ["System", "Home", "Living-room TV", "Status", "Start", "Channels", "Example extender"]
EXTENDER = len(STRINGS)
# The content of each action, or (kind, extra element, code, strings).
LISTS = {
    1: ["<BUTTONALIAS>\n<ModuleRef id=\"3\" />\n<ButtonRef id=\"3\" />\n</BUTTONALIAS>",
        "<DELAY>250</DELAY>",
        "<SOUNDACTION>\n<FileName>Example.wav</FileName>\n</SOUNDACTION>",
        "<JUMPALIAS>\n<ModuleRef id=\"3\" />\n<PageRef id=\"3\" />\n</JUMPALIAS>"],
    2: [("BASICIRCODE", "", "0000 006d 0002 0000 0010 0020 0030 0040", ["Volume-up"]),
        ("MYDBCODE", "<PROTECTED/>", "Example", ["Mute", "Example & Co", "TV", "X-1", "Mute"])],
    3: ["<UEICODE>\n<UDP_RCSDeviceID>2</UDP_RCSDeviceID>\n<UDP_RCSCodeSetID>1f</UDP_RCSCodeSetID>\n"
        "<UDP_RCSBrandID>3</UDP_RCSBrandID>\n<UDP_FunctionID>4</UDP_FunctionID>\n"
        "<Duration>\n<WhilePressed/>\n</Duration>\n</UEICODE>"],
    4: ["<SPECIALACTION>Page Down</SPECIALACTION>"],
    5: [],
    6: [],
}
SCRIPT = "// An example.\r\nvar label = widget(\"TV\");\r\n\tlabel.visible = 1 < 2 && true;\r\n"


def string(text):
    STRINGS.append(text)
    return len(STRINGS)


def escape(text):
    return "".join(c if c == " " or c.isascii() and c.isalnum() else f"\\x{ord(c):02x}" for c in text)


def table(name, record, records, attributes="", space=""):
    body = "".join(f'<{record} id="{key}"{space}>\n{text}</{record}>\n' for key, text in records.items())
    return f"<{name}{attributes}>\n{body}</{name}>\n"


def action(value):
    if isinstance(value, str):
        return value + "\n"
    kind, protected, code, texts = value
    names = ["Name", "Brand", "Device", "Model", "Function"]
    refs = "".join(f'<{name} id="{string(text)}" />\n' for name, text in zip(names, texts))
    return (f"<IRCODE>\n<{kind}>\n<Duration>\n<WhilePressed/>\n</Duration>\n{protected}<Code>{code}</Code>\n"
            f"{refs}</{kind}>\n</IRCODE>\n")


def item(kind, position, size, label, font="STANDARD 10", images="", more="", system=""):
    pressed = "<TextColorPressed>0 0 0</TextColorPressed>\n<BGColorPressed>255 255 255</BGColorPressed>\n"
    return (f"<{kind}>\n<Position>{position}</Position>\n<Dimension>{size}</Dimension>\n"
            "<TextColor>255 255 255</TextColor>\n<BGColor>20 40 60</BGColor>\n"
            f"{pressed if kind == 'BUTTON' else ''}<Font>{font}</Font>\n{images}<Label id=\"{string(label)}\"/>\n"
            f"{more}</{kind}>\n<TextAlignment>CENTER CENTER</TextAlignment>\n{system}")


def key(kind, number, actions=None, label=None, own=False):
    text = "" if label is None else f'<Label id="{string(label)}"/>\n'
    text += "" if actions is None else f'<KeyActionList id="{actions}"/>\n'
    return f"<{kind}>\n{text}</{kind}>\n<KeyID>{number}</KeyID>\n" + ("<NoPunchThrough/>\n" if own else "")


def page(name, items, following=None, script=""):
    return (f'<Name id="{name}"/>\n{script}<ExecuteOnce/>\n<Hidden>false</Hidden>\n'
            + "".join(f'<Item id="{i}"/>\n' for i in items) + (f'<Next id="{following}"/>\n' if following else ""))


def module(name, first_page, keys):
    return ("<Type>\n<Normal/>\n</Type>\n<Brand></Brand>\n<Device></Device>\n<Model></Model>\n<Hidden>false</Hidden>\n"
            f'<Name id="{name}"/>\n<FirstPage id="{first_page}"/>\n' + "".join(f'<Key id="{k}"/>\n' for k in keys))


actions, lists = {}, {}
for number, values in LISTS.items():
    lists[number] = ""
    for value in values:
        actions[len(actions) + 1] = action(value)
        lists[number] += f'<Action id="{len(actions)}" />\n'

image = '<BitmapNormal id="1"/>\n<BitmapPressed id="1"/>\n'
items = {
    1: item("PANEL", "0 0", "640 480", "", "NONE 0", more="<NoFill/>\n<ScriptName>Background</ScriptName>\n"),
    2: item("BUTTON", "10 20", "120 60", "TV-on", images=image, more='<ActionList id="1"/>\n<ActiveScript/>\n'
            f"<Script>\n<![CDATA[{SCRIPT}]]>\n</Script>\n"),
    3: item("BUTTON", "-4 100", "120 60", "Caf\xe9\r\nnoise", "STANDARD 18", more='<ActionList id="2"/>\n'),
    4: '<FRAME>\n<Item id="2" />\n<Item id="3" />\n</FRAME>\n',
    5: item("BUTTON", "0 440", "128 40", "", more='<ActionList id="6"/>\n', system="<SystemObject>FirmKey1</SystemObject>\n"),
}
keys = {
    1: key("FIRMKEY", 4, 5, ""), 2: key("HARDKEY", 8, 3), 3: key("FIRMKEY", 4), 4: key("HARDKEY", 8),
    5: key("FIRMKEY", 4), 6: key("HARDKEY", 8, 4, own=True),
}
pages = {1: page(4, [5]), 2: page(5, [1, 2, 3, 4]), 3: page(6, [1])}
modules = {1: module(1, 1, [1, 2]), 2: module(2, 2, [3, 4]), 3: module(3, 3, [5, 6])}

text = ('<?xml version="1.0" encoding="UTF-8"?>\n<!--written by Prontosaurus pro41.py-->\n<ConfigurationFile Version = "4.1">\n'
        + table("Bitmaps", "BITMAP", {1: "<FileName>.\\Bitmaps\\Bitmap_id1.png</FileName>\n<AlphaTransparency/>\n"})
        + table("Actions", "ACTION", actions, space=" ")
        + table("ActionLists", "ACTIONLIST", lists)
        + table("Strings", "STRING", {n: f"<Value>{escape(s)}</Value>\n" for n, s in enumerate(STRINGS, 1)}, ' xml:space="preserve"')
        + table("Items", "ITEM", items)
        + table("Keys", "KEY", keys)
        + table("Pages", "PAGE", pages)
        + table("Modules", "MODULE", modules)
        + table("Extenders", "EXTENDER", {1: f"<BASICEXTENDER>\n<Name id=\"{EXTENDER}\"/>\n<ExtenderId>0</ExtenderId>\n"
                                             "<Port>\n<IRPort/>\n</Port>\n</BASICEXTENDER>\n"})
        + "<Roots>\n<ROOT>\n<OEMID>PHILIPS</OEMID>\n<ProductID></ProductID>\n<ControlPanelSettings>\n"
          "<ProjectName>Example</ProjectName>\n<WiFi-Settings>\n<SSID>example-network</SSID>\n<HexKey>e0a1b2c3d4e5f6</HexKey>\n"
          "<IPConfiguration>\n<DHCP/>\n</IPConfiguration>\n</WiFi-Settings>\n</ControlPanelSettings>\n<UserCF>\n"
          '<SystemModule id="1"/>\n<Home id="2"/>\n<Device id="3"/>\n<UserComments></UserComments>\n'
          "</UserCF>\n</ROOT>\n</Roots>\n</ConfigurationFile>\n")


def member(name):
    info = zipfile.ZipInfo(name, (2026, 12, 27, 12, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 0
    return info


with zipfile.ZipFile(pathlib.Path(sys.argv[1]) / "pro41-example.xcf", "w") as archive:
    archive.writestr(member("/ConfigEdit.xml"), text)
    archive.writestr(member("/Bitmaps/Bitmap_id1.png"), png(120, 60, (20, 120, 220, 128)))
    archive.comment = b"Type:9600\nVersion:004.001\n"
