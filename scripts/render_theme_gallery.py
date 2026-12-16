#!/usr/bin/env python3
"""Render the bundled Lua palettes as a small, reproducible SVG gallery."""

import html
import re
import sys
from pathlib import Path


PALETTES = {
    "catppuccin-latte": "Catppuccin Latte",
    "catppuccin-mocha": "Catppuccin Mocha",
    "everforest": "Everforest Dark",
    "gruvbox-dark": "Gruvbox Dark",
    "kanagawa": "Kanagawa Wave",
    "nord": "Nord",
    "rose-pine": "Rosé Pine",
    "tokyo-night": "Tokyo Night",
}
FIELDS = (
    "background", "foreground", "comment", "purple", "cyan", "green", "yellow", "red",
    "selection_dark", "selection_light",
)
ACCENTS = ("purple", "cyan", "green", "yellow", "red")
HEX = re.compile(r'^\s*([a-z_]+)\s*=\s*"(#[0-9a-fA-F]{6})"\s*,?\s*$')


def read_palette(path: Path) -> dict[str, str]:
    values = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        match = HEX.match(line)
        if match:
            values[match.group(1)] = match.group(2)
    missing = set(FIELDS) - values.keys()
    if missing:
        raise SystemExit(f"{path}: missing palette colors: {', '.join(sorted(missing))}")
    return values


def render(theme_dir: Path) -> str:
    width, height = 900, 768
    card_width, card_height = 420, 160
    gap_x, gap_y = 20, 16
    left, top = 20, 64
    out = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<rect width="100%" height="100%" fill="#11111b"/>',
        '<text x="20" y="31" fill="#cdd6f4" font-family="DejaVu Sans, sans-serif" font-size="22" font-weight="700">OFiles · bundled Lua palettes</text>',
        '<text x="20" y="51" fill="#a6adc8" font-family="DejaVu Sans, sans-serif" font-size="12">Each swatch comes from the corresponding installed themes/*.lua module.</text>',
    ]
    for index, (stem, name) in enumerate(PALETTES.items()):
        palette = read_palette(theme_dir / f"{stem}.lua")
        x = left + (index % 2) * (card_width + gap_x)
        y = top + (index // 2) * (card_height + gap_y)
        accent = palette["purple"]
        module = f'require("themes.{stem}")'
        out.extend([
            f'<rect x="{x}" y="{y}" width="{card_width}" height="{card_height}" rx="10" fill="{palette["background"]}" stroke="{palette["comment"]}" stroke-width="1.5"/>',
            f'<text x="{x + 16}" y="{y + 25}" fill="{palette["foreground"]}" font-family="DejaVu Sans, sans-serif" font-size="16" font-weight="700">{html.escape(name)}</text>',
            f'<rect x="{x + 16}" y="{y + 38}" width="{card_width - 32}" height="39" rx="5" fill="{palette["selection_dark"]}"/>',
            f'<text x="{x + 28}" y="{y + 55}" fill="{palette["comment"]}" font-family="DejaVu Sans Mono, monospace" font-size="10">~/src/project</text>',
            f'<rect x="{x + 24}" y="{y + 60}" width="{card_width - 48}" height="14" rx="3" fill="{palette["selection_light"]}"/>',
            f'<text x="{x + 30}" y="{y + 71}" fill="{accent}" font-family="DejaVu Sans Mono, monospace" font-size="10" font-weight="700">▸ app.go</text>',
            f'<text x="{x + 16}" y="{y + 97}" fill="{palette["comment"]}" font-family="DejaVu Sans Mono, monospace" font-size="10">{html.escape(module)}</text>',
        ])
        swatch_y = y + 108
        colors = [palette[field] for field in ACCENTS]
        swatch_width = 42
        swatch_gap = 8
        for swatch_index, color in enumerate(colors):
            sx = x + 16 + swatch_index * (swatch_width + swatch_gap)
            out.append(f'<rect x="{sx}" y="{swatch_y}" width="{swatch_width}" height="12" rx="3" fill="{color}"/>')
        out.append(f'<text x="{x + 16}" y="{y + 143}" fill="{palette["foreground"]}" font-family="DejaVu Sans Mono, monospace" font-size="9">palette accents · reload live with :reload-config</text>')
    out.append('</svg>')
    return "\n".join(out) + "\n"


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: render_theme_gallery.py THEME_DIR OUTPUT.svg")
    Path(sys.argv[2]).write_text(render(Path(sys.argv[1])), encoding="utf-8")
