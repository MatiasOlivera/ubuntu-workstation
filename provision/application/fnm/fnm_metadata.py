#!/usr/bin/env python3
"""Resolve one fnm release asset from GitHub's release metadata."""

import json
import re
import sys
from urllib.parse import urlparse


def fail(message):
    print(f"error: fnm: {message}", file=sys.stderr)
    raise SystemExit(1)


def main():
    response_path, asset_name = sys.argv[1], sys.argv[2]
    try:
        with open(response_path, encoding="utf-8") as response:
            release = json.load(response)
    except (OSError, json.JSONDecodeError):
        fail("release metadata is invalid")

    if not isinstance(release, dict):
        fail("release metadata is invalid")
    tag = release.get("tag_name")
    if not isinstance(tag, str) or not tag:
        fail("release metadata has no tag")

    assets = release.get("assets")
    if not isinstance(assets, list):
        fail("release metadata has no asset list")
    matches = [item for item in assets if isinstance(item, dict) and item.get("name") == asset_name]
    if not matches:
        fail(f"release has no asset named {asset_name}")
    if len(matches) != 1:
        fail(f"release has duplicate assets named {asset_name}")

    asset = matches[0]
    digest = asset.get("digest")
    if not isinstance(digest, str) or not digest:
        fail(f"release has no GitHub SHA-256 digest for {asset_name}")
    if not re.fullmatch(r"sha256:[0-9a-fA-F]{64}", digest):
        fail(f"release has an invalid GitHub SHA-256 digest for {asset_name}")

    url = asset.get("browser_download_url")
    parsed = urlparse(url if isinstance(url, str) else "")
    expected_prefix = f"/Schniz/fnm/releases/download/{tag}/"
    if (
        parsed.scheme != "https"
        or parsed.netloc != "github.com"
        or not parsed.path.startswith(expected_prefix)
        or parsed.path.rsplit("/", 1)[-1] != asset_name
    ):
        fail(f"release has an invalid download URL for {asset_name}")

    print(f"{tag}\t{url}\t{digest.split(':', 1)[1].lower()}")


if __name__ == "__main__":
    main()
