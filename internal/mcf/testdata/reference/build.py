"""Write mcf-example.mcf, mcf-example.expected.txt and other-schema.db to the given directory."""
import pathlib
import sqlite3
import struct
import sys
import zlib

SCHEMA = """
CREATE TABLE PSys_Attributes (ObjID INTEGER NOT NULL PRIMARY KEY, ObjName VARCHAR(50), ObjValue VARCHAR(50));
CREATE TABLE O_ProjectInfo (Keys VARCHAR(50), Value VARCHAR(50));
CREATE TABLE O_ControlPanelSettings (Keys VARCHAR(50), Value VARCHAR(50));
CREATE TABLE O_Brands (BrandID INTEGER NOT NULL PRIMARY KEY, BrandName VARCHAR(50));
CREATE TABLE O_DeviceTypes (TypeID INTEGER NOT NULL PRIMARY KEY, TypeName VARCHAR(50));
CREATE TABLE O_SetOfCodes (SetOfCodesID INTEGER NOT NULL PRIMARY KEY, BrandID INTEGER, TypeID INTEGER,
    ModelName VARCHAR(50), Port VARCHAR(15), Version NUMERIC(4, 2), ControlType CHAR(2));
CREATE TABLE O_LinkExtenderInfo (SetOfCodesId INTEGER NOT NULL PRIMARY KEY, Extender INTEGER, IRPort INTEGER,
    ChannelID INTEGER);
CREATE TABLE O_CodeLink (CodeLinkID INTEGER NOT NULL PRIMARY KEY, SetOfCodesID INTEGER, CodeID INTEGER,
    FunctionName VARCHAR(50));
CREATE TABLE O_Codes (CodeID INTEGER NOT NULL PRIMARY KEY, IRCode VARCHAR(150), SerialCode VARCHAR(150),
    EthernetCode VARCHAR(150), IsRCSCode CHAR(1));
CREATE TABLE O_Activity (ActivityID INTEGER NOT NULL PRIMARY KEY, ActivitySequence INTEGER, ActivityName VARCHAR(50),
    IconImage BLOB, IsMediaActivity CHAR);
CREATE TABLE O_Activity_Components_Map (ActivityComponentID INTEGER NOT NULL PRIMARY KEY, ActivityID INTEGER,
    SetOfCodesID INTEGER);
CREATE TABLE O_HardKeys_Map (HardKeyID INTEGER NOT NULL PRIMARY KEY, ActivityID INTEGER, KeyID INTEGER,
    KeyName VARCHAR(50), KeySequence INTEGER, MacroID INTEGER);
CREATE TABLE O_Macro (MacroActionID INTEGER NOT NULL PRIMARY KEY, MacroID INTEGER, Action VARCHAR(50),
    ActionType VARCHAR(50), ActionSequence INTEGER);
CREATE TABLE O_Favorites (FavoriteID INTEGER NOT NULL PRIMARY KEY, FavoriteSequence INTEGER, ActivityID INTEGER,
    FavoriteName VARCHAR(50), FavoriteImage BLOB, Channel INTEGER, StartAction VARCHAR(50), StopAction VARCHAR(50),
    Delay FLOAT);
"""


def picture(width, height):
    """Return the text of a BMP file in which each pixel has another colour."""
    rows = b""
    for y in range(height):
        row = b"".join(bytes((40, 3 * y, 3 * x)) for x in range(width))
        rows += row + bytes(-len(row) % 4)
    data = (struct.pack("<2sIHHI", b"BM", 54 + len(rows), 0, 0, 54)
            + struct.pack("<IiiHHIIiiII", 40, width, height, 1, 24, 0, len(rows), 0, 0, 0, 0) + rows)
    return data.hex("-").upper()


INFO = [("CustomerName", "Example Customer"), ("ProjectName", "Example"), ("ProntoType", "TSU9200"),
        ("Details", ""), ("FileNamePath", "C:\\Example\\Example.mcf")]
PANEL = [("Tilt Sensor", "1"), ("LCD Backlight timeout", "20"), ("Key Backlight timeout", "10"), ("Key Volume", "3"),
         ("Display Brightness", "80")]
BRANDS = {1: "Acorn", 2: "Birch"}
TYPES = {1: "TV", 4: "DVD"}
# id: (brand, type, model, port, control type, extender, infrared port, channel)
DEVICES = {3: (1, 1, "A-100", "", "IR", 255, 0, 1), 7: (2, 4, "B-200", "1", "IR", 2, 3, 1)}
# id: (infrared, serial, Ethernet, protected)
CODES = {1: ("0000 006C", "", "", "0"), 2: ("INVENTED", "", "", "1"), 3: ("", "PLAY", "", "0"), 4: ("", "", "STOP", "0")}
# id: (device, code, name). The table needs more than one page.
FUNCTIONS = {n: (3, 1, f"Function {n}") for n in range(1, 81)}
FUNCTIONS |= {200: (7, 2, "Power"), 201: (7, 3, "Play"), 70000: (7, 4, "Stop")}
# id: (sequence, name, icon, media, devices). The sequence is not the order of the ids.
ACTIVITIES = {1: (101, "Watch a film", "", 1, [7, 3]), 2: (100, "Caf\u00e9 TV", picture(66, 50), 0, [3])}
# id: (activity, KeyID, name, sequence, macro)
KEYS = {1: (1, 0, None, 100, 1), 2: (1, 5, None, 101, 2), 3: (1, 6, None, 102, 3), 4: (1, 7, None, 103, 4),
        5: (1, 8, None, 104, 5), 6: (1, 9, None, 105, 6), 7: (1, 10, None, 106, 7), 8: (1, 11, None, 107, 8),
        9: (1, 12, None, 108, 9), 10: (1, 13, None, 109, 10), 11: (1, -1, "Subtitles", 110, 11),
        12: (1, 46, None, 111, 99), 13: (2, 100, "1", 100, 12), 14: (2, 101, "2", 99, 13)}
# macro: [(type, value)]
MACROS = {1: [("IR", "200"), ("Delay", "0.5"), ("IR", "1")], 2: [("IR", "201")], 3: [("PCX", "70000")],
          4: [("Sound", "100|1000|3")], 5: [("Delay", "2")], 6: [("JumpToMedia", "1")], 7: [("JumpToHome", "2")],
          8: [("JumpToMore", "11")], 9: [("JumpToFavorite", "1")], 10: [("NM", "1"), ("IR", "2")], 11: [("IR", "80")],
          12: [("IR", "7")], 13: [("IR", "1"), ("IR", "2")]}
# id: (sequence, activity, name, image, channel, start, stop, delay)
FAVORITES = {1: (101, 2, "News", picture(66, 50), 7, "1", "-1", 0.5), 2: (100, 2, "Sport", "", 12, "-1", "70000", 2)}


def quote(string):
    return '"' + string.replace("\\", "\\\\") + '"'


def function(target):
    device, _, name = FUNCTIONS[target]
    return f"{quote(DEVICES[device][2])} {quote(name)}"


def image(string):
    if not string:
        return ""
    data = bytes.fromhex(string.replace("-", ""))
    width, height = struct.unpack_from("<ii", data, 18)
    return f" image {width}x{height} {zlib.crc32(string.encode()):08x}"


def expected():
    lines = [f"info {quote(k)} {quote(v)}" for k, v in INFO] + [f"panel {quote(k)} {quote(v)}" for k, v in PANEL]
    for a, (_, name, icon, media, devices) in sorted(ACTIVITIES.items(), key=lambda item: item[1][0]):
        lines.append(f"activity {a} {quote(name)} media {media}{image(icon)}")
        lines += [f"  device {quote(DEVICES[d][2])}" for d in devices]
        for owner, number, label, _, macro in sorted(KEYS.values(), key=lambda key: key[3]):
            if owner != a:
                continue
            text = f"  key {number} {quote(label or '')}"
            lines.append(text + (f" favorite {quote(FAVORITES[int(label)][2])}" if number >= 100 else ""))
            for kind, value in MACROS.get(macro, []):
                target = {"IR": lambda: function(int(value)), "PCX": lambda: function(int(value)),
                          "NM": lambda: f"macro {value}", "JumpToHome": lambda: quote(ACTIVITIES[int(value)][1]),
                          "JumpToMore": lambda: quote(KEYS[int(value)][2]),
                          "JumpToFavorite": lambda: quote(FAVORITES[int(value)][2])}.get(kind, lambda: "-")()
                lines.append(f"    {kind} {quote(value)} {target}")
        for _, owner, name, icon, channel, start, stop, delay in sorted(FAVORITES.values()):
            if owner == a:
                start, stop = ("-" if target == "-1" else function(int(target)) for target in (start, stop))
                lines.append(f"  favorite {quote(name)} channel {channel} delay {delay} start {start} stop {stop}{image(icon)}")
    for d, (brand, kind, model, port, _, extender, ir_port, channel) in DEVICES.items():
        lines.append(f"device {d} {quote(BRANDS[brand])} {quote(TYPES[kind])} {quote(model)} port {quote(port)}"
                     f" extender {extender} {ir_port} {channel}")
        for f, (owner, code, name) in FUNCTIONS.items():
            if owner == d:
                ir, serial, ethernet, protected = CODES[code]
                kinds = [k for k, v in (("ir", ir), ("serial", serial), ("ethernet", ethernet)) if v]
                lines.append(f"  function {f} {quote(name)} " + " ".join(kinds + ["protected"] * (protected != "0")))
    return "\n".join(lines) + "\n"


def create(name, schema):
    (out / name).unlink(missing_ok=True)
    database = sqlite3.connect(out / name)
    database.executescript("PRAGMA page_size = 1024; PRAGMA auto_vacuum = FULL;" + schema)
    return database


out = pathlib.Path(sys.argv[1])
db = create("mcf-example.mcf", SCHEMA)


def insert(table, rows):
    for row in rows:
        db.execute(f"INSERT INTO {table} VALUES ({', '.join('?' * len(row))})", row)


insert("PSys_Attributes", [(1, "MCF_Version", "1.0.4")])
insert("O_ProjectInfo", INFO)
insert("O_ControlPanelSettings", PANEL)
insert("O_Brands", BRANDS.items())
insert("O_DeviceTypes", TYPES.items())
insert("O_SetOfCodes", [(d, v[0], v[1], v[2], v[3], 1.5, v[4]) for d, v in DEVICES.items()])
insert("O_LinkExtenderInfo", [(d, *v[5:]) for d, v in DEVICES.items()])
insert("O_CodeLink", [(f, *v) for f, v in FUNCTIONS.items()])
insert("O_Codes", [(c, *v) for c, v in CODES.items()])
insert("O_Activity", [(a, *v[:4]) for a, v in ACTIVITIES.items()])
insert("O_Activity_Components_Map", [(None, a, d) for a, v in ACTIVITIES.items() for d in v[4]])
insert("O_HardKeys_Map", [(k, *v) for k, v in KEYS.items()])
insert("O_Macro", [(None, m, value, kind, 100 + i) for m, steps in MACROS.items() for i, (kind, value) in enumerate(steps)])
insert("O_Favorites", [(f, *v) for f, v in FAVORITES.items()])
# The vendor program writes the bytes of a Windows code page.
db.execute("UPDATE O_Activity SET ActivityName = CAST(? AS TEXT) WHERE ActivityID = 2", (ACTIVITIES[2][1].encode("latin-1"),))
db.commit()
db.close()
(out / "mcf-example.expected.txt").write_text(expected(), encoding="utf-8")

db = create("other-schema.db", "CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes VALUES (1, 'A note');")
db.commit()
db.close()
