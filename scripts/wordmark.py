# SPDX-License-Identifier: Elastic-2.0
"""Write the README wordmark of a repository as two SVG files, light and dark.

    python scripts/wordmark.py <name> [--out DIR] [--accent HEX] [--accent-dark HEX]

The name is set in a bold system font stack in one accent color. `textLength`
pins the width, so the image has the same size whichever font is installed and
needs no web font. The files are `wordmark.svg` and `wordmark-dark.svg`.
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr

HEIGHT = 48
FONT_SIZE = 34
CHARACTER_WIDTH = 0.6
PADDING = 8
FONT = '-apple-system, "Segoe UI", "Helvetica Neue", Arial, "Liberation Sans", sans-serif'
ACCENT = "#00656e"
ACCENT_DARK = "#5ecbcb"
COLOR = re.compile(r"#[0-9a-fA-F]{6}")


def wordmark(name: str, accent: str) -> str:
    """One SVG document: the name in bold, in the accent color, with a fixed height."""
    if not name.strip():
        raise ValueError("the name is empty")
    if not COLOR.fullmatch(accent):
        raise ValueError(f"the color {accent!r} is not #rrggbb")
    text_width = round(len(name) * FONT_SIZE * CHARACTER_WIDTH)
    width = text_width + 2 * PADDING
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" role="img" aria-label={quoteattr(name)}'
        f' viewBox="0 0 {width} {HEIGHT}" width="{width}" height="{HEIGHT}">\n'
        f"  <title>{escape(name)}</title>\n"
        f'  <text x="{PADDING}" y="{HEIGHT * 0.5}" dominant-baseline="central"'
        f' font-family={quoteattr(FONT)} font-size="{FONT_SIZE}" font-weight="700"'
        f' letter-spacing="-0.5" fill="{accent}" textLength="{text_width}"'
        f' lengthAdjust="spacingAndGlyphs">{escape(name)}</text>\n'
        "</svg>\n"
    )


def write(name: str, out: Path, accent: str = ACCENT, accent_dark: str = ACCENT_DARK) -> list[Path]:
    """Write both files into `out` and return their paths."""
    out.mkdir(parents=True, exist_ok=True)
    light = out / "wordmark.svg"
    dark = out / "wordmark-dark.svg"
    light.write_text(wordmark(name, accent), encoding="utf-8")
    dark.write_text(wordmark(name, accent_dark), encoding="utf-8")
    return [light, dark]


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("name")
    parser.add_argument("--out", type=Path, default=Path(".github/assets"))
    parser.add_argument("--accent", default=ACCENT)
    parser.add_argument("--accent-dark", default=ACCENT_DARK)
    arguments = parser.parse_args(argv[1:])
    try:
        files = write(arguments.name, arguments.out, arguments.accent, arguments.accent_dark)
    except ValueError as error:
        print(f"wordmark: {error}", file=sys.stderr)
        return 1
    for file in files:
        print(file)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
