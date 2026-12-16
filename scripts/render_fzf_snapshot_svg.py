#!/usr/bin/env python3
"""Render the current fuzzy-finder UI snapshot as a theme-colored SVG."""

import html
import sys
from pathlib import Path


def render(source: Path) -> str:
    lines = source.read_text(encoding="utf-8").splitlines()
    if not any("fuzzy_finder · current folder" in line for line in lines):
        raise SystemExit("input is not the current-folder fuzzy-finder UI snapshot")
    selected = next((i for i, line in enumerate(lines) if "> themes/kanagawa.lua" in line), None)
    if selected is None or not any("ctrl+p/ctrl+n move" in line for line in lines):
        raise SystemExit("finder snapshot is missing selection or navigation hints")

    width, height = 1140, 590
    left, top, cell, row = 28, 38, 8.1, 17.2
    out = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<defs><linearGradient id="bg" x1="0" y1="0" x2="0" y2="1"><stop stop-color="#1e1e2e"/><stop offset="1" stop-color="#181825"/></linearGradient></defs>',
        '<rect width="100%" height="100%" rx="18" fill="url(#bg)"/>',
        '<rect x="10" y="10" width="1120" height="570" rx="12" fill="none" stroke="#313244" stroke-width="2"/>',
        '<g font-family="JetBrains Mono, DejaVu Sans Mono, monospace" font-size="13.5">',
    ]

    line = lines[selected]
    box_left = line.find("│")
    box_right = line.rfind("│")
    if box_left >= 0 and box_right > box_left:
        y = top + selected * row - 13
        out.append(
            f'<rect x="{left + (box_left + 0.5) * cell:.1f}" y="{y:.1f}" '
            f'width="{(box_right - box_left) * cell:.1f}" height="{row:.1f}" '
            'rx="3" fill="#313244"/>'
        )

    for index, line in enumerate(lines):
        if not line.strip():
            continue
        y = top + index * row
        spans = []
        for char in line:
            color, weight = "#cdd6f4", "normal"
            if char in "╭╮╰╯─│":
                color, weight = "#cba6f7", "normal"
            if index == selected:
                color, weight = "#cba6f7", "bold"
            elif "fuzzy_finder" in line:
                color, weight = "#b4befe", "bold"
            elif "ctrl+p/ctrl+n move" in line:
                color = "#a6adc8"
            elif " matches" in line:
                color = "#a6adc8"
            spans.append(f'<tspan fill="{color}" font-weight="{weight}">{html.escape(char)}</tspan>')
        out.append(f'<text xml:space="preserve" x="{left}" y="{y:.1f}">{"".join(spans)}</text>')
    out.append("</g></svg>")
    return "\n".join(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: render_fzf_snapshot_svg.py FINDER_SNAPSHOT OUTPUT.svg")
    Path(sys.argv[2]).write_text(render(Path(sys.argv[1])), encoding="utf-8")
