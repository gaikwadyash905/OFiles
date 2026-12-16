#!/usr/bin/env python3
"""Check local Markdown links and images in the user-facing documentation."""

import argparse
import re
import sys
from pathlib import Path


LINK = re.compile(r"!?\[[^\]]*\]\((<[^>]+>|[^)\s]+)(?:\s+[^)]*)?\)")
SCHEME = re.compile(r"^[A-Za-z][A-Za-z0-9+.-]*:")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path("."), help="source checkout or extracted release directory")
    root = parser.parse_args().root
    documents = [root / "README.md", root / "config/README.md", *sorted((root / "docs").glob("*.md"))]
    missing = []
    checked = 0
    for document in documents:
        if not document.is_file():
            missing.append(f"missing document: {document}")
            continue
        content = document.read_text(encoding="utf-8")
        for match in LINK.finditer(content):
            target = match.group(1).strip("<>")
            if not target or target.startswith("#") or SCHEME.match(target) or target.startswith("//"):
                continue
            path = target.split("#", 1)[0].split("?", 1)[0]
            if not path:
                continue
            checked += 1
            if not (document.parent / path).exists():
                missing.append(f"{document}: missing {target}")

    if missing:
        print("\n".join(missing), file=sys.stderr)
        return 1
    print(f"Checked {checked} local Markdown links and images in {len(documents)} documents.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
