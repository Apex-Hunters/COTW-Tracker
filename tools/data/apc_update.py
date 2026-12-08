"""Met à jour la config d'Animal Population Changer – Revived (furs, scores, trophées)
à partir du global_animal_types.blo d'une nouvelle version du jeu.

Portage sans dépendance de `update_global_animal_data()` d'APC Revived (MIT, apc/hacks2.py) :
mêmes règles de regroupement des fourrures par sexe, mêmes clés, mêmes seuils de trophées.
Les niveaux (« level ») d'APC sont conservés ; pour une espèce nouvelle, ils sont estimés
à partir d'une espèce proche (voir LEVEL_MODEL) et marqués "level_estimated".

Usage : python apc_update.py <global_animal_types.blo> <dossier config APC> <dossier sortie>
"""
import json
import re
import sys
from collections import defaultdict
from pathlib import Path
from string import digits

sys.path.insert(0, str(Path(__file__).parent))
import rtpc

P = {  # hash de propriété -> nom (comme apc/hacks2.py)
    0x19B8918C: "species_id", 0x1473B179: "_class", 0x766B788E: "full_name", 0xD31AB684: "name",
    0x69E88C57: "gender", 0x27808D4A: "ammo_class", 0xDAA06641: "great_one", 0x29F241F4: "weight_high",
    0x87EA42C8: "weight_low", 0xE3062A0E: "score_high", 0x140687D8: "score_low", 0x73EAD679: "index",
    0xF336B29F: "variation_name", 0xD8A03DB0: "probability", 0xC82AF7B4: "rarity", 0xEB13FCD3: "great_one",
    0x1D9C7E9B: "male_modelc", 0x67015616: "female_modelc", 0xDD74DBB8: "diffuse_texture",
}

# Noms anglais du jeu pour les espèces ajoutées (sinon dérivés de la clé)
NAMES_EN = {"wild_hog": "Wild Hog", "scimitar_horned_oryx": "Scimitar-Horned Oryx",
            "ankole_watusi": "Ankole-Watusi", "pere_davids_deer": "Père David's Deer"}

# Espèce nouvelle -> espèce existante dont on reprend la forme des niveaux (répartition des poids)
LEVEL_MODEL = {"wild_hog": "feral_pig", "scimitar_horned_oryx": "gemsbok",
               "ankole_watusi": "banteng", "pere_davids_deer": "fallow_deer"}


def props(n):
    return {P[k]: v for k, v in n["props"].items() if k in P}


def table(animal, cls):
    for c in animal["children"]:
        if props(c).get("_class") == cls:
            return c
    return None


def parse_animal(a):
    p = props(a)
    out = {"species_id": p["species_id"], "name": p["name"], "ammo_class": p.get("ammo_class"),
           "scoring": {}, "furs": [], "truracs": False}
    st = table(a, "CAnimalTypeScoringSettings")
    for c in (st["children"] if st else []):
        cp = props(c)
        if cp.get("_class") == "SAnimalTypeScoringDistributionSettings":
            g = "male" if cp["gender"] == 0 else "female"
            if cp.get("great_one") == 1:
                g = "great_one_" + g
            out["scoring"][g] = cp
        if cp.get("_class") == "SAnimalTypeScoringFeatureData":
            out["truracs"] = True
    ft = table(a, "CAnimalTypeVisualVariationSettings")
    for c in (ft["children"] if ft else []):
        cp = props(c)
        if cp.get("_class") == "SAnimalTypeVisualVariation":
            out["furs"].append(cp)
    return out


def trailing_digit(s):
    for ch in reversed(s):
        if ch.isdigit():
            return ch
    for w, d in {"one": "1", "two": "2", "three": "3", "four": "4", "five": "5",
                 "six": "6", "seven": "7", "eight": "8", "nine": "9"}.items():
        if s.endswith(w):
            return d
    return None


FUR_MAP = {
    "eastern_grey_kangaroo": {0: "grey"}, "eurasian_brown_bear": {5: "albino_boss", 7: "albino"},
    "fallow_deer": {0: "piebald_2", 1: "dark", 2: "spotted", 10: "dark_2", 12: "spotted_2", 18: "piebald"},
    "feral_goat": {5: "dark_brown", 8: "mixed", 10: "white_brown"},
    "feral_pig": {2: "black_spots", 9: "dark_brown", 4: "dark_brown_2"},
    "goldeneye": {4: "hybrid_2", 5: "hybrid_1"}, "iberian_mouflon": {3: "brown", 4: "brown_2"},
    "mule_deer": {4: "piebald_2", 5: "piebald"}, "northern_red_muntjac": {0: "red"},
    "rock_ptarmigan": {1: "mottled"}, "springbok": {1: "black_brown_2"}, "wild_yak": {8: "albino_2"},
}


def map_fur_key(fur, animal, gender):
    if animal in ("wild_boar", "roe_deer") and gender.startswith("great_one_"):
        return f"{animal}_great_one_{trailing_digit(fur['variation_name'])}"
    return FUR_MAP.get(animal, {}).get(fur.get("index"))


def fur_variant(fur, gender):
    if "diffuse_texture" in fur:
        t = fur["diffuse_texture"].split("/")[-1].removesuffix("_dif.tga").removesuffix("_diff.tga")
        if v := trailing_digit(t):
            return v
        if t.split("_")[-1] == fur["key"]:
            return "1"
    g = gender.removeprefix("great_one_")
    if f"{g}_modelc" in fur:
        m = fur[f"{g}_modelc"].split("/")[-1].removesuffix(".modelc")
        if v := trailing_digit(m):
            return v
        if m.split("_")[-1].endswith(fur["key"].replace("_", "")):
            return "1"
    return None


def format_furs(a):
    groups = {"male": ([0, 1], False), "female": ([0, 2], False),
              "great_one_male": ([0, 1], True), "great_one_female": ([0, 2], True)}
    merged = {}
    for g, (gs, go) in groups.items():
        lst = [dict(f) for f in a["furs"] if f.get("gender") in gs and bool(f.get("great_one")) == go]
        if a["name"] == "whitetail_deer" and go:
            lst += [dict(f) for f in a["furs"] if f.get("gender") in gs
                    and f["variation_name"].endswith(("_tan", "_brown", "_dark_brown"))]
        if lst:
            merged[g] = lst
    for g, furs in merged.items():
        seen = defaultdict(list)
        for i, f in enumerate(furs):
            f["key"] = f["variation_name"].removeprefix("animal_visual_variation_").rstrip(digits)
            seen[f["key"]].append(i)
        for key, idx in seen.items():
            if len(idx) > 1:
                for i in idx:
                    f = furs[i]
                    if mk := map_fur_key(f, a["name"], g):
                        f["key"] = mk
                    elif (v := fur_variant(f, g)) and v.isdigit() and v != "1":
                        f["key"] = f["key"] + "_" + v
    out = {}
    for g in groups:
        if g in merged:
            furs = {}
            for f in merged[g]:
                furs[f["key"]] = f.get("probability", 0)
            out[g] = {"fur_total_probability": sum(f.get("probability", 0) for f in merged[g]), "furs": furs}
    return out


def trophy(gender_data):
    sc, wt = [], []
    for g, d in gender_data.items():
        if g.startswith("great_one"):
            continue
        v = (d.get("score_low", 0), d.get("score_high", 0), d.get("weight_low", 0), d.get("weight_high", 0))
        if all(x > 0 for x in v):
            sc.append(v[:2]); wt.append(v[2:])
    if not sc:
        return None
    smin, smax = min(s[0] for s in sc), max(s[1] for s in sc)
    wmin, wmax = min(w[0] for w in wt), max(w[1] for w in wt)
    pct = lambda v: round(smin + v * (smax - smin), 3)
    wp = lambda v: round(wmin + v * (wmax - wmin), 3)
    t = {}
    for name, lo, hi in (("bronze", None, .2), ("silver", .2, .6), ("gold", .6, .9), ("diamond", .9, None)):
        t[name] = {"score_low": round(smin, 3) if lo is None else pct(lo),
                   "score_high": round(smax, 3) if hi is None else round(pct(hi) - .001, 3),
                   "weight_low": round(wmin, 3) if lo is None else wp(lo),
                   "weight_high": wmax if hi is None else round(wp(hi) - .001, 3)}
    return t


def format_animal(a):
    d = {"species_id": a["species_id"], "ammo_class": a["ammo_class"], "gender": defaultdict(dict)}
    for g, fd in format_furs(a).items():
        d["gender"][g].update(fd)
    for g, s in a["scoring"].items():
        sd = {k: round(s.get(k, 0.0), 3) for k in ("score_low", "score_high", "weight_low", "weight_high")}
        if g.startswith("great_one_") and sd["score_low"] == 0:
            d["gender"].pop(g, None)
            continue
        d["gender"][g].update(sd)
    order = ["male", "female", "great_one_male", "great_one_female"]
    # un Great One sans aucune fourrure n'existe pas en jeu (ex. oryx femelle au patch 9.4)
    d["gender"] = {g: d["gender"][g] for g in order if g in d["gender"]
                   and (not g.startswith("great_one") or d["gender"][g].get("furs"))}
    if a["truracs"]:
        d["truracs"] = True
    d["trophy"] = trophy(d["gender"])
    return d


def estimate_levels(new, model):
    """Reprend la forme des niveaux de `model` (part de l'étendue de poids) sur l'étendue de `new`."""
    def span(cfg):
        w = [(g["weight_low"], g["weight_high"]) for k, g in cfg["gender"].items()
             if not k.startswith("great_one") and g.get("weight_high", 0) > 0]
        return min(x[0] for x in w), max(x[1] for x in w)
    m0, m1 = span(model)
    n0, n1 = span(new)
    out = []
    for lo, hi in model["level"]:
        a = round(n0 + (lo - m0) / (m1 - m0) * (n1 - n0), 3)
        b = round(n0 + (hi - m0) / (m1 - m0) * (n1 - n0), 3)
        out.append([a, b])
    for i in range(1, len(out)):  # niveaux jointifs
        out[i][0] = round(out[i - 1][1] + 0.001, 3)
    out[0][0], out[-1][1] = n0, n1
    return out


def main():
    blo, cfg_dir, out_dir = Path(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3])
    details = json.loads((cfg_dir / "animal_details.json").read_text())
    names = json.loads((cfg_dir / "animal_names.json").read_text())
    furn = json.loads((cfg_dir / "fur_names.json").read_text())
    root = rtpc.load(blo)
    animals = [parse_animal(a) for a in root["children"][0]["children"]]
    animals = [a for a in animals if a["scoring"] and a["furs"]]
    changed, added = [], []
    for a in sorted(animals, key=lambda a: a["name"]):
        new = format_animal(a)
        k = a["name"]
        if k not in details:
            details[k] = new
            added.append(k)
        else:
            old = details[k]
            for g, nd in new["gender"].items():  # mêmes fourrures dans le même ordre : garder les noms d'APC
                od = old["gender"].get(g, {})
                if list(od.get("furs", {}).values()) == list(nd.get("furs", {}).values()):
                    nd["furs"] = od["furs"]
            if json.dumps(old["gender"], sort_keys=True) != json.dumps(new["gender"], sort_keys=True):
                changed.append(k)
            for key in ("ammo_class", "trophy", "truracs"):
                if new.get(key):
                    old[key] = new[key]
            old["gender"] = new["gender"]
            old["species_id"] = new["species_id"]
        details[k] = dict(sorted(details[k].items()))
        if k in NAMES_EN:
            names[k] = {"animal_name": NAMES_EN[k]}
        names.setdefault(k, {"animal_name": " ".join(s.capitalize() for s in re.split("_|-", k))})
        for g in details[k]["gender"].values():
            for f in g.get("furs", {}):
                furn.setdefault(f, {"fur_name": " ".join(s.capitalize() for s in re.split("_|-", f))})
    for k in added:
        m = LEVEL_MODEL.get(k)
        if m and details.get(m, {}).get("level"):
            details[k]["level"] = estimate_levels(details[k], details[m])
            details[k]["level_estimated"] = True
    out_dir.mkdir(parents=True, exist_ok=True)
    for f, d in (("animal_details.json", details), ("animal_names.json", names), ("fur_names.json", furn)):
        (out_dir / f).write_text(json.dumps(dict(sorted(d.items())), indent=2, ensure_ascii=False))
    print("espèces modifiées :", changed)
    print("espèces ajoutées :", added)


if __name__ == "__main__":
    main()
