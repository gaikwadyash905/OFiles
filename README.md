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
- `gg` / `G`: jump to top / bottom of file list
- `H` / `M` / `L`: jump to top / middle / bottom of visible page
- `ctrl+u` / `ctrl+d`: half page up / down
- `ctrl+b` / `ctrl+f`: full page up / down
- `g h` / `g r` / `g R`: jump to Home (`~`), Root (`/`), or Git Root
- `0-9` + action: repeat the next action that many times
- `,` then `m` / `'`: set or jump marks
- `.`: repeat the last file operation
- `?` or `:h`: toggle the key help panel
- `/`: search in current directory (`n` / `N` for next / prev match)
- `:`: command mode (`:w`, `:q`, `:wq`, `:vs`, `:set hidden`, `:set sort=...`)
- `v` or `V`: toggle **Visual Selection Mode** (range select with `j`/`k`, `space` stage range, `y` yank range, `d` trash range)
- `r` or `c w`: quick **Inline Rename** modal
- `a` / `N`: create file(s) or folder(s), add `/` to make a folder
- `z h` or `z a`: toggle hidden files
- `s n` / `s s` / `s m` / `s e`: sort by name, size, modification time, or extension (`s r` to reverse)
- `y y` / `y p` / `y n`: yank (stage) file, yank relative path, or yank filename
- `d d` / `d D`: move to trash or permanent delete confirmation prompt
- `P` or `z p`: toggle preview panel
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
- `D` clears the staging area.
- `p` instantly copies or moves staged items into the current directory.
- **Jobs run in the background** - the UI never freezes.
- Progress is shown in the status bar: `[copy 2/5 (100%)]`
- Press `ctrl+j` to open the full job queue with details.
- When a job completes, the file list automatically refreshes.

## Shell Integration (Drop Me Here)

To use OFiles as a system navigator where quitting drops you into the directory you navigated to, add this to your `~/.bashrc` or `~/.zshrc`:

```sh
alias o='cd "$(ofiles --choose-dir)"'
```

## Git Integration

When inside a git repository:

- The current column shows status tags next to files.
- If a file is modified, its diff appears in the preview panel.

## Previews (Custom scope.sh)

OFiles uses `kitty +kitten icat` and `chafa` internally for image previews, and a built-in text previewer. However, you can completely override this to use your own previewer (like `bat`, `pistol`, or `scope.sh`) via the `preview_providers` config.

Example `config.json` entry:
```json
{
  "preview_providers": [
    {
      "name": "custom-scope",
      "extensions": ["*"],
      "command": "~/.config/ofiles/scope.sh \"$OFILES_PATH\""
    }
  ]
}
```
Any raw text (including ANSI escape codes from tools like `bat --color=always`) outputted by the command will be rendered in the preview panel.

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

## Common Workflows

- **Batch Copy/Move:** Select a range using `v` (Visual Mode), then `j`/`k`. Press `space` to stage them. Navigate to your target directory, and press `p` to open the paste prompt.
- **Git Staging:** Inside a Git repository, use `j`/`k` to find modified files (marked with `M` or `?`), and press `space` to stage or unstage them instantly.
- **Fuzzy Jump:** Type `:fzf` (or press `ctrl+p` to open the command palette and select `fzf`). Type a part of the filename and press `Enter` to instantly jump to it.
- **Macros:** Press `,` (leader) then `m` to record a macro of repetitive tasks, and use `:macro play` (or the `▶ Play Macro` UI) to automate workflows.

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
- `--choose-file`: open in file chooser mode (outputs selected file to stdout and quits)
- `--choose-dir`: open in directory chooser mode (outputs selected dir to stdout and quits)
- `--choose-multi`: open in multi-file chooser mode (outputs staged files to stdout and quits)

### Extensions (Experimental)

OFiles supports experimental IPC extension hooks for advanced usage. To configure an extension that intercepts actions (e.g., custom batch operations):

```json
{
  "extensions": {
    "before_copy": "my-extension-bin --action copy",
    "before_move": "my-extension-bin --action move"
  }
}
```

## Troubleshooting

- No image preview: install kitty or ensure `kitten` is in `PATH`.
- Missing icons: use a Nerd Font in your terminal.
- `:view` does nothing: confirm `xdg-open` is available on your system.
- Git markers missing: run inside a git repository.

## License

MIT
