"""Lecteur ADF minimal (Apex engine) pour les sauvegardes COTW. Prototype du parseur JS."""
import struct
import zlib

PRIM = {
    0x580D0A62: "b", 0x0CA2821D: "B", 0xD13FCF93: "h", 0x86D152BD: "H",
    0x192FE633: "i", 0x075E4E4F: "I", 0xAF41354F: "q", 0xA139E01F: "Q",
    0x7515A207: "f", 0xC609F663: "d",
}
T_STRING = 0x8955583E


def unpack_save(raw: bytes) -> bytes:
    """SAVE/COMP + zlib -> octets ADF (commençant à ' FDA')."""
    if raw[:4] == b"SAVE":
        raw = zlib.decompressobj().decompress(raw[32:])
    i = raw.find(b" FDA")
    if i < 0:
        raise ValueError("pas d'ADF")
    return raw[i:]


def parse(buf: bytes):
    u32 = lambda o: struct.unpack_from("<I", buf, o)[0]
    (_, ver, ic, io, tc, to, sc, so, nc, no, total) = struct.unpack_from("<4s10I", buf, 0)
    lens = buf[no:no + nc]
    names, p = [], no + nc
    for L in lens:
        names.append(buf[p:p + L].decode("utf-8", "replace"))
        p += L + 1
    strhash, p = {}, so
    for _ in range(sc):
        e = buf.index(b"\0", p)
        s = buf[p:e].decode("utf-8", "replace")
        p = e + 1
        h = struct.unpack_from("<Q", buf, p)[0]
        p += 8
        strhash[h] = s
    types, p = {}, to
    for _ in range(tc):
        meta, size, align, th = struct.unpack_from("<4I", buf, p)
        nm = names[struct.unpack_from("<Q", buf, p + 16)[0]]
        flags, eth, elen = struct.unpack_from("<3I", buf, p + 24)
        p += 36
        t = {"meta": meta, "size": size, "name": nm, "eth": eth, "elen": elen, "members": []}
        cnt = u32(p); p += 4
        if meta == 1:
            for _ in range(cnt):
                mn = names[struct.unpack_from("<Q", buf, p)[0]]
                mth, msz, moff, _dt, _dv = struct.unpack_from("<4IQ", buf, p + 8)
                t["members"].append((mn, mth, moff & 0xFFFFFF, moff >> 24))
                p += 32
        elif meta == 8:
            for _ in range(cnt):
                en = names[struct.unpack_from("<Q", buf, p)[0]]
                t["members"].append(en)
                p += 12
        types[th] = t
    out = {}
    for k in range(ic):
        b = io + k * 24
        _nh, th, off, size = struct.unpack_from("<4I", buf, b)
        nm = names[struct.unpack_from("<Q", buf, b + 16)[0]]
        inst = buf[off:off + size]
        out[nm] = read(inst, 0, th, types, strhash)
    return out


def read(d, pos, th, types, strhash, bit=0):
    if th in PRIM:
        return struct.unpack_from("<" + PRIM[th], d, pos)[0]
    if th == T_STRING:
        o = struct.unpack_from("<I", d, pos)[0]
        return d[o:d.index(b"\0", o)].decode("utf-8", "replace")
    t = types[th]
    m = t["meta"]
    if m == 1:
        return {mn: read(d, pos + mo, mt, types, strhash, mb) for mn, mt, mo, mb in t["members"]}
    if m in (3, 4):
        if m == 3:
            off, _fl, n = struct.unpack_from("<3I", d, pos)
        else:
            off, n = pos, t["elen"]
        et = t["eth"]
        if et in PRIM:
            fmt = PRIM[et]
            return list(struct.unpack_from(f"<{n}{fmt}", d, off))
        esz = types[et]["size"] if et in types else 8
        return [read(d, off + i * esz, et, types, strhash) for i in range(n)]
    if m == 7:
        v = int.from_bytes(d[pos:pos + t["size"]], "little")
        return (v >> bit) & 1
    if m == 8:
        v = struct.unpack_from("<I", d, pos)[0]
        return t["members"][v] if v < len(t["members"]) else v
    if m == 9:
        v = int.from_bytes(d[pos:pos + t["size"]], "little")
        return strhash.get(v, v)
    if m == 2:
        return struct.unpack_from("<Q", d, pos)[0]
    raise ValueError(f"type {t['name']} meta {m}")


if __name__ == "__main__":
    import sys, json
    data = parse(unpack_save(open(sys.argv[1], "rb").read()))
    s = json.dumps(data, default=str)
    print(s[: int(sys.argv[2]) if len(sys.argv) > 2 else 3000])
