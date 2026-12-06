"""Lecteur RTPC v1 complet (pour global_animal_types.blo et reserve_X.bin)."""
import struct


def _prop(buf, p):
    h, raw, t = struct.unpack_from("<IIB", buf, p)
    if t == 1:
        v = raw
    elif t == 2:
        v = struct.unpack_from("<f", buf, p + 4)[0]
    elif t == 3:
        v = buf[raw:buf.index(b"\0", raw)].decode("utf-8", "replace")
    elif t in (4, 5, 6, 7, 8):
        n = {4: 2, 5: 3, 6: 4, 7: 9, 8: 16}[t]
        v = list(struct.unpack_from(f"<{n}f", buf, raw))
    elif t in (9, 10, 11):
        n = struct.unpack_from("<I", buf, raw)[0]
        f = {9: "I", 10: "f", 11: "B"}[t]
        v = list(struct.unpack_from(f"<{n}{f}", buf, raw + 4))
    elif t == 13:
        v = struct.unpack_from("<Q", buf, raw)[0]
    elif t == 14:
        n = struct.unpack_from("<I", buf, raw)[0]
        v = list(struct.unpack_from(f"<{n}Q", buf, raw + 4))
    else:
        v = raw
    return h, v, t


def node(buf, pos):
    name, off, pc, cc = struct.unpack_from("<IIHH", buf, pos)
    props, p = {}, off
    for _ in range(pc):
        h, v, t = _prop(buf, p)
        props[h] = v
        p += 9
    p += (4 - p % 4) % 4
    return {"hash": name, "props": props, "children": [node(buf, p + i * 12) for i in range(cc)]}


def load(path):
    buf = open(path, "rb").read()
    assert buf[:4] == b"RTPC"
    return node(buf, 8)
