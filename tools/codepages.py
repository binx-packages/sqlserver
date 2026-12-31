#!/usr/bin/env python3
"""Writes rows/codepages/*.bx, the characters of each Windows code page, from
Python's own tables:

    python3 tools/codepages.py

Every character takes three bytes of its text: a shorter one has spaces before it,
and three spaces are a place without a character."""
import os

HERE = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "rows", "codepages")
ONE = {437: "cp437", 850: "cp850", 874: "cp874", 1250: "cp1250", 1251: "cp1251", 1252: "cp1252",
       1253: "cp1253", 1254: "cp1254", 1255: "cp1255", 1256: "cp1256", 1257: "cp1257", 1258: "cp1258"}
TWO = {932: ("cp932", "Japanese"), 936: ("gbk", "Chinese, simplified"),
       949: ("cp949", "Korean"), 950: ("cp950", "Chinese, traditional")}


def cell(text):
    b = text.encode("utf-8") if text else b""
    if len(text or "") != 1 or len(b) > 3:
        return "   "
    return " " * (3 - len(b)) + text


def char(codec, data, keep=True):
    try:
        return data.decode(codec)
    except UnicodeDecodeError:
        # Windows keeps the control characters that a page leaves empty.
        return chr(data[0]) if keep and len(data) == 1 and 0x80 <= data[0] < 0xA0 else ""


def escape(row):
    out = ""
    for c in row:
        if c in '\\"{}':
            out += "\\" + c
        elif ord(c) < 32 or 0x7F <= ord(c) <= 0xA0 or 0x200B <= ord(c) <= 0x200F or ord(c) == 0xAD:
            out += "\\u{%x}" % ord(c)
        else:
            out += c
    return out


def write(name, text):
    with open(os.path.join(HERE, name), "w", encoding="utf-8") as f:
        f.write(text)


# The pages of one byte: 128 characters each, for the bytes from 128 on.
out = "/*\n  The code pages of one byte: what the bytes from 128 to 255 are. Three bytes for\n" \
      "  each character, with spaces before a shorter one. Written by tools/codepages.py.\n*/\n"
for page, codec in ONE.items():
    row = "".join(cell(char(codec, bytes([b]))) for b in range(128, 256))
    out += '\nlet PAGE_%d = "%s"\n' % (page, escape(row))
write("single.bx", out)

for page, (codec, words) in TWO.items():
    rows = []
    for lead in range(129, 255):
        rows.append("".join(cell(char(codec, bytes([lead, t]))) for t in range(64, 255)))
    alone = "".join(cell(char(codec, bytes([b]), False)) for b in range(128, 256))
    if page == 936:
        alone = cell("€") + alone[3:]
    out = "/*\n  Code page %d (%s). ROWS has a line for each first byte from 129 on, with the\n" \
          "  characters of the second bytes from 64 on; ALONE has the bytes that stand by\n" \
          "  themselves, from 128 on. Written by tools/codepages.py.\n*/\n" % (page, words)
    out += '\nlet ALONE = "%s"\n\nlet ROWS = [\n' % escape(alone)
    out += "".join('  "%s",\n' % escape(r.rstrip(" ")) for r in rows)
    write("cp%d.bx" % page, out + "]\n")
