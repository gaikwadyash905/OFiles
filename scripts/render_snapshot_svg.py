#!/usr/bin/env python3
"""Render the current UI text snapshot as a theme-colored SVG preview."""

import html
import sys
from pathlib import Path


def render(source: Path) -> str:
    lines = source.read_text(encoding="utf-8").splitlines()
    if not any("SEARCH" in line and "/alp" in line for line in lines):
        raise SystemExit("input is not the search-mode UI snapshot")

    width, height = 1292, 684
    left, top, cell, row = 20, 27, 10.4, 20.5
    current_start = lines[4].find("╭", lines[4].find("╭") + 1)
    current_end = lines[4].find("╮", current_start)
    selected_line = 5
    search_line = next(i for i, line in enumerate(lines) if "SEARCH" in line and "/alp" in line)
    prompt_label, prompt_query = lines[search_line].strip().split("   ", 1)
    footer_line = len(lines) - 1
    out = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<rect width="100%" height="100%" fill="#1e1e2e"/>',
        '<rect x="10" y="10" width="1272" height="664" rx="10" fill="#181825" stroke="#313244" stroke-width="2"/>',
        '<g font-family="Noto Sans Mono, DejaVu Sans Mono, monospace" font-size="14.5">',
    ]

    # Subtle selection fill behind the active file row.
    selection_x = left + (current_start + 1) * cell
    selection_y = top + (selected_line + 1) * row - 16
    selection_width = max(0, (current_end - current_start - 1) * cell)
    out.append(f'<rect x="{selection_x:.1f}" y="{selection_y:.1f}" width="{selection_width:.1f}" height="{row:.1f}" fill="#313244"/>')

    for line_index, line in enumerate(lines):
        if line_index == search_line:
            continue
        y = top + (line_index + 1) * row
        grid_width = len(line) * cell
        spans = []
        for column, char in enumerate(line):
            color = "#cdd6f4"
            weight = "normal"
            if char in "╭╮╰╯─│":
                color = "#cba6f7" if line_index >= 4 and current_start <= column <= current_end else "#45475a"
            if line_index == 1 and char not in "╭╮╰╯─│":
                color, weight = "#cba6f7", "bold"
            elif line_index == selected_line:
                color, weight = "#b4befe", "bold"
            elif line_index == footer_line:
                color = "#a6adc8"
            spans.append(f'<tspan fill="{color}" font-weight="{weight}">{html.escape(char)}</tspan>')
        out.append(f'<text xml:space="preserve" x="{left}" y="{y:.1f}" textLength="{grid_width:.1f}" lengthAdjust="spacingAndGlyphs">{"".join(spans)}</text>')

    # Draw the prompt as the active full-width mode row above the panels.
    prompt_y = top + (search_line + 1) * row
    badge_x = left + 2 * cell
    badge_width = len(prompt_label) * cell + 6
    query_x = badge_x + (len(prompt_label) + 3) * cell
    out.append(f'<rect x="{badge_x - 5:.1f}" y="{prompt_y - 15:.1f}" width="{badge_width:.1f}" height="19" rx="4" fill="#89b4fa"/>')
    out.append(f'<text x="{badge_x:.1f}" y="{prompt_y:.1f}" fill="#1e1e2e" font-weight="bold">{html.escape(prompt_label)}</text>')
    out.append(f'<text x="{query_x:.1f}" y="{prompt_y:.1f}" fill="#cdd6f4">{html.escape(prompt_query)}</text>')
    out.append('</g></svg>')
    return "\n".join(out)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: render_snapshot_svg.py SEARCH_SNAPSHOT OUTPUT.svg")
    Path(sys.argv[2]).write_text(render(Path(sys.argv[1])), encoding="utf-8")
