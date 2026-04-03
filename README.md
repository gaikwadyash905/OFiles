# OFiles

OFiles is a fast, keyboard-driven TUI file manager for OMARCHY. It uses a Miller columns layout with a preview panel, quick search, and batch staging.

## Features

- Miller columns layout (parent, current, preview)
- Path bar showing the current directory
- Instant search (`/`) and fuzzy find (`:fzf`)
- Git status markers and inline diff preview
- Optional image preview via kitty (`kitten icat`)
- Staging and background batch copy/move
- Favourites list with quick jump
- Mounted drives picker

## Quick Start

Build:

```
go build ./cmd/explorer
```

Run:

```
./explorer
```

## Layout

OFiles shows three columns and a preview panel:

- Parent: the parent directory list
- Current: the directory you are in
- Preview: child listing or metadata for the selected entry

The top path bar shows the current directory so you always know where you are.

## Navigation

- `h` / `l`: go back / enter directory
- `j` / `k`: down / up
- `/`: search in current directory
- `:`: command mode
- `space`: stage or unstage selected item
- `p`: paste staged items (copy or move)
- `v`: toggle preview
- `F`: favourites list
- `m`: mark or unmark favourite
- `D`: mounted drives
- `ctrl+j`: job queue for background copy/move
- `q`: quit

## Search

- `/` enters search mode. Type to filter the current directory.
- `Enter` keeps the filtered list and returns to normal mode.
- `Esc` clears the search and returns to normal mode.

## Fuzzy Find

- `:fzf` opens a fuzzy picker over the current directory.
- Use `j`/`k` or arrow keys to select, `Enter` to jump.

## Mounted Drives

- Press `D` or run `:drives` to open the mounted drives list.
- Use `j`/`k` or arrow keys to select and `Enter` to jump.

## Staging and Batch Operations

- `space` stages or unstages the current item.
- `p` opens a prompt to copy or move staged items into the current directory.
- Jobs run in the background and appear in the job queue (`ctrl+j`).

## Git Integration

When inside a git repository:

- The current column shows status tags next to files.
- If a file is modified, its diff appears in the preview panel.

## Image Preview

OFiles uses `kitty +kitten icat` to render images in the preview panel. If kitty is not installed or not in `PATH`, image preview is silently disabled.

Supported image types: `png`, `jpg`, `jpeg`, `gif`, `bmp`, `webp`.

## Commands

Command mode starts with `:`.

- `:cd <path>`: change directory
- `:cp <src> <dst>`: copy file
- `:mv <src> <dst>`: move file
- `:del <file>`: move to trash (confirmation)
- `:pdel <file>`: permanent delete (confirmation)
- `:rename <old> <new>`: rename in the current directory
- `:view`: toggle preview
- `:fzf`: open fuzzy finder
- `:drives` or `:mounts`: list mounted drives
- `:q` or `:quit`: quit

Shell commands are supported with `:!`, for example:

```
:!ls -la
```

## Configuration

Config path:

```
$HOME/.config/ofiles/config.json
```

Example:

```
{
  "show_preview_text": false,
  "favourites": [
    "/path/to/project"
  ]
}
```

Fields:

- `show_preview_text`: show text preview when enabled
- `favourites`: list of saved paths

## Troubleshooting

- No image preview: install kitty or ensure `kitten` is in `PATH`.
- `:view` does nothing: confirm `xdg-open` is available on your system.
- Git markers missing: run inside a git repository.

## License

MIT
