#!/usr/bin/env python3
"""Verify data/datasets/who_lms_standards.json against the official WHO files.

Downloads the WHO Child Growth Standards "expanded tables" (z-score, LMS) for
WFA, LHFA, WFL and WFH from who.int and compares every L/M/S value with our
dataset. Exits non-zero on any mismatch. Uses only the Python stdlib.

    python3 scripts/verify_who_lms.py
"""
import json
import re
import sys
import urllib.request
import zipfile
import io
import xml.etree.ElementTree as ET
from pathlib import Path

BASE = "https://cdn.who.int/media/docs/default-source/child-growth/child-growth-standards/indicators"
SOURCES = {
    ("wfa", "male"): f"{BASE}/weight-for-age/expanded-tables/wfa-boys-zscore-expanded-tables.xlsx",
    ("wfa", "female"): f"{BASE}/weight-for-age/expanded-tables/wfa-girls-zscore-expanded-tables.xlsx",
    ("lhfa", "male"): f"{BASE}/length-height-for-age/expandable-tables/lhfa-boys-zscore-expanded-tables.xlsx",
    ("lhfa", "female"): f"{BASE}/length-height-for-age/expandable-tables/lhfa-girls-zscore-expanded-tables.xlsx",
    ("wfl", "male"): f"{BASE}/weight-for-length-height/expanded-tables/wfl-boys-zscore-expanded-table.xlsx",
    ("wfl", "female"): f"{BASE}/weight-for-length-height/expanded-tables/wfl-girls-zscore-expanded-table.xlsx",
    ("wfh", "male"): f"{BASE}/weight-for-length-height/expanded-tables/wfh-boys-zscore-expanded-tables.xlsx",
    ("wfh", "female"): f"{BASE}/weight-for-length-height/expanded-tables/wfh-girls-zscore-expanded-table.xlsx".replace("table.xlsx", "tables.xlsx"),
}
NS = {"m": "http://schemas.openxmlformats.org/spreadsheetml/2006/main"}


def read_rows(raw):
    z = zipfile.ZipFile(io.BytesIO(raw))
    shared = []
    if "xl/sharedStrings.xml" in z.namelist():
        root = ET.fromstring(z.read("xl/sharedStrings.xml"))
        shared = ["".join(t.text or "" for t in si.iter(f"{{{NS['m']}}}t")) for si in root.findall("m:si", NS)]
    root = ET.fromstring(z.read("xl/worksheets/sheet1.xml"))
    rows = []
    for row in root.iter(f"{{{NS['m']}}}row"):
        vals = []
        for c in row.findall("m:c", NS):
            v = c.find("m:v", NS)
            if v is None:
                vals.append(None)
            elif c.get("t") == "s":
                vals.append(shared[int(v.text)])
            else:
                vals.append(v.text)
        rows.append(vals)
    return rows


def main():
    path = Path(__file__).resolve().parent.parent / "data/datasets/who_lms_standards.json"
    ours = json.loads(path.read_text())
    bad = 0
    for (ind, sex), url in SOURCES.items():
        req = urllib.request.Request(url, headers={"User-Agent": "geazy-dataset-verifier/1.0 (+https://github.com/Geazyz)"})
        with urllib.request.urlopen(req, timeout=60) as r:
            rows = read_rows(r.read())
        header = [str(h).strip().lower() if h else "" for h in rows[0]]
        li, mi, si = header.index("l"), header.index("m"), header.index("s")
        data = [[float(r[li]), float(r[mi]), float(r[si])] for r in rows[1:] if r and r[0] is not None]
        mine = ours[ind][sex]["lms"]
        if len(data) != len(mine):
            print(f"FAIL {ind}/{sex}: WHO has {len(data)} rows, ours {len(mine)}")
            bad += 1
            continue
        diffs = sum(1 for a, b in zip(data, mine) if any(abs(x - y) > 1e-4 for x, y in zip(a, b)))
        status = "OK  " if diffs == 0 else "FAIL"
        bad += diffs > 0
        print(f"{status} {ind}/{sex}: {len(data)} rows, {diffs} mismatching")
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
