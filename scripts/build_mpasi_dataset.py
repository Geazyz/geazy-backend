#!/usr/bin/env python3
"""Re-point household_ingredients.json and mpasi_recipes.json to official TKPI
codes (data/tkpi_ingredient_map.json) and recompute every recipe's
base_nutrients deterministically from tkpi_foods.json.

    python3 scripts/build_mpasi_dataset.py
"""
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
D = ROOT / "data/datasets"


def r2(v):
    return round(v + 1e-9, 2)


def main():
    foods = {f["food_id"]: f for f in json.loads((D / "tkpi_foods.json").read_text())}
    mapping = {k: v for k, v in json.loads((ROOT / "data/tkpi_ingredient_map.json").read_text()).items() if not k.startswith("_")}
    for key, code in mapping.items():
        assert code in foods, f"{key} -> unknown TKPI code {code}"

    household = json.loads((D / "household_ingredients.json").read_text())
    for h in household:
        code = mapping[h["ingredient_key"]]
        h["tkpi_food_id"] = code
        h["tkpi_food_name"] = foods[code]["name"]
    (D / "household_ingredients.json").write_text(json.dumps(household, ensure_ascii=False, indent=2) + "\n")

    recipes = json.loads((D / "mpasi_recipes.json").read_text())
    for rec in recipes:
        total = dict(energy_kcal=0, protein_g=0, animal_protein_g=0, fat_g=0, carbs_g=0,
                     iron_mg=0, zinc_mg=0, calcium_mg=0, vitamin_a_mcg=0, vitamin_c_mg=0)
        for ing in rec["ingredients"]:
            code = mapping[ing["ingredient_key"]]
            ing["tkpi_food_id"] = code
            f, k = foods[code], ing["grams"] / 100.0
            for n in ("energy_kcal", "protein_g", "fat_g", "carbs_g", "iron_mg", "zinc_mg", "calcium_mg", "vitamin_a_mcg", "vitamin_c_mg"):
                total[n] += f[n] * k
            if f["protein_source"] == "animal":
                total["animal_protein_g"] += f["protein_g"] * k
        rec["base_nutrients"] = {n: r2(v) for n, v in total.items()}
    (D / "mpasi_recipes.json").write_text(json.dumps(recipes, ensure_ascii=False, indent=2) + "\n")
    print(f"updated {len(household)} household ingredients, {len(recipes)} recipes")


if __name__ == "__main__":
    main()
