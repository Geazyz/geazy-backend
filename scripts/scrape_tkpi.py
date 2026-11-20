#!/usr/bin/env python3
"""Scrape the official Kemenkes TKPI database (panganku.org) into a raw JSONL.

Source: Data Komposisi Pangan Indonesia, Kementerian Kesehatan RI
(https://www.panganku.org). robots.txt allows crawling (`Allow: /`). The
crawler is deliberately polite: few workers, a delay between requests, an
identifying User-Agent, and a resumable cache.

    python3 scripts/scrape_tkpi.py --out /tmp/tkpi_raw.jsonl
"""
import argparse
import html
import http.cookiejar
import json
import re
import threading
import time
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

BASE = "https://www.panganku.org/id-ID"
UA = "geazy-dataset-builder/1.0 (non-commercial research; +https://github.com/Geazyz)"

LABELS = {
    "Air": "water_g", "Energi": "energy_kcal", "Total Protein": "protein_g",
    "Protein Hewani": "protein_animal_g", "Protein (Nabati": "protein_plant_g",
    "Lemak": "fat_g", "Karbohidrat": "carbs_g", "Serat": "fiber_g",
    "Kalsium": "calcium_mg", "Besi": "iron_mg", "Seng": "zinc_mg",
    "Vitamin A retinol activity equivalents": "vitamin_a_rae_mcg",
    "Retinol": "retinol_mcg", "Beta-carotene": "beta_carotene_mcg",
    "Vitamin C": "vitamin_c_mg",
}


class Client:
    def __init__(self):
        jar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
        self.opener.addheaders = [("User-Agent", UA)]

    def get(self, url, data=None):
        body = urllib.parse.urlencode(data).encode() if data else None
        for attempt in range(4):
            try:
                with self.opener.open(url, body, timeout=40) as r:
                    return r.read().decode("utf-8", "ignore")
            except Exception:
                time.sleep(2 * (attempt + 1))
        raise RuntimeError(f"failed: {url}")


def list_foods(client):
    page = client.get(f"{BASE}/semua_nutrisi")
    foods = []
    for row in re.findall(r"<tr>(.*?)</tr>", page, flags=re.S):
        cells = [html.unescape(re.sub(r"<[^>]+>", "", c)).strip() for c in re.findall(r"<td[^>]*>(.*?)</td>", row, flags=re.S)]
        if len(cells) == 5:
            foods.append({"code": cells[1], "name": cells[2], "group": cells[3], "type": cells[4]})
    return foods


def text_of(page):
    t = re.sub(r"<script.*?</script>|<style.*?</style>|<textarea.*?</textarea>", "", page, flags=re.S)
    t = re.sub(r"<[^>]+>", "|", t)
    t = html.unescape(re.sub(r"\s+", " ", t))
    return re.sub(r"(\| ?)+", "|", t)


def parse_number(raw):
    """Parse a TKPI number as published on panganku.org.

    The site mixes formats: fixed decimals ("31.0", "0.00") and Indonesian
    thousands separators ("1.077" means 1077, "1.712.00" is a typo for
    1712.00). A value with exactly three digits after a single dot and a
    non-zero leading group is therefore a thousands separator.
    """
    raw = raw.replace(",", ".")
    if re.fullmatch(r"[1-9]\d{0,2}\.\d{3}", raw):
        return float(raw.replace(".", ""))
    if raw.count(".") > 1:
        head, _, tail = raw.rpartition(".")
        raw = head.replace(".", "") + "." + tail
    return float(raw)


def parse_detail(page):
    t = text_of(page)
    out = {}
    m = re.search(r"Nama Latin\|:\s*\|([^|]*)\|", t)
    out["latin_name"] = m.group(1).strip() if m else ""
    m = re.search(r"dapat dimakan\s*\|?\s*([\d.,]+)\s*%", t)
    out["edible_pct"] = float(m.group(1).replace(",", ".")) if m else 100.0
    for label, key in LABELS.items():
        m = re.search(re.escape(label) + r"[^:]{0,40}:\s*(-?[\d.,]+)", t)
        if m:
            out[key] = parse_number(m.group(1))
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--workers", type=int, default=4)
    ap.add_argument("--delay", type=float, default=0.15)
    args = ap.parse_args()

    out = Path(args.out)
    done = set()
    if out.exists():
        done = {json.loads(l)["code"] for l in out.read_text().splitlines() if l.strip()}
    foods = list_foods(Client())
    print(f"{len(foods)} foods listed, {len(done)} cached", flush=True)
    todo = [f for f in foods if f["code"] not in done]
    lock = threading.Lock()
    counter = {"n": 0}
    local = threading.local()

    def work(food):
        if not hasattr(local, "c"):
            local.c = Client()
        time.sleep(args.delay)
        page = local.c.get(f"{BASE}/view", {"haha": food["code"]})
        rec = {**food, **parse_detail(page)}
        with lock, out.open("a") as fh:
            fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
            counter["n"] += 1
            if counter["n"] % 250 == 0:
                print(f"{counter['n']}/{len(todo)}", flush=True)

    with ThreadPoolExecutor(args.workers) as ex:
        list(ex.map(work, todo))
    print("done", flush=True)


if __name__ == "__main__":
    main()
