"""Construit data.json pour le tracker à partir :
- des fichiers du jeu (global_animal_types.blo, reserve_X.bin) extraits par Mod Builder ;
- de la config d'Animal Population Changer - Revived (MIT) : furs, trophées, niveaux.
"""
import json
import os
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import rtpc
from jhash import hash32

# Dossier « org » du COTW Mod Builder (fichiers d'origine du jeu) et fichier de textes du jeu
ORG = Path(os.environ.get("COTW_ORG", "/mnt/user-data/uploads/d/_COTW modbuilder/_internal/org"))
APC = Path(os.environ.get("COTW_APC", "apc/config"))  # dossier config d'Animal Population Changer – Revived

animals = json.load(open(APC / "animal_details.json"))
names = json.load(open(APC / "animal_names.json"))
fur_names = json.load(open(APC / "fur_names.json"))
reserves = json.load(open(APC / "reserve_details.json"))

blo = rtpc.load(ORG / "global/global_animal_types.blo")
blo_animals = blo["children"][0]["children"]
id2key = {v["species_id"]: k for k, v in animals.items()}

SPECIAL = ("albino", "melanistic", "leucistic", "piebald", "dilute", "hybrid", "mottled",
           "spirit", "fabled", "great_one", "pseudo", "erythristic", "golden", "crested")


def fur_label(key):
    return fur_names.get(key, {}).get("fur_name") or key.replace("_", " ").title()


def rarity(key, p):
    if p < 0.002:
        return 3  # très rare (≤ 0,2 %)
    if p < 0.02:
        return 2  # rare (< 2 %)
    return 0  # commun


import re as _re
blo_by_id = {a["props"].get(0x19B8918C): a for a in blo_animals}


def norm(s):
    return _re.sub(r"[^a-z]", "", s.lower().replace("animal_visual_variation_", ""))


def game_variations(cfg):
    a = blo_by_id.get(cfg.get("species_id"))
    if not a:
        return []
    vs = [c for c in a["children"] if c["props"].get(0xD31AB684) == "VisualVariationSettings"]
    if not vs:
        return []
    return [{"n": norm(c["props"].get(0xF336B29F, "")), "w": c["props"].get(0xD8A03DB0), "r": c["props"].get(0xC82AF7B4, 0)}
            for c in vs[0]["children"]]


matched = unmatched = 0
species = {}
for key, cfg in animals.items():
    gv = game_variations(cfg)
    genders = {}
    for g, gc in cfg["gender"].items():
        tot = gc["fur_total_probability"] or 1
        lst = []
        for fk, w in gc["furs"].items():
            nk = norm(fk)
            cands = [v for v in gv if v["n"] == nk] or [v for v in gv if v["n"] == _re.sub(r"\d+$", "", nk)] \
                or [v for v in gv if v["w"] == w and (v["n"].startswith(nk[:4]) or nk.startswith(v["n"][:4]))]
            if cands:
                r = cands[0]["r"]; matched += 1
            else:
                p = w / tot
                r = 3 if p < 0.002 else 2 if p < 0.01 else 1 if p < 0.05 else 0
                unmatched += 1
            if g.startswith("great_one"):
                r = 3
            lst.append([fk, fur_label(fk), w, r])
        genders[g] = lst
    male_hi = cfg["gender"]["male"]["score_high"]
    fem_hi = cfg["gender"]["female"]["score_high"]
    dlow = cfg["trophy"]["diamond"]["score_low"]
    dg = "both" if male_hi >= dlow and fem_hi >= dlow else "male" if male_hi >= dlow else "female" if fem_hi >= dlow else "none"
    species[key] = {
        "name": names.get(key, {}).get("animal_name", key.replace("_", " ").title()),
        "cls": cfg.get("ammo_class"),
        "levels": len(cfg.get("level", [])),
        "furs": genders,
        "tot": {g: gc["fur_total_probability"] for g, gc in cfg["gender"].items()},
        "diamond": round(dlow, 3),
        "dgender": dg,
        "trophy": {t: round(v["score_low"], 3) for t, v in cfg["trophy"].items()},
        "greatone": any(g.startswith("great_one") for g in cfg["gender"]),
        "lv": [round(l[0], 3) for l in cfg.get("level", [])],
    }

# Hash des noms d'espèces (journal de chasse) et des fourrures
harvest_species, variations = {}, {}
for a in blo_animals:
    sid = a["props"].get(0x19B8918C)
    loc = a["props"].get(0x766B788E)
    if loc and sid in id2key:
        harvest_species[hash32(loc)] = id2key[sid]


def walk(n):
    v = n["props"].get(0xF336B29F)
    if isinstance(v, str):
        label = v.replace("animal_visual_variation_", "").replace("_", " ").title()
        variations[hash32(v)] = label
    for c in n["children"]:
        walk(c)


walk(blo)

# Population : NameHashId (nœud de reserve_X.bin) -> espèce ; noms de réserves
popnode = {}
schedules = {}
targets = {}
POP_KEYS = (0x63F5F198, 0x2A439C8A, 0x0C99856C, 0x9A76518B)


def count_animals(n):
    return sum(v for k, v in n["props"].items() if k in POP_KEYS) + sum(count_animals(c) for c in n["children"])
reserve_out = {}
for f in sorted((ORG / "settings/hp_settings").glob("reserve_*.bin")):
    idx = int(re.findall(r"\d+", f.name)[0])
    r = rtpc.load(f)
    tab = [c for c in r["children"] if c["hash"] == 0x1DB9A1B5]
    if not tab:
        continue
    popnode[idx] = {}
    targets.setdefault(idx, {})
    for c in tab[0]["children"]:
        sid = c["props"].get(0x19B8918C)
        if sid in id2key:
            popnode[idx][str(c["hash"])] = id2key[sid]
            targets[idx][id2key[sid]] = targets[idx].get(id2key[sid], 0) + count_animals(c)
            for ch in c["children"]:
                slots = [g["props"] for g in ch["children"] if 0xF40793E7 in g["props"]]
                if slots:
                    schedules.setdefault(idx, {})[id2key[sid]] = sorted(
                        [round(x[0xF40793E7], 2), x.get(0xC7A5A4ED, 0)] for x in slots)

removed = []
for rk, rv in reserves.items():
    sp = rv["species"]
    t = targets.get(rv["index"])
    if t:  # le jeu fait foi : une espèce sans aucun animal prévu n'est pas chassable ici
        removed += [(rv["reserve_name"], k) for k in sp if t.get(k, 0) == 0]
        sp = [k for k in sp if t.get(k, 0) > 0]
    reserve_out[rv["index"]] = {"key": rk, "name": rv["reserve_name"], "species": sp}
print("espèces retirées (population prévue nulle) :", removed)


# --- Armes : hash -> nom lisible (anglais, comme dans le jeu) ---
TYPES = [("sa_rifle_ar15", "AR-15 rifle"), ("sa_rifle_ar10", "AR-10 rifle"), ("ba_airrifle", "Air rifle"),
         ("ba_rifle", "Bolt-action rifle"), ("sa_rifle", "Semi-auto rifle"), ("ss_rifle", "Single-shot rifle"),
         ("la_rifle", "Lever-action rifle"), ("la_shotgun", "Lever-action shotgun"), ("ou_shotgun", "O/U shotgun"),
         ("sxs_rifle", "Double rifle"), ("sxs_shotgun", "Side-by-side shotgun"), ("pump_shotgun", "Pump shotgun"),
         ("sa_shotgun", "Semi-auto shotgun"), ("revolver", "Revolver"), ("pistol_sa", "Pistol"), ("pistol", "Pistol"),
         ("compound_bow", "Compound bow"), ("recurve_bow", "Recurve bow"), ("longbow", "Longbow"), ("crossbow", "Crossbow"),
         ("caplock_muzzleloader", "Muzzleloader"), ("drilling_combination", "Drilling"), ("rifle_br_combination", "Combination rifle"),
         ("ba_shotgun", "Bolt-action shotgun"), ("break_action", "Break-action")]
CAL = {"243": ".243", "25_06": ".25-06", "3006": ".30-06", "30_06": ".30-06", "7_62": "7.62x39", "7mm": "7mm", "338": ".338",
       "500": ".500", "22lr": ".22 LR", "17mr": ".17 HMR", "22_250": ".22-250", "454": ".454", "410m": ".410", "1887": "10 GA",
       "470ne": ".470 NE", "300": ".300", "308": ".308", "223": ".223", "577_450": ".577/.450", "3030_type2": ".30-30",
       "3030": ".30-30", "357m": ".357", "12ga": "12 GA", "16ga": "16 GA", "20ga": "20 GA", "45": ".45", "270": ".270",
       "10mm": "10mm", "165lb": "165 lb", "70lb": "70 lb", "60lb": "60 lb", "orpheus": "Orpheus", "mosin_nagant": "Mosin-Nagant",
       "300_wby": ".300 Wby", "303": ".303", "6_5mm": "6.5mm", "375": ".375", "450": ".450", "22h": ".22 Hornet", "22": ".22",
       "22m": ".22 Mag", "44": ".44", "50": ".50", "7_62x54": "7.62x54"}


try:
    import yaml as _yaml
    _NM = _yaml.safe_load(open(Path(ORG).parent / "name_map.yaml", encoding="utf-8")).get("weapon", {})
except Exception:
    _NM = {}


def weapon_name(key):
    k0 = key.replace("equipment_weapon_", "")
    if k0 in _NM and _NM[k0].get("name"):
        return _NM[k0]["name"]
    mm = _re.match(r"(.+?)_(\d\d)$", k0)
    if mm and mm.group(1) in _NM:
        e = _NM[mm.group(1)]
        n = (e.get("variant") or {}).get(mm.group(2)) or e.get("name")
        if n:
            return n
    k = k0
    m = _re.match(r"(.+?)_(\d\d)$", k)
    var = 1
    if m:
        k, var = m.group(1), int(m.group(2))
    label, rest = None, k
    for pre, lab in TYPES:
        if k == pre or k.startswith(pre + "_"):
            label, rest = lab, k[len(pre):].lstrip("_")
            break
    if label is None:
        label, rest = k.replace("_", " ").title(), ""
    cal = CAL.get(rest, rest.replace("_", " ").upper() if rest else "")
    name = (label + " " + cal).strip()
    return name + (f" #{var}" if var > 1 else "")


weapons = {}
for f in ["settings/hp_settings/equipment_stats_ui.bin", "settings/hp_settings/equipment_data.bin"]:
    for key in set(_re.findall(rb"equipment_weapon_[a-z0-9_]+", open(ORG / f, "rb").read())):
        key = key.decode()
        if _re.search(r"_(name|description|alpha|unlock_hint)$|var\d", key):
            continue
        weapons[str(hash32(key))] = weapon_name(key)

# ---------- Traductions (fichier de textes du jeu : settings/hp_settings/string_ids.stringlookup) ----------
i18n = {"fr": {"sp": {}, "fur": {}, "res": {}, "lvl": []}, "en": {"lvl": []}}
STR = Path(os.environ.get("COTW_STRINGS", "/mnt/user-data/uploads/d/COTW_Mods/string_ids.stringlookup"))
RES_ALIAS = {"Sundarpatan Nepal Hunting Reserve": "Sundarpatan Hunting Reserve",
             "Tórr nan Sìthean Hunting Reserve": "Tòrr nan Sìthean Hunting Estate",
             "Intisuyu Peru Hunting Reserve": "Intisuyu Hunting Reserve",
             "Emerald Coast": "Emerald Coast Australia"}
if STR.exists():
    from adf import parse as _parse
    _r = _parse(STR.read_bytes())["stringlookup"]
    _T = bytes((x + 256) % 256 for x in _r["Text"])
    _L = [{q["Hash"]: q["TextOffset"] for q in l["SortedPairs"]} for l in _r["Languages"]]  # 0 = anglais, 1 = français

    def _tx(lang, h):
        o = _L[lang].get(h)
        if o is None:
            return None
        return _T[o:_T.index(b"\0", o)].decode("utf-8", "replace").strip()

    # Casse des mots français : un mot est un nom propre s'il apparaît surtout avec une majuscule en milieu de phrase
    _cap, _low = {}, {}
    for h in _L[1]:
        t = _tx(1, h) or ""
        if t.isupper() or len(t) < 12:
            continue
        for w in _re.findall(r"(?<=[a-zàâçéèêëîïôûùüÿœ,;] )([A-ZÀ-Ýa-zà-ÿœ]+)", t):
            (_cap if w[0].isupper() else _low)[w.lower()] = (_cap if w[0].isupper() else _low).get(w.lower(), 0) + 1

    def fr_case(t):
        parts = _re.split(r"(\s+|-|'|’)", t.lower())
        out, first = [], True
        for w in parts:
            if w and w[0].isalpha():
                if first or _cap.get(w, 0) > 2 * _low.get(w, 0) + 1:
                    w = w[0].upper() + w[1:]
                first = False
            out.append(w)
        return "".join(out)

    for h, key in harvest_species.items():
        f = _tx(1, h)
        if f:
            i18n["fr"]["sp"][key] = fr_case(f)
    _en_up = {}
    for h in _L[0]:
        _en_up.setdefault((_tx(0, h) or "").upper(), h)

    def fur_fr(key, label):
        h = hash32("animal_visual_variation_" + key) if key else None
        f = _tx(1, h) if h is not None else None
        if not f:
            hh = _en_up.get(label.upper())
            f = _tx(1, hh) if hh is not None else None
        if not f:
            m_ = _re.match(r"^(.*?)\s+(\d+)$", label)
            if m_:
                base = fur_fr(None, m_.group(1))
                return base + " " + m_.group(2) if base else None
            return None
        return fr_case(f)

    for s_ in species.values():
        for fl in s_["furs"].values():
            for f in fl:
                if f[1] not in i18n["fr"]["fur"]:
                    t = fur_fr(f[0], f[1])
                    if t:
                        i18n["fr"]["fur"][f[1]] = t
    for h, label in variations.items():
        if label not in i18n["fr"]["fur"] and _tx(1, h):
            i18n["fr"]["fur"][label] = fr_case(_tx(1, h))
    _en_idx = {}
    for h in _L[0]:
        _en_idx.setdefault(_tx(0, h), h)
    for r in reserve_out.values():
        h = _en_idx.get(RES_ALIAS.get(r["name"], r["name"]))
        if h is not None and _tx(1, h):
            i18n["fr"]["res"][r["key"]] = _tx(1, h)
    lv = {}
    for h in _L[0]:
        m_ = _re.match(r"^(\d+) – (.+)$", _tx(0, h) or "")
        if m_:
            lv[int(m_.group(1))] = (_tx(0, h).split(" – ", 1)[1], (_tx(1, h) or "").split(" – ", 1)[-1])
    for n in range(1, 11):
        e, f = lv.get(n, (None, None))
        if n == 10:
            e, f = "FABLED", "LÉGENDAIRE"
        i18n["en"]["lvl"].append(e.title() if e else "")
        i18n["fr"]["lvl"].append((f[:1] + f[1:].lower()) if f else "")
    print("traductions FR : espèces", len(i18n["fr"]["sp"]), "fourrures", len(i18n["fr"]["fur"]), "réserves", len(i18n["fr"]["res"]))
else:
    print("ATTENTION : fichier de textes absent, pas de traduction")

data = {
    "i18n": i18n,
    "species": species,
    "reserves": reserve_out,
    "harvestSpecies": {str(k): v for k, v in harvest_species.items()},
    "variations": {str(k): v for k, v in variations.items()},
    "popNodes": popnode,
    "schedules": schedules,
    "weapons": weapons,
}
out = Path(__file__).parent / "data.json"
out.write_text(json.dumps(data, separators=(",", ":"), ensure_ascii=False))
print("fourrures rapprochées du jeu", matched, "sans correspondance", unmatched)
print("espèces", len(species), "réserves", len(reserve_out), "harvest", len(harvest_species),
      "variations", len(variations), "popNodes", len(popnode), "taille", out.stat().st_size)
