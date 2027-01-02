#!/usr/bin/env python3
"""Check that forecasts weren't changed after their fingerprints were published.

    python3 record/verify.py forescored-track-record.csv

The CSV is the "Download all of them" link on the track record page. Only
Python's standard library is used. See README.md in this folder.
"""
import csv, hashlib, pathlib, sys

# What a forecast said, as columns of the CSV. Their values, joined by commas, are what was hashed.
CLAIM = ["symbol", "horizon", "asOf", "madeOn", "method", "signal", "status", "pUp", "usualRate",
         "sizeChance", "sizeLimit", "sizeBase", "low", "high"]


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    published = {}
    for path in sorted(pathlib.Path(__file__).resolve().parent.glob("????-??-??.csv")):
        with open(path, newline="") as f:
            for r in csv.DictReader(f):
                published[r["symbol"], r["horizon"], r["asOf"]] = r["sha256"]
    same, changed, without = 0, [], 0
    with open(sys.argv[1], newline="") as f:
        for r in csv.DictReader(f):
            want = published.pop((r["symbol"], r["horizon"], r["asOf"]), None) if r["onClose"] == "true" else None
            if want is None:
                without += 1
            elif hashlib.sha256(",".join(r[c] for c in CLAIM).encode()).hexdigest() == want:
                same += 1
            else:
                changed.append(f'{r["symbol"]} {r["horizon"]} {r["asOf"]}')
    print(f"{same} scored forecasts match their fingerprint.")
    print(f"{len(changed)} don't match{': ' + '; '.join(changed) if changed else ''}.")
    print(f"{without} scored forecasts have no fingerprint, so nothing here vouches for them.")
    print(f"{len(published)} fingerprints are of forecasts not scored yet, or missing from the CSV.")
    sys.exit(1 if changed else 0)


if __name__ == "__main__":
    main()
