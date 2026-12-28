"""Write xcf-example.xcf and xcf-example.expected.txt to the given directory."""
import json
import pathlib
import struct
import sys
import xml.sax.saxutils
import zipfile
import zlib


def png(width, height, pixel):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = b"".join(b"\0" + bytes(pixel) * width for _ in range(height))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


# The free text has two lines, and the second one holds a field name. It cannot start with
# "Version:", because the vendor editors then open the file empty.
COMMENT = "Type:9600\nVersion:006.001\nMyDb:1\nComments:Example for tests\nThe text Version:004.001 is only a comment here"
LIBRARY = ("example.js", b"/*!\n * @title Example library\n * @author Prontosaurus\n * @version 1.0\n */\n"
           b"function twice(n) {\r\n\treturn n * 2;\r\n}\n")
# The line ends are LF and CRLF, and the script has the end mark of a CDATA section.
SCRIPT = "// Prontosaurus wrote this example.\nvar order = [0, 2];\r\n\tvar more = order[order[0]]>1;\n"

# id: (width, height, pixel). A record with an id has gaps before it, as in real files.
IMAGES = {2: (6, 4, (20, 120, 220, 255)), 5: (50, 30, (240, 160, 40, 128))}
# The colours of every control. Only a button and a firm key have the pressed one.
COLOUR, PRESSED, TEXT = (30, 40, 50), (90, 100, 110), (250, 240, 230)
# id: (model, ExtenderID, name). The vendor editors know the models Basic and Advanced only.
EXTENDERS = {7: ("Advanced", 0, "Rack")}
# id: (control type, brand, device type, model, extender, port, functions)
# The id of a function is unique in the whole file.
# A function is ("ir", name, code, protected) or ("serial", name, command, type, repeat, delay).
DEVICES = {
    3: ("IR", "Example", "TV", "Screen 1", None, "IrPort", {
        1: ("ir", "Power", "0000 006D 0002 0000 0010 0020 0030 0040", False),
        4: ("ir", "Louder", "eecf0080000102030405060708090a0b", True)}),
    8: ("RS", "Example", "Lighting", "Lamp 2", 7, "SerialPort", {
        9: ("serial", "Lamp on", "ON\\r", "Ascii", False, 100)}),
}
# An action list is (id, {id: action}). An action is ("function", device, function),
# ("jump", kind, activity, page), ("delay", ms) or ("channel", channel, device, start, end, delay).
LOUDER = (31, {32: ("function", 3, 4), 33: ("delay", 250)})
# id: (kind, position, size, ...). The label is (text, symbol, size, style, alignment).
PLAIN = "Middle Center"
ITEMS_MAIN = {
    41: ("Panel", (0, 0), (640, 40), None, ("Caf\u00e9 & cinema", None, 18, "Bold", "Middle Left")),
    42: ("Group", {
        43: ("Button", (-4, 60), (120, 48), (2, 5), ("Power", None, 14, None, PLAIN), "powerButton", SCRIPT,
             (34, {35: ("function", 3, 1), 36: ("jump", "PageJump", 21, 25)}), None),
        44: ("Button", (130, 60), (120, 48), None, ("", "\uf0a0", 14, None, PLAIN), "", "", LOUDER, "VolumeUp")}),
    45: ("SystemItem", (560, 0), (80, 40), "PageNrStatus", (2, 5), 2, ("", None, 12, None, PLAIN)),
}
ITEMS_MORE = {
    51: ("Button", (10, 60), (120, 48), (5, 5), ("Channel 12", None, 14, None, "Top Center"), "", "",
         (37, {38: ("channel", 12, 3, 1, 4, 300), 39: ("jump", "PageUpJump", None, None)}), None),
}
# id: (KeyID, "HardKey", None or (action list, script name, script)) or
# (KeyID, "FirmKey", action list, position, size, images, label). A firm key also has a HardKey record with its actions.
KEYS_SYSTEM = {12: (8, "HardKey", ((15, {16: ("delay", 100)}), "", "")), 13: (9, "HardKey", None)}
KEYS_WATCH = {61: (8, "HardKey", (LOUDER, "volumeUp", "")), 62: (9, "HardKey", None),
              63: (4, "FirmKey", (64, {}), (0, 435), (128, 60), (2, 5), ("Menu", None, 14, None, PLAIN))}
# id: (kind, name, hidden, script name, script, repeat interval, items)
PAGES_SYSTEM = {11: ("System", "System", False, "", "", 0, {})}
PAGES_WATCH = {24: ("Normal", "Main", False, "main", "", 5000, ITEMS_MAIN),
               25: (None, "More", True, "", "", 0, ITEMS_MORE)}
# id: (kind, name, model, library, start actions, pages, keys, script name, script)
ACTIVITIES = {
    1: ("System", "System", "TSU9600", False, None, PAGES_SYSTEM, KEYS_SYSTEM, "", ""),
    21: ("Normal", "Watch", "TSU9600", True, (22, {23: ("function", 8, 9)}), PAGES_WATCH, KEYS_WATCH, "watch",
         "var ready = true;"),
}


def tag(name, *content, **attributes):
    """Return an element. The content is elements, one text, or nothing. None is left out."""
    return name, attributes, [c for c in content if c is not None]


def script(text):
    """Return a script as the vendor editors store it."""
    return tag("Script", b"<![CDATA[" + text.replace("]]>", "]]]]><![CDATA[>").encode() + b"]]>")


def write(node, depth=0):
    """Return the bytes of an element, with CRLF and two spaces for each level."""
    name, attributes, content = node
    pad = b"  " * depth
    start = name + "".join(f' {key}="{value}"' for key, value in attributes.items())
    if not content or content == [""]:
        return pad + f"<{start} />\r\n".encode()
    first = content[0]
    if isinstance(first, tuple):
        inside = b"\r\n" + b"".join(write(child, depth + 1) for child in content) + pad
    else:
        inside = first if isinstance(first, bytes) else xml.sax.saxutils.escape(str(first)).encode()
    return pad + f"<{start}>".encode() + inside + f"</{name}>\r\n".encode()


def pair(name, values):
    return tag(name, " ".join(map(str, values)))


def truth(value):
    return "True" if value else "False"


def label(value):
    text, symbol, size, style, alignment = value
    return tag("Label",
               tag("Font", tag("FontName", "ProntoMaestro"), tag("FontSize", size),
                   tag("FontStyle", tag(style) if style else None)),
               tag("Symbol", symbol or " "), tag("Text", text), tag("UsesSymbol", truth(symbol).lower()),
               pair("TextColor", TEXT), tag("TextAlignment", alignment))


def use(device, function, **attributes):
    return tag("Function", tag("DeviceId", device), tag("FunctionId", function),
               tag("LastValidFunctionName", DEVICES[device][6][function][1]), **attributes)


def action(key, value):
    kind, *fields = value
    if kind == "function":
        return use(*fields, Id=key)
    if kind == "delay":
        return tag("Delay", fields[0], Id=key)
    if kind == "jump":
        jump, activity, page = fields
        return tag("Jump", tag(jump), tag("ActivityId", activity) if activity else None,
                   tag("PageId", page) if page else None, Id=key)
    channel, device, start, end, delay = fields
    return tag("ChannelMacro", tag("Channel", channel), tag("DeviceId", device),
               tag("Start", use(device, start, Id=key + 100)), tag("End", use(device, end, Id=key + 200)),
               tag("Delay", delay, Id=key + 300), Id=key)


def action_list(value):
    return tag("ActionList", *(action(*a) for a in value[1].items()), Id=value[0]) if value else None


def area(position, size, pressed):
    return [pair("Position", position), pair("Dimension", size), pair("BackgroundColor", COLOUR),
            pair("BackgroundColorPressed", PRESSED) if pressed else None]


def images(value):
    return [tag("ImageId", value[0]), tag("ImagePressedId", value[1])] if value else []


def item(key, value):
    kind, *fields = value
    if kind == "Group":
        content = [item(*i) for i in fields[0].items()]
    elif kind == "Panel":
        position, size, image, text = fields
        content = [*area(position, size, False), tag("ImageId", image) if image else tag("Transparent"), label(text),
                   tag("ScriptName")]
    elif kind == "SystemItem":
        position, size, status, shown, default, text = fields
        content = [tag("Type", status), *area(position, size, False), *(tag("ImageId", i) for i in shown),
                   tag("DefaultImageId", default), label(text)]
    else:
        position, size, shown, text, name, body, actions, linked = fields
        content = [*area(position, size, True), *images(shown), label(text), tag("ScriptName", name, ReadOnly="False"),
                   script(body), action_list(actions), tag("HardKeyLinkEnabled", truth(linked)),
                   tag("KeyId", linked or "Home_RC54Exit")]
    return tag("Item", tag(kind, *content), Id=key)


def key_records(key, value):
    key_id, kind, *fields = value
    own = None
    if kind == "FirmKey":
        actions, position, size, shown, text = fields
        yield from key_records(key, (key_id, "HardKey", (actions, "", "")))
        content = [*area(position, size, True), *images(shown), label(text)]
    elif fields[0]:
        actions, name, body = fields[0]
        own, content = tag("NoPunchThrough"), [action_list(actions), tag("ScriptName", name), script(body)]
    else:
        content = []
    yield tag("Key", tag("KeyID", key_id), own, tag(kind, *content), Id=key)


def page(key, value):
    kind, name, hidden, script_name, body, interval, items = value
    return tag("Page", tag(kind) if kind else None, tag("Name", name), tag("Hidden") if hidden else None,
               tag("ScriptName", script_name), script(body), tag("ScriptRepeatInterval", interval),
               tag("Items", *(item(*i) for i in items.items())), Id=key)


def settings():
    """Return invented settings. The network name and the password are not real."""
    network = tag("IPConfiguration", tag("DHCP"))
    return tag("ControlPanelSettings", tag("TimeFormat", "24H"), tag("TimeZone", 29), tag("DayLightSavingTime", "On"),
               tag("WiFiSettings", tag("Enabled", "true"), tag("TimeOut", 3), tag("SSID", "example-network"),
                   tag("Channel", 1), tag("Mode", "Managed"), tag("Roaming", tag("Strategy", "Default")),
                   tag("RescanInterval", 0), tag("Encryption", "WPA"), tag("PassPhrase", "example-password"), network),
               tag("EthernetSettings", tag("Enabled", "false"), network), tag("Language", "English"),
               tag("PickUpSensor", "On"), tag("AnimationMode", "None"), tag("GeneralVolume", "Level1"),
               tag("ButtonVolume", "Level1"), tag("LCDTimeOut", 20), tag("LCDAutoDim", 0),
               tag("LCDBacklightBrightness", "Level3"), tag("KeyBacklightTimeOut", 15),
               tag("FirmkeysBehaviour", "TurnDisplayOnOnly"), tag("CursorkeysBehaviour", "SendIROnly"),
               tag("ScrollAreaTop", "0 60"), tag("ScrollAreaBottom", "639 459"), tag("ProjectName", "Example"))


def activity(key, value):
    kind, name, model, library, actions, pages, keys, script_name, body = value
    system = [settings(), tag("FontName", "ProntoMaestro")] if kind == "System" else []
    includes = [tag("Script", tag("FileName", LIBRARY[0]), Id=1, AutoInclude="True")] if library else []
    return tag("Activity", tag(kind, *system), tag("Name", name), tag("ProntoType", model), tag("Includes", *includes),
               action_list(actions), tag("Pages", *(page(*p) for p in pages.items())),
               tag("Keys", *(record for k in keys.items() for record in key_records(*k))), tag("ScriptName", script_name), script(body), Id=key)


def function(key, value):
    kind, name, *fields = value
    if kind == "ir":
        code, protected = fields
        content = tag("Ir", tag("Protected") if protected else None, tag("IrCode", code),
                      tag("Duration", tag("WhilePressed")))
    else:
        command, form, repeat, delay = fields
        content = tag("Serial", tag("Command", command), tag("CommandType", form), tag("Repeat", truth(repeat)),
                      tag("RepeatDelay", delay))
    return tag("Function", content, tag("Name", name), Id=key)


def device(key, value):
    control, brand, kind, model, extender, port, functions = value
    return tag("Device", tag("ControlType", control), tag("Brand", brand), tag("DeviceType", kind), tag("Model", model),
               tag("Location"), tag("ExtenderId", extender) if extender else None, tag("ExtenderPort", tag(port), Number=1),
               tag("PortSettings", tag("Rs232Parity", "None"), tag("Rs232Databits", 8), tag("Rs232BaudRate", 9600),
                   tag("Rs232Stopbits", 0)),
               tag("Functions", *(function(*f) for f in functions.items())),
               tag("Delays", tag("Delay", tag("General", 500), Id=1), tag("Delay", tag("PowerOn", 5000), Id=2)), Id=key)


def config():
    root = tag("ConfigurationFile",
               tag("Images", *(tag("Image", tag("FileName", f".\\Bitmaps\\Bitmap_id{i}.png"), Id=i) for i in IMAGES)),
               tag("Extenders", *(tag("Extender", tag("Model", model), tag("ExtenderID", number), tag("Name", name), Id=i)
                                  for i, (model, number, name) in EXTENDERS.items())),
               tag("Devices", *(device(*d) for d in DEVICES.items())),
               tag("Activities", *(activity(*a) for a in ACTIVITIES.items())), Version="6.1")
    # Real files have no line end after the root.
    return b'<?xml version="1.0" encoding="utf-8"?>\r\n' + write(root).removesuffix(b"\r\n")


def expected():
    lines = []

    def line(depth, *parts):
        lines.append("  " * depth + " ".join(str(p) for p in parts if p != ""))

    def script_line(depth, name, body):
        if name or body:
            line(depth, "script", json.dumps(name), json.dumps(body))

    def function_name(target, key):
        return f"{json.dumps(DEVICES[target][3])} {json.dumps(DEVICES[target][6][key][1])}"

    def action_lines(depth, value):
        for kind, *fields in value[1].values() if value else ():
            if kind == "function":
                line(depth, "Function", function_name(*fields))
            elif kind == "delay":
                line(depth, "Delay", fields[0])
            elif kind == "jump":
                jump, target, target_page = fields
                line(depth, "Jump", jump, json.dumps(ACTIVITIES[target][1]) if target else "",
                     json.dumps(ACTIVITIES[target][5][target_page][1]) if target_page else "")
            else:
                channel, target, start, end, delay = fields
                line(depth, "ChannelMacro", channel, json.dumps(DEVICES[target][3]), "delay", delay,
                     "start", function_name(target, start), "end", function_name(target, end))

    def label_text(value):
        text, symbol, size, style, alignment = value
        return " ".join(filter(None, [json.dumps(text), f"symbol {json.dumps(symbol)}" if symbol else "",
                                      f"font ProntoMaestro {size}", style, alignment]))

    def place(position, size, pressed=False):
        colours = [COLOUR, PRESSED, TEXT] if pressed else [COLOUR, TEXT]
        text = " ".join(",".join(map(str, c)) for c in colours)
        return f"at {position[0]},{position[1]} size {size[0]}x{size[1]} colours {text}"

    def shown_images(value):
        return "images " + " ".join(map(str, value)) if value else ""

    def item_lines(depth, items):
        for key, (kind, *fields) in items.items():
            if kind == "Group":
                line(depth, "item", key, kind)
                item_lines(depth + 1, fields[0])
            elif kind == "Panel":
                position, size, image, text = fields
                line(depth, "item", key, kind, label_text(text), place(position, size),
                     shown_images([image]) if image else "transparent")
            elif kind == "SystemItem":
                position, size, status, shown, default, text = fields
                line(depth, "item", key, kind, status, label_text(text), place(position, size), shown_images(shown),
                     "default", default)
            else:
                position, size, shown, text, name, body, actions, linked = fields
                line(depth, "item", key, kind, label_text(text), place(position, size, True), shown_images(shown),
                     f"linked {linked}" if linked else "")
                script_line(depth + 1, name, body)
                action_lines(depth + 1, actions)

    line(0, "comment", json.dumps(COMMENT))
    line(0, "type 9600 version 6.1")
    for key, value in IMAGES.items():
        line(0, "image", key, json.dumps(f".\\Bitmaps\\Bitmap_id{key}.png"), "member", len(png(*value)), "bytes")
    for key, (model, number, name) in EXTENDERS.items():
        line(0, "extender", key, json.dumps(model), number, json.dumps(name))
    for key, (control, brand, kind, model, extender, _, functions) in DEVICES.items():
        line(0, "device", key, control, json.dumps(brand), json.dumps(kind), json.dumps(model),
             f"extender {json.dumps(EXTENDERS[extender][2])}" if extender else "")
        for number, (form, name, *fields) in functions.items():
            if form == "ir":
                line(1, "function", number, json.dumps(name), "code", json.dumps(fields[0]),
                     "protected" if fields[1] else "")
            else:
                line(1, "function", number, json.dumps(name), "serial", fields[1], json.dumps(fields[0]))
    for key, (kind, name, model, library, actions, pages, keys, script_name, body) in ACTIVITIES.items():
        line(0, "activity", key, kind, json.dumps(name), model)
        if library:
            line(1, "library", json.dumps(LIBRARY[0]), "member", len(LIBRARY[1]), "bytes")
        action_lines(1, actions)
        for number, (form, title, hidden, page_script, page_body, interval, items) in pages.items():
            line(1, "page", number, form or "", json.dumps(title), "hidden" if hidden else "",
                 f"repeat {interval}" if interval else "")
            script_line(2, page_script, page_body)
            item_lines(2, items)
        for number, (key_id, form, *fields) in keys.items():
            if form == "FirmKey":
                _, position, size, shown, text = fields
                line(1, "key", number, "HardKey", key_id, "own")
                line(1, "key", number, form, key_id, label_text(text), place(position, size, True), shown_images(shown))
                continue
            line(1, "key", number, form, key_id, "own" if fields[0] else "")
            if fields[0]:
                script_line(2, *fields[0][1:])
                action_lines(2, fields[0][0])
        script_line(1, script_name, body)
    return "\n".join(lines) + "\n"


def member(name):
    info = zipfile.ZipInfo(name, (2026, 12, 27, 12, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 0
    return info


out = pathlib.Path(sys.argv[1])
with zipfile.ZipFile(out / "xcf-example.xcf", "w") as archive:
    archive.writestr(member("ConfigEdit.xml"), config())
    for number, image in IMAGES.items():
        archive.writestr(member(f"Bitmaps/Bitmap_id{number}.png"), png(*image))
    archive.writestr(member(f"Libraries/{LIBRARY[0]}"), LIBRARY[1])
    archive.comment = COMMENT.encode("ascii")
(out / "xcf-example.expected.txt").write_text(expected(), encoding="ascii")
