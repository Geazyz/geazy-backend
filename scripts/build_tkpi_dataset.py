#!/usr/bin/env python3
"""Build data/datasets/tkpi_foods.json from the raw official TKPI scrape.

Input : JSONL produced by scripts/scrape_tkpi.py (Kemenkes TKPI, panganku.org)
Output: data/datasets/tkpi_foods.json (per-100g values, official TKPI codes)

Rules (kept deliberately simple and auditable):
  * food_id            = official TKPI code (e.g. "DR0014")
  * vitamin_a_mcg      = "Vitamin A retinol activity equivalents" (RAE) as published
  * protein_source     = "animal" / "plant" from the official animal/plant protein split
  * records without an energy value are dropped (not usable for nutrition maths)
  * legacy overlay: panganku publishes values truncated to whole numbers and
    often reports 0 for iron/zinc that the earlier TKPI 2017 table gives with
    decimals. For foods that exist in data/raw/tkpi_2017_legacy.json (same
    normalised name), the 2017 value replaces the panganku value when the
    panganku value is 0 (missing) or within 1.0 of it (truncation). The
    fields replaced are listed per food in "legacy_overlay". Vitamin A (RAE)
    and the animal/plant protein split always come from panganku.
  * values are NOT adjusted for edible portion (BDD): TKPI publishes per 100 g
    of the item as listed, and Geazy converts household measures to grams of
    the same listed item.

    python3 scripts/build_tkpi_dataset.py --raw /tmp/tkpi_raw.jsonl
"""
import argparse
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FIELDS = ["energy_kcal", "protein_g", "fat_g", "carbs_g", "fiber_g", "iron_mg", "zinc_mg", "calcium_mg", "vitamin_c_mg"]


def normalize(text):
    return re.sub(r"\s+", " ", text.lower().strip())


OVERLAY_FIELDS = ["protein_g", "fat_g", "carbs_g", "fiber_g", "iron_mg", "zinc_mg", "vitamin_c_mg"]


def match_key(name):
    name = re.sub(r"\(.*?\)", "", name.lower())
    name = re.sub(r"[^a-z0-9 ]", " ", name)
    return re.sub(r"\s+", " ", name).strip()


def protein_source(rec):
    animal, plant = rec.get("protein_animal_g", 0) or 0, rec.get("protein_plant_g", 0) or 0
    if animal > 0 and animal >= plant:
        return "animal"
    if plant > 0:
        return "plant"
    return "other"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--raw", required=True)
    ap.add_argument("--out", default=str(ROOT / "data/datasets/tkpi_foods.json"))
    args = ap.parse_args()

    legacy = {}
    legacy_path = ROOT / "data/raw/tkpi_2017_legacy.json"
    ambiguous = set()
    for old in json.loads(legacy_path.read_text()):
        key = match_key(old["name"])
        if key in legacy:
            ambiguous.add(key)
        legacy[key] = old
    foods, dropped = [], []
    seen = set()
    for line in Path(args.raw).read_text().splitlines():
        if not line.strip():
            continue
        rec = json.loads(line)
        code = rec["code"]
        if code in seen:
            continue
        seen.add(code)
        if "energy_kcal" not in rec:
            dropped.append(code)
            continue
        item = {
            "food_id": code,
            "name": rec["name"],
            "name_normalized": normalize(rec["name"]),
            "latin_name": rec.get("latin_name", ""),
            "category": rec["group"],
            "category_normalized": normalize(rec["group"]),
            "food_type": rec["type"],
            "protein_source": protein_source(rec),
        }
        for field in FIELDS:
            item[field] = rec.get(field, 0.0)
        item["vitamin_a_mcg"] = rec.get("vitamin_a_rae_mcg", 0.0)
        old = legacy.get(match_key(rec["name"]))
        overlay = []
        if old and match_key(rec["name"]) not in ambiguous:
            for field in OVERLAY_FIELDS:
                new_v, old_v = item[field], old[field]
                if old_v > 0 and (new_v == 0 or abs(old_v - new_v) < 1.0) and new_v != old_v:
                    item[field] = old_v
                    overlay.append(field)
        item["legacy_overlay"] = overlay
        item["unit_basis"] = "per 100g"
        foods.append(item)

    foods.sort(key=lambda f: f["food_id"])
    Path(args.out).write_text(json.dumps(foods, ensure_ascii=False, indent=0) + "\n")
    print(f"overlay applied to {sum(1 for f in foods if f['legacy_overlay'])} foods")
    print(f"wrote {len(foods)} foods, dropped {len(dropped)} without energy: {dropped[:10]}")


if __name__ == "__main__":
    main()
