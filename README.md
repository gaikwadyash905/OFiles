# OFiles

OFiles is a fast, keyboard-driven TUI file manager for OMARCHY. It uses a Miller columns layout with a preview panel, quick search, and batch staging.

## Features

- Miller columns layout (parent, current, preview)
- Path bar showing the current directory
- Instant search (`/`) and fuzzy find (`:fzf`)
- Git status markers and inline diff preview
- Optional image preview via kitty (`kitten icat`)
- Nerd Font file and folder icons
- Staging and background batch copy/move
- Favourites list with quick jump
- Mounted drives picker

## Screenshots
*Main Layout*
![Main layout placeholder](assets/screenshots/main_layout.png)
*Search mode*
![Search mode placeholder](assets/screenshots/search_mode.png)
*Command mode*
![Command mode placeholder](assets/screenshots/command_mode.png)
*Fuzzy find*
![Fuzzy find placeholder](assets/screenshots/fuzzy_find.png)
*Favourites list*
![Favourites list placeholder](assets/screenshots/favourites_list.png)
*Mounted drives*
![Mounted drives placeholder](assets/screenshots/mounted_drives.png)
*Job queue*
![Job queue placeholder](assets/screenshots/job_queue.png)

![Paste prompt placeholder](assets/screenshots/paste_prompt.png)

## Quick Start

Build:

```
go build ./cmd/explorer
```

Headless JSONL mode:

```
./explorer --headless --jsonl --list
./explorer --headless --jsonl --exec 'git-status'
./explorer --headless --exec 'cp "src.txt" "dst.txt"'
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
- `0-9` + action: repeat the next action that many times
- `,` then `m` / `'`: set or jump marks
- `.`: repeat the last file operation
- `?`: toggle the key help panel
- `/`: search in current directory
- `:`: command mode
- `space`: stage or unstage selected item
- `p`: paste staged items (copy or move)
- `N`: create file(s) or folder(s), add `/` to make a folder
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
- **Jobs run in the background** - the UI never freezes.
- Progress is shown in the status bar: `[copy 2/5 (100%)]`
- Press `ctrl+j` to open the full job queue with details.
- When a job completes, the file list automatically refreshes.

## Git Integration

When inside a git repository:

- The current column shows status tags next to files.
- If a file is modified, its diff appears in the preview panel.

## Image Preview

OFiles uses `kitty +kitten icat` to render images in the preview panel. If kitty is not installed or not in `PATH`, image preview is silently disabled.

Supported image types: `png`, `jpg`, `jpeg`, `gif`, `bmp`, `webp`, `svg` (SVG preview requires `rsvg-convert` or ImageMagick).

## Commands

Command mode starts with `:`.

- `:cd <path>`: change directory
- `:cp <src> <dst>`: copy file
- `:mv <src> <dst>`: move file
- `:del <file>`: move to trash (confirmation)
- `:pdel <file>`: permanent delete (confirmation)
- `:rename <old> <new>`: rename in the current directory
- `:N <path> [path...]`: create file(s) and folder(s), add `/` for folders
- `:N <base>/ {file1,dir1/,file2}`: create multiple items under a base folder (supports nested groups)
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
  "version": 2,
  "show_preview_text": false,
  "favourites": [
    "/path/to/project"
  ],
  "keymap": {
    "leader": [","]
  },
  "global_marks": {
    "A": {
      "path": "/path/to/project",
      "cursor": 0
    }
  }
}
```

Fields:

- `show_preview_text`: show text preview when enabled
- `favourites`: list of saved paths
- `keymap`: remap any default binding by action name
- `global_marks`: persisted leader marks for quick jumps
- `version`: config schema version, automatically migrated when loaded

### Stable CLI Flags

- `--headless`: run without launching the TUI
- `--jsonl`: emit machine-readable JSONL events
- `--exec <command>`: execute a headless command; repeatable
- `--list`: list the current directory in headless mode
- `--git-status`: emit a git status snapshot in headless mode
- `--cwd <path>`: start in a specific working directory
- `--config <path>`: use a specific config file
- `--no-config`: skip config loading and saving
- `--no-icons`: disable icon rendering for deterministic terminals
- `--deterministic`: force icon-free deterministic rendering
- `--log-file <path>`: opt-in local log file
- `--telemetry-file <path>`: opt-in local JSONL telemetry file

## Troubleshooting

- No image preview: install kitty or ensure `kitten` is in `PATH`.
- Missing icons: use a Nerd Font in your terminal.
- `:view` does nothing: confirm `xdg-open` is available on your system.
- Git markers missing: run inside a git repository.

## License

MIT
