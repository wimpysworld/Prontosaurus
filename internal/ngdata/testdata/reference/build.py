"""Write grey-example.bin, colour-example.bin and their expected text to the given directory."""
import pathlib
import struct
import sys

GREY, COLOUR = False, True
LEVELS = [0, 85, 170, 255]
# name: (bits, flags, transparent colour + 1, palette, rows), and the expected mode
PICTURES = {
    GREY: {
        "one": (1, 0x40, 2, [0, 255], [[1, 0, 0, 1, 1, 0, 1, 0, 1], [0, 1, 1, 0, 0, 1, 0, 1, 0]], "UpperLeftTransparency"),
        "two": (2, 0, 3, LEVELS, [[0, 1, 2], [3, 2, 1]], "TransparentColorIndex 10"),
        "four": (4, 0, 0, [n * 17 for n in range(16)], [[0, 5, 15], [10, 1, 14]], "NoTransparency"),
        "last": (4, 0, 1, [n * 17 for n in range(16)], [[0, 7], [8, 0]], "TransparentColorIndex 0"),
    },
    COLOUR: {
        "one": (2, 0x40, 1, [(0, 0, 0, 0), (200, 40, 10, 0), (9, 8, 7, 0)], [[0, 1, 2], [2, 1, 0]], "UpperLeftTransparency"),
        "two": (8, 0x80, 65535, [(1, 2, 3, 4), (250, 128, 0, 255)], [[0, 1, 1], [1, 1, 0]], "AlphaTransparency"),
        "four": (16, 0, 0, [], [[0xF800, 0x07E0, 0x001F], [0xFFFF, 0x1234, 0]], "NoTransparency"),
        "last": (24, 0x80, 1, [], [[(0xF81F, 0x80), (0x8410, 0xFF)], [(0x0841, 1), (0xFFFF, 0xFE)]], "AlphaTransparency"),
        "kept": (24, 0x80, 0, [], [[(0xF81F, 0x80), (0x8410, 0xFF)], [(0x0841, 0), (0xFFFF, 0xFE)]], "NoTransparency"),
        "corner": (8, 0xC0, 1, [(250, 128, 0, 7), (250, 128, 0, 255), (1, 2, 3, 0)], [[0, 1, 2], [2, 0, 1]], "UpperLeftTransparency"),
        "deep": (24, 0xC0, 0xF81F, [], [[(0xF81F, 0x80), (0x8410, 0xFF)], [(0xF81F, 0xFF), (0x0841, 0)]], "UpperLeftTransparency"),
        "solid": (8, 0x80, 0, [(1, 2, 3, 255), (250, 128, 0, 255)], [[0, 1, 1], [1, 1, 0]], "NoTransparency"),
    },
}
INK = {GREY: {"dark": 0, "mid": 5, "light": 10, "white": 15},
       COLOUR: {"dark": (0, 0, 0), "mid": (0, 128, 255), "light": (255, 255, 128), "white": (255, 255, 255)}}
FONTS = ["STANDARD 8", "STANDARD 10", "STANDARD 12", "STANDARD 14", "STANDARD 16", "NONE 0"]
CODE = bytes((0x00, 0x0F, 0x6C, 0x0A, 0xFF))

# name: (type, code set, brand, radio channel, extender)
DATABASES = {"tv": (2, 0x1F, 0x15B, 0, 15), "none": (0, 0, 0, None, None)}
# name: (kind, fields)
ACTIONS = {
    "code": ("ir", "Send", CODE, None), "timed": ("ir", None, CODE[:2], 2000),
    "database": ("db",), "special": ("dbs", 0x68, "tv"),
    "press": ("button", "TV", "Power"), "jump": ("jump", "DVD", "Discs"), "hard": ("key", "TV", 8),
    "wait": ("delay", 70000),
}
LISTS = {"empty": [], "power": ["press", "code", "wait", "timed"], "short": ["code"],
         "rest": ["database", "special", "jump", "hard"]}
# name: (kind, x, y, width, height, label, font, across, down, inks, pictures, list or function, function ID or status)
# Only the colour example has the pictures from "kept" on.
ITEMS = {
    "Power": ("BUTTON", 10, 60, 105, 45, "Power", 1, 0, 1, "white light dark mid", ["one", "one"], "power", 0x68),
    "Off": ("BUTTON", -12, -3, 60, 30, "Say \"no\" & <go>\r\n\x7f\xe9\\", 4, 1, 2, "dark white mid light", ["two"], "rest", 0),
    "Back": ("BUTTON", 5, 5, 9, 8, "", 0, 2, 0, "dark dark dark dark", [], 0x417, 0),
    "Logo": ("PANEL", 0, 0, 240, 40, "Power", 5, 0, 0, "mid light", ["four"], None, 0),
    "Lamp": ("PANEL", 1, 2, 3, 4, None, 2, 0, 0, "dark white", ["last"], 0x420, 0),
    "Clock": ("STATUSFIELD", 70, 3, 90, 9, None, 3, 2, 0, "dark mid", ["one", "two", "kept", "solid", "corner", "deep"], 0x100, "TIMESTATUS"),
}
STATUSES = {"TIMESTATUS": 1}
# name: items. The page has one of them too, and one is only in a frame.
FRAMES = {"Empty": [], "Group": ["Power", "Off", "Empty"]}
# name: (kind, KeyID, label, list or function, function ID, disabled)
KEYS = {
    "menu": ("FIRMKEY", 4, "Menu", "short", 0, False), "plain": ("FIRMKEY", 5, "Menu", None, 0, False),
    "gone": ("FIRMKEY", 6, "Gone", "empty", 0, True), "volume": ("HARDKEY", 8, None, "short", 7, False),
    "lost": ("HARDKEY", 9, None, "rest", 6, True), "home": ("HARDKEY", 25, None, 0x401, 0, False),
    "dead": ("HARDKEY", 22, None, 0x417, 0, True),
    # The keys of the system device that the disabled keys hold a copy of.
    "system gone": ("FIRMKEY", 6, "Gone", "empty", 0, False), "system lost": ("HARDKEY", 9, None, "rest", 6, False),
    "system dead": ("HARDKEY", 22, None, 0x417, 0, False),
}
# name: (items, next page, hidden)
PAGES = {"Main": (["Logo", "Power", "Off"], "More", False), "More": (["Off", "Back", "Lamp"], None, True),
         "Discs": (["Power", "Clock", "Group"], None, False)}
# name: (first page, next device, database, list, keys, hidden, width, height)
DEVICES = {
    "Home": ("Main", None, "none", None, [], False, 240, 320),
    "TV": ("Main", "DVD", "tv", "power", ["menu", "plain", "gone", "volume", "lost", "home", "dead"], False, 240, 320),
    "DVD": ("Discs", None, "tv", None, ["volume"], True, 2, 3),
    "Spare": (None, None, "none", None, [], False, 2, 3),
    "System": (None, None, "none", None, ["home", "system gone", "system lost", "system dead"], False, 240, 320),
}
TIMER = {GREY: "Night", COLOUR: None}


def rgb(value):
    return value if isinstance(value, tuple) else (value * 17,) * 3


class Data:
    """Records that refer to each other by name. A record starts at an even offset."""

    def __init__(self, colour):
        self.colour, self.records = colour, {}

    def add(self, name, form, *values):
        """A text in the values is the name of a record, and None is no record."""
        self.records[name] = (form, values)

    def bytes(self):
        places, at = {None: 0}, 0
        for name, (form, _) in self.records.items():
            places[name] = at
            at += struct.calcsize("<" + form) + 1 & ~1
        self.records["root"][1][16] = self.records["version"][1][1] = at
        out = b""
        for form, values in self.records.values():
            part = struct.pack("<" + form, *(places[v] if v is None or isinstance(v, str) else v for v in values))
            out += part + bytes(len(part) % 2)
        return out

    def table(self, name, kind, names):
        if not names:
            return 0
        self.add(name, f"{len(names)}I", *(kind + n for n in names))
        return name

    def text(self, text):
        if text is None:
            return None
        raw = text.encode("latin-1")
        self.add("text " + text, f"BB{len(raw)}sB", len(raw), 0x14, raw, 0)
        return "text " + text

    def list(self, name):
        if name is None:
            return None
        actions = LISTS[name]
        table = self.table("actions of " + name, "action ", actions) or "list " + name
        self.add("list " + name, "HI", len(actions), table)
        return "list " + name

    def picture(self, name):
        bits, flags, clear, palette, rows, _ = PICTURES[self.colour][name]
        body = b"".join(bytes(p) if isinstance(p, tuple) else bytes((p, 1, 2, 3)) for p in palette)
        for row in rows:
            if bits == 16:
                line = b"".join(struct.pack("<H", p) for p in row)
            elif bits == 24:
                line = b"".join(struct.pack("<HB", *p) for p in row)
            else:
                text = "".join(f"{p:0{bits}b}" for p in row)
                line = bytes(int(text[i:i + 8].ljust(8, "0"), 2) for i in range(0, len(text), 8))
            stride = len(line) + 2 & ~1
            body += line.ljust(stride, b"\x55")
        size = 20 + len(body)
        self.add("picture " + name, f"10H{len(body)}s", 0x1800, (size + 1 & ~1) - 4, 0x4D42, 100,
                 len(rows[0]), len(rows), stride, bits | flags, len(palette), clear, body)

    def item(self, name):
        kind, x, y, width, height, label, font, across, down, inks, pictures, target, function = ITEMS[name]
        pictures = [p for p in pictures if p in PICTURES[self.colour]]
        colours = [INK[self.colour][i] for i in inks.split()]
        colours = [int.from_bytes(bytes(c), "little") for c in colours] if self.colour else colours
        ink = "I" if self.colour else "B"
        system = isinstance(target, int)
        flags = across << 3 | down << 5 | system << 7
        label = self.text(label)
        if kind == "PANEL":
            self.add("item " + name, f"BBBB2{ink}4hIIH", flags, 0x20, font, 0, *colours, y, x, height, width,
                     "picture " + pictures[0] if pictures else None, label, target or 0)
            return
        table = self.table("pictures of " + name, "picture ", pictures)
        if kind == "BUTTON":
            self.add("item " + name, f"BB4{ink}4hBBIIIBB", flags, 0x30, *colours[2:], *colours[:2], height, width, y, x,
                     font, len(pictures), table, label, target if system else self.list(target), function, 0)
        else:
            self.add("item " + name, f"BBBB2{ink}4hBBIIHH", flags, 0x2C, font, 0, *colours, height, width, y, x,
                     len(pictures), 0, table, label, STATUSES[function], target)

    def key(self, name):
        kind, number, label, target, function, disabled = KEYS[name]
        firm, system = kind == "FIRMKEY", isinstance(target, int)
        flags = number | system << 7 | (disabled << 6 if self.colour else 0)
        form, values = "BBH", [flags, (0x34 if firm else 0x38) + (0 if self.colour else 2), function]
        if firm:
            form, values = form + "I", values + [self.text(label)]
        form, values = form + "I", values + [target if system else self.list(target)]
        if not self.colour:
            form, values = form + "HH", values + [0, int(disabled)]
        self.add("key " + name, form, *values)

    def action(self, name):
        kind, *fields = ACTIONS[name]
        number, value = {"ir": 0x30, "db": 0x31, "dbs": 0x33, "button": 5, "key": 6, "delay": 7, "jump": 10}[kind], "target of " + name
        if kind == "ir":
            text, code, duration = fields
            self.add(value, f"IHH{len(code)}s", self.text(text), 0x8000 if duration else 0, len(code), code)
            if duration:
                self.add("action " + name, "BBIHH", number, 0x0E, value, 0xAB00, duration)
                return
        elif kind == "dbs":
            self.add(value, "HHI", fields[0], 0, "database " + fields[1])
        elif kind == "key":
            self.add(value, "IH", "device " + fields[0], fields[1])
        elif kind in ("button", "jump"):
            self.add(value, "II", "device " + fields[0], ("item " if kind == "button" else "page ") + fields[1])
        else:
            value = fields[0] if fields else 0
        self.add("action " + name, "BBI", number, 0x08 if kind == "delay" else 0x0C, value)


def build(colour):
    d = Data(colour)
    timer = TIMER[colour]
    # bytes() sets the size, which is also in the version record.
    d.records["root"] = ("4sIBB13IBB", [
        b"PCCF", 0, 0, 3 if colour else 2, 0x89AB, 0, "version", "settings", 0, 0, "device Home", "device System", "device TV",
        "timers" if timer else None, "device Spare", 0, 0, 1, 0])
    d.records["version"] = ("20sI4H", [b"TSU", 0, 2026, 12 << 6 | 30, 10, 0])
    d.add("settings", "HHHHH", 0xC000, 0, 0, 0, 0)
    for name, (page, following, database, actions, keys, hidden, width, height) in DEVICES.items():
        d.add("device " + name, "BBHHhhIIIIIBBIII", hidden << 4, 0x82, height, width, 0, 0,
              following and "device " + following, d.text(name), 0, d.list(actions), page and "page " + page,
              len(keys), 0, d.table("keys of " + name, "key ", keys), "database " + database, 0)
    for name, (items, following, hidden) in PAGES.items():
        d.add("page " + name, "BBIIBBIIII", hidden << 3, 0x42, following and "page " + following, 0, 0, len(items),
              d.table("items of " + name, "item ", items), 0, d.text(name), 0)
    for name, (kind, code_set, brand, *radio) in DATABASES.items():
        d.add("database " + name, "BBHHBB", kind, 0, code_set, brand, *(0 if n is None else n + 1 for n in radio))
    for name in ITEMS:
        d.item(name)
    for name, items in FRAMES.items():
        d.add("item " + name, "BB4HIHI", 0, 0x74, 0, 0, 320, 240, 0, len(items), "items of frame " + name if items else 0)
        d.table("items of frame " + name, "item ", items)
    for name in KEYS:
        d.key(name)
    for name in ACTIONS:
        d.action(name)
    for name in PICTURES[colour]:
        d.picture(name)
    if timer:
        used = [0, 2004, 1 << 6 | 31, 23, 59 << 10 | 58 << 4, 0, 5 << 10, d.list("short"), d.list("empty"), 0,
                2004, 2 << 6 | 1, d.text(timer)]
        d.add("timers", "BB" + "HHHHHHHIIHHHI" + "32s" * 19, 20, 0, *used, *([b"\x10"] * 19))
    data = d.bytes()
    if not colour:
        return data + b"\xff"  # Back Up adds it.
    header = b"SEGHEAD"
    header += bytes((sum(header) & 255,))
    tag = b"CF1".ljust(7, b"\xff")
    header += tag + bytes((sum(tag) & 255,)) + b"01.00".ljust(10, b"\xff") + b"2026-12-30" + b"10: 0: 0"
    header += struct.pack("<BI", 0x38, 0x38 + len(data)) + b"\xff" * 4
    return header + struct.pack("<HB", sum(header) & 0xFFFF, 0xFF) + data


def quote(text):
    return '"' + "".join(c if " " <= c < "\x7f" and c not in '"\\' else f"\\x{ord(c):02x}" for c in text) + '"'


def expected(colour):
    lines, used = [], {k: set() for k in ("strings", "lists", "actions", "bitmaps", "items", "keys", "pages", "databases")}

    def text(value):
        used["strings"].add(value)
        return quote(value)

    def database(name):
        used["databases"].add(name)
        kind, code_set, brand, channel, extender = DATABASES[name]
        line = f"{kind:x} {code_set:x} {brand:x}"
        line += "" if channel is None else f" channel {channel:x}"
        return line + ("" if extender is None else f" extender {extender:x}")

    def actions(depth, name):
        if name is None:
            return
        used["lists"].add(name)
        lines.append("  " * depth + f"list of {len(LISTS[name])}")
        for a in LISTS[name]:
            kind, *fields = ACTIONS[a]
            used["actions"].add(a)
            if kind == "ir":
                label, code, duration = fields
                line = "BASICIRCODE " + (text(label) + " " if label else "") + " ".join([str(len(code)), *(f"{b:x}" for b in code)])
                line += f" for {duration}" if duration else ""
            elif kind == "dbs":
                line = f"SPECIFICDBCODE {fields[0]:x} " + database(fields[1])
            else:
                line = {"db": lambda: "DBCODE", "delay": lambda: f"Delay {fields[0]}",
                        "button": lambda: f"BUTTONALIAS {quote(fields[0])} {quote(ITEMS[fields[1]][5])}",
                        "jump": lambda: f"JUMPALIAS {quote(fields[0])} {quote(fields[1])}",
                        "key": lambda: f"KEYALIAS {quote(fields[0])} {fields[1]}"}[kind]()
            lines.append("  " * depth + "  " + line)

    def picture(name):
        used["bitmaps"].add(name)
        bits, flags, _, palette, rows, mode = PICTURES[colour][name]
        pixels = []
        for value in sum(rows, []):
            alpha = 255
            if palette:
                entry = palette[value] if colour else (palette[value],) * 3 + (0,)
                red, green, blue = entry[:3]
                alpha = entry[3] if flags & 0x80 else 255
            else:
                value, alpha = value if bits == 24 else (value, 255)
                red, green, blue = (value >> 11) * 8, (value >> 5 & 63) * 4, (value & 31) * 8
            pixels.append(f"{red:02x}{green:02x}{blue:02x}{alpha:02x}")
        mode += " png" if flags & 0x80 else ""
        return f"{len(rows[0])}x{len(rows)} {mode} " + " ".join(pixels)

    def item(name):
        used["items"].add(name)
        if name in FRAMES:
            lines.append(f"    FRAME of {len(FRAMES[name])}")
            for i in FRAMES[name]:
                item(i)
            return
        kind, x, y, width, height, label, font, across, down, inks, pictures, target, function = ITEMS[name]
        line = f"    {kind} " + (text(label) + " " if label is not None else "") + f"at {x},{y} size {width}x{height} {FONTS[font]} "
        line += ["CENTER", "LEFT", "RIGHT"][across] + " " + ["CENTER", "TOP", "BOTTOM"][down]
        for ink in inks.split():
            line += " {:02x}{:02x}{:02x}".format(*rgb(INK[colour][ink]))
        if kind == "STATUSFIELD":
            line += " " + function
        elif function:
            line += f" function {function:x}"
        lines.append(line + (f" system {target:x}" if isinstance(target, int) else ""))
        lines.extend("      picture " + picture(p) for p in pictures if p in PICTURES[colour])
        if not isinstance(target, int):
            actions(3, target)

    def key(name):
        used["keys"].add(name)
        kind, number, label, target, function, disabled = KEYS[name]
        line = f"  {kind} {number}" + (f" function {function:x}" if function else "")
        if disabled:
            lines.append(line)
            return
        line += " " + text(label) if label else ""
        lines.append(line + (f" system {target:x}" if isinstance(target, int) else ""))
        if not isinstance(target, int):
            actions(2, target)

    for start in ("Home", "TV", "Spare", "System"):
        while start:
            page, following, codes, action_list, keys, hidden, width, height = DEVICES[start]
            lines.append(f"device {text(start)} size {width}x{height} hidden {str(hidden).lower()} database " + database(codes))
            actions(1, action_list)
            for k in keys:
                key(k)
            while page:
                used["pages"].add(page)
                items, following_page, page_hidden = PAGES[page]
                lines.append(f"  page {text(page)} hidden {str(page_hidden).lower()}")
                for i in items:
                    item(i)
                page = following_page
            start = following
    if TIMER[colour]:
        lines.append(f"timer {text(TIMER[colour])} 000;2004/01/31 23:59:58 to 00:05:00 end 000;2004/02/01 false NONE false")
        actions(1, "short")
        actions(1, "empty")
    lines.append("records" + "".join(f" {k} {len(v)}" for k, v in used.items()))
    return "\n".join(lines) + "\n"


out = pathlib.Path(sys.argv[1])
for example, family in (("grey", GREY), ("colour", COLOUR)):
    (out / f"{example}-example.bin").write_bytes(build(family))
    (out / f"{example}-example.expected.txt").write_text(expected(family), encoding="ascii")
