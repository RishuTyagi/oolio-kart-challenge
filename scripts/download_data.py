#!/usr/bin/env python3
"""
Download coupon data files required by the coupon-loader job.

The three .gz files are large and are not committed to the repository.
Run this script once before starting the application for the first time,
or whenever the files are missing from api/data/.

Usage:
    python3 scripts/download_data.py

The files are downloaded to api/data/ relative to the repository root,
which is the directory this script resolves automatically.
"""

import os
import sys
import hashlib
import urllib.request
import urllib.error
from pathlib import Path

FILES = [
    {
        "name": "couponbase1.gz",
        "url": "https://orderfoodonline-files.s3.ap-southeast-2.amazonaws.com/couponbase1.gz",
    },
    {
        "name": "couponbase2.gz",
        "url": "https://orderfoodonline-files.s3.ap-southeast-2.amazonaws.com/couponbase2.gz",
    },
    {
        "name": "couponbase3.gz",
        "url": "https://orderfoodonline-files.s3.ap-southeast-2.amazonaws.com/couponbase3.gz",
    },
]

# Resolve output directory relative to the repo root (parent of this script's dir).
REPO_ROOT = Path(__file__).resolve().parent.parent
DATA_DIR = REPO_ROOT / "data"


def download_file(name: str, url: str, dest: Path) -> None:
    print(f"  Downloading {name} ...", end=" ", flush=True)
    tmp = dest.with_suffix(".tmp")
    try:
        with urllib.request.urlopen(url) as response, open(tmp, "wb") as out:
            total = int(response.headers.get("Content-Length", 0))
            downloaded = 0
            chunk_size = 1 << 16  # 64 KB

            while True:
                chunk = response.read(chunk_size)
                if not chunk:
                    break
                out.write(chunk)
                downloaded += len(chunk)
                if total:
                    pct = downloaded * 100 // total
                    print(f"\r  Downloading {name} ... {pct:3d}%", end="", flush=True)

        tmp.rename(dest)
        size_mb = dest.stat().st_size / (1024 * 1024)
        print(f"\r  Downloaded  {name}  ({size_mb:.1f} MB)")
    except urllib.error.URLError as exc:
        tmp.unlink(missing_ok=True)
        print(f"\r  FAILED      {name}: {exc}")
        raise
    except Exception:
        tmp.unlink(missing_ok=True)
        raise


def main() -> int:
    DATA_DIR.mkdir(parents=True, exist_ok=True)

    print(f"Target directory: {DATA_DIR}\n")

    errors = []
    for entry in FILES:
        name = entry["name"]
        dest = DATA_DIR / name

        if dest.exists():
            size_mb = dest.stat().st_size / (1024 * 1024)
            print(f"  Skipping  {name}  (already present, {size_mb:.1f} MB)")
            continue

        try:
            download_file(name, entry["url"], dest)
        except Exception as exc:
            errors.append(f"{name}: {exc}")

    print()
    if errors:
        print("The following files could not be downloaded:")
        for e in errors:
            print(f"  - {e}")
        print("\nCheck your internet connection and try again.")
        return 1

    print("All coupon data files are ready.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
