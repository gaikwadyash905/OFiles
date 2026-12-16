# OFiles

OFiles is a fast, keyboard-driven terminal file manager with a Miller columns layout, live preview, quick search, batch staging, and Lua customization.

## Features

- Miller columns layout (parent, current, preview), with a stacked current/preview layout on narrow terminals
- Navigable symlinks to directories, with broken links kept visible
- Symlink targets shown in preview details and headless JSON listings
- Path bar showing the current directory
- Instant search (`/`), current-folder fuzzy find (`:fzf`), and recursive path find (`:find`)
- Git status markers and inline diff preview
- Optional image preview via kitty (`kitten icat`)
- Built-in, read-only entry previews for ZIP, TAR, TAR.GZ, and TGZ archives
- Nerd Font file and folder icons
- Terminal-safe filename rendering: control, invisible formatting, bidirectional Unicode markers, and invalid UTF-8 bytes are shown as visible escapes
- Ricing presets in Lua: Catppuccin Latte and Mocha, Tokyo Night, Gruvbox Dark, Nord, Kanagawa Wave, Rosé Pine, and Everforest Dark
- Live Lua tuning for panel borders, themes, icons, keymaps, and column ratios
- Staging and background batch copy/move
- Favourites list with quick jump
- Mounted drives picker
- Lua-powered themes, icons, and keymaps editable after installation
- Per-extension and per-filename app launchers configured in Lua without shell interpolation

## Screenshots
**Main layout**
![OFiles main layout](assets/screenshots/main_layout.png)

**Search mode**
Press `/` to open a colored search row above the file panels. The filter updates as you type, and the row stays visible even with minimal chrome enabled.
![OFiles search mode](assets/screenshots/search_mode.svg)

**Fuzzy finder**
![OFiles fuzzy finder](assets/screenshots/fuzzy_finder.svg)

## Quick Start

Build:

```
make run
```

`make run` rebuilds from the current source before launching. Use `make build` when you only want the binary at `./.build/ofiles`. The root-level `./ofiles` and `./explorer` are source launchers: they build the current source before running and require Go and Make. Installed commands and release archives contain native executables and need neither build tool.

Install for the current Linux user (binary in `~/.local/bin`, desktop entry in `~/.local/share/applications`):

```
make install
```

Seed the editable Lua profile and palette modules in your user config directory:

```
make install-config
```

Run `:config` inside OFiles to open the active Lua config in `$VISUAL` or `$EDITOR` (or your system’s default opener); save it and press `F5` to apply the new rice live (`:reload-config` also works). Linux uses `${XDG_CONFIG_HOME:-$HOME/.config}/ofiles`; macOS uses `~/Library/Application Support/ofiles`; Windows uses `%AppData%\ofiles`. The starter includes Catppuccin Mocha, `h/j/k/l` movement, Nerd Font icons, and visible command/search modes. Type `:profile` to list installed presets, then `:profile light` or `:profile developer` to try one for the session. Use `:theme` to list palettes or `:theme catppuccin-latte` to preview only the light colors. Set `selected_profile = "light"` or `theme_pack = require("themes.kanagawa")` near the top of `init.lua` to keep a choice after restart. The `compact`, `developer`, `light`, and `plain` profiles are installed beside the eight palettes. See the [Lua configuration guide](docs/configuration.md) for setup and the complete settings reference.

The first-run keyboard guide closes when you press a key. Pressing `:` or `/` there also opens command or search mode, with its prompt visible.

To install system-wide, use `sudo make install PREFIX=/usr/local`. The installed `ofiles` command can also be used with the shell chooser function below.

Tagged releases provide ready-to-run archives for Linux, macOS, and Windows on amd64 and arm64. Extract the archive and run `ofiles` (or `ofiles.exe`). Each archive includes the Lua starter, palettes, and profiles; on Linux or macOS run `scripts/install-config.sh`, and on Windows run `pwsh -NoProfile -File scripts/install-config.ps1` to seed your user config without replacing edits.

Headless JSONL mode:

```
ofiles --headless --jsonl --list
ofiles --headless --jsonl --exec 'git-status'
ofiles --headless --exec 'cp "src.txt" "dst.txt"'
```

With `--jsonl`, copy and move completion events include a stable `operation` object using snake_case fields such as `source`, `resolved_destination`, `dry_run`, and `bytes_transferred`.

On Unix, filenames can contain bytes that are not valid UTF-8. In JSONL list events, `cwd_base64`, `name_base64`, and `link_target_base64` carry the exact bytes when their matching string is not valid UTF-8. Git status entries provide `path_base64` on the same condition. Decode these optional fields with standard Base64 when a script needs the original bytes.

Run:

```
ofiles
ofiles path/to/file   # open its parent folder with the file selected
```

## Layout

OFiles shows three columns and a preview panel:

- Parent: the parent directory list
- Current: the directory you are in
- Preview: child listing or metadata for the selected entry

The top path bar shows the current directory so you always know where you are. Below 72 columns, OFiles hides the parent column and stacks the current directory above the preview when terminal height allows. Press `P` to give the file list the full screen; wider terminals show all three columns.

## Navigation

- `h` / `l`: parent / enter directory
- `o`: open the selected file with a matching Lua opener, then `$VISUAL`, `$EDITOR`, or its system default application
- `ctrl+o` / `ctrl+i`: back / forward through navigation history
- `ctrl+r`: refresh the current directory after external changes (`:refresh` also works)
- `f` or `ctrl+t`: find a path beneath the current directory; `g f` searches from the Git root
- `j` / `k`: down / up
- `gg` / `G`: jump to top / bottom of file list
- `H` / `M` / `L`: jump to top / middle / bottom of visible page
- `ctrl+u` / `ctrl+d`: half page up / down
- `ctrl+b` / `ctrl+f`: full page up / down
- `g h` / `g r` / `g R`: jump to Home (`~`), Root (`/`), or Git Root
- `0-9` + action: repeat the next action that many times
- `,` then `1`–`9`: jump directly to the matching favourite; `:pin` pins the current folder
- `,` then `m` / `'`: set or jump marks (lowercase: session; uppercase: persistent)
- `.`: repeat the last file operation
- `u`: undo the most recent successful create, rename, move to Trash, or eligible same-filesystem/cross-device file move; regular-file overwrites restore the previous target from Trash. Created trees and copies move to Trash on undo, so edits made afterward remain recoverable. Repeat to step back through the latest 50 operations, including across restarts.
- `?` or `:h`: toggle the key help panel
- `/`: search in current directory (`n` / `N` cycle through matching files)
- `:`: command mode (`:w`, `:q`, `:wq`, `:preview`, `:set hidden`, `:set previewtext`, `:set sort=...`); `:config` opens your Lua config, `:profile` lists or switches rice presets for this session, and Up/Down recalls prefix-matching commands across launches
- `F5`: reload configuration and apply themes, keymaps, and preview providers without restarting
- `F6`: toggle the inline file-size column; remap with `keymap.toggle_sizes` in Lua
- `v` or `V`: toggle **Visual Selection Mode** (range select with `j`/`k`; the status bar shows the selected count; `space` stages, `y` stages for copy, `m` stages for move, and `d` trashes the range)
- `r` or `c w`: quick **Inline Rename** modal
- `a` (or `N` when no search is active): create file(s) or folder(s); add `/` to make a folder
- `z h` or `z a`: toggle hidden files
- `s n` / `s s` / `s m` / `s e`: sort by name, size, modification time, or extension (`s r` to reverse); `s z` toggles the inline file-size column
- Name sorting compares numeric filename segments naturally, so `file2` appears before `file10`.
- Use `:w` to save browsing preferences to `state.json` for the next launch. Explicit settings in `init.lua` take precedence; `:w` never rewrites your configuration.
- `y y` / `y m` / `y p` / `y n`: stage for copy, stage for move, copy absolute path to the clipboard, or copy filename
- `:stage-all` / `:unstage-all`: stage or unstage every item currently visible in the file list (including the active search filter); hidden files remain untouched while hidden
- The staging area has one paste action: `y y` sets it to copy and `y m` sets it to move, applying to every staged path when you press `p`. `*` marks staged copies and `>` marks staged moves; the status bar shows the active action and staged count.
- `d d` / `d D`: move to trash or permanent delete confirmation prompt
- `P` or `z p`: toggle preview panel
- `ctrl+e` / `ctrl+y`: scroll the preview down / up (prefix counts work)
- Preview scroll keys can be changed with `preview_down` and `preview_up` in `keymap.json`.
- `F`: favourites list
- `m`: mark or unmark favourite
- `D`: clear staged files; `:drives`: mounted drives
- `ctrl+j`: job queue for background copy/move
- `q`: quit

## Search

- `/` enters search mode. Type to filter the current directory.
- The active prompt shows a live match count, including `0 matches` when nothing matches.
- Lowercase queries ignore case; an uppercase letter makes the filter case-sensitive (`/README` matches uppercase names only).
- `Enter` keeps the filtered list and returns to normal mode.
- `Esc` clears the search and returns to normal mode.
- `n` / `N` move through the filtered results with wraparound; counts work too (`3n`).

## Fuzzy Find

- `:fzf` opens a fuzzy picker over the current directory. `:find` searches paths beneath it, respecting Git ignore rules in worktrees. Use `:find --project` to include sibling folders from the Git root and `:find --all` to include ignored paths.
- Both finders build reusable indexes in the background; they show the best 200 results and the total match count, then extend results in 200-item pages as you navigate so every match remains reachable.
- Fuzzy search is case-insensitive when the query is lowercase; adding an uppercase letter makes the match case-sensitive (for example, `README`).
- Recursive find ranks exact filename matches above the same letters scattered across earlier path components.
- The `/` filters in favourites, mounts, and macro pickers use the same ranked fuzzy matching and highlight matched characters.
- Use arrow keys, `ctrl+n` / `ctrl+p`, or `Tab` / `Shift+Tab` to select; `ctrl+u` clears the query, and `Enter` jumps.

## Mounted Drives

- Run `:drives` to open the mounted drives list.
- Use `j`/`k` or arrow keys to select and `Enter` to jump.

## Staging and Batch Operations

- `space` stages or unstages the current item.
- `D` clears the staging area.
- `p` instantly copies or moves staged items into the current directory.
- **Jobs run in the background** - the UI never freezes.
- A staged item leaves the staging list only after a copy or move actually succeeds; failed, skipped, and dry-run items stay staged for another attempt.
- Pasting into the same folder creates a numbered copy. When staged names collide, OFiles assigns distinct numbered names so both sources are kept.
- Progress is shown in the status bar: `[copy 2/5 (100%)]`
- Press `ctrl+j` to open the full job queue with details.
- In the queue, use `j`/`k` or arrows to select a job, `x` to stop it, `r` to retry only unfinished items after a failure or cancellation, `c` to clear finished jobs, and `Esc` to close it. Clearing preserves active jobs and any failed or canceled job with retryable items. Retry keeps each item's planned destination and asks before overwriting an existing target.
- When a job completes, the file list automatically refreshes.
- Quitting with running jobs asks before canceling them; confirmed quit waits for workers to clean up their temporary files.

## Shell Integration (Drop Me Here)

In directory chooser mode, `ctrl+s` chooses the current folder (including an empty folder), `Enter` chooses the selected child folder, and `q` cancels.

To use OFiles as a system navigator where selecting a directory changes your shell’s working directory, add this to your `~/.bashrc` or `~/.zshrc`:

```sh
o() {
    local selected
    if IFS= read -r -d '' selected < <(ofiles --choose-dir --print0 "$@"); then
        cd -- "$selected"
    fi
}
```

The chooser draws on the terminal through stderr and writes only the selected path to stdout, so command capture stays clean. `--print0` keeps spaces, tabs, and newlines in directory names intact.

For Fish, add the equivalent function to `~/.config/fish/config.fish`:

```fish
function o
    set -l selected (ofiles --choose-dir --print0 $argv | string split0)
    if test (count $selected) -eq 1
        cd -- "$selected[1]"
    end
end
```

Run `o` to choose a directory, or `o path/to/start` to open OFiles at a specific location. Canceling the chooser leaves the shell in its current directory.

## Git Integration

When inside a git repository:

- The current column shows status tags next to files.
- If a file is modified, its diff appears in the preview panel.

## Image and text previews

OFiles uses `kitty +kitten icat` and `chafa` internally for image previews, and a built-in text previewer. On Unix or with a POSIX-style shell, the bundled Lua starter uses `bat` for colored, numbered source previews when it is installed; missing or failing `bat` falls back to the built-in preview. The default Windows `cmd.exe` profile uses the built-in preview to avoid interpolating file paths through the shell. You can replace or extend this with your own previewer (such as `pistol` or `scope.sh`) through `preview_providers`.

Selecting a `.zip`, `.tar`, `.tar.gz`, or `.tgz` file shows a read-only contents listing in the preview pane. ZIP files larger than 64 MiB are skipped to bound central-directory memory; TAR reads stop after 64 MiB. Listings stop at 300 entries or 32 KiB, and nothing is extracted automatically.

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

Command mode starts with `:`. OFiles keeps the latest 100 commands and command-palette usage counts between launches in `command-history.json` inside its user config directory, omitting only consecutive command duplicates. The file is private to your account; commands can include paths and shell shortcuts, so run `:history-clear` to erase it and reset palette ranking. A second running instance uses session-only history and palette ranking while the first owns the history file.

Use `Up` / `Down` to browse the stored commands. If you type a prefix first, history navigation skips commands that do not match it. Moving back down restores the command draft you were editing.

Spaces typed in command mode are preserved between arguments. Quote an argument when its value contains spaces, for example `:rename "old name.txt" "new name.txt"`.

- `:pin`: pin the current folder; `m` still pins or unpins the selected item
- `:jump [1-9]`: jump directly to an ordered favourite, or open the favourites picker without a number
- `:lazygit`: suspend OFiles, run Lazygit in the current directory, then refresh on return; install Lazygit separately
- `:cd <path>`: change directory
- `:open-with <program> [args...]`: run an app for the selected file once, passing the full path as the final argument without a shell
- `:cd -`: toggle to the previous directory, like in a shell
- `:profile [name]`: list installed Lua profiles or apply one for this session without changing `init.lua`
- `:theme [name]`: list installed palettes or apply one for this session without changing `init.lua`
- `:copy-diagnostics`: copy OS, terminal, multiplexer, terminal size, input mode, and `minimal_chrome` to the clipboard for troubleshooting; if no clipboard helper is available, it displays the full report in a scrollable output panel. It does not include file paths, config contents, or multiplexer socket paths
- `:refresh`: reload the current directory
- `:cp <src> <dst>`: copy file
- `:mv <src> <dst>`: move file
- Add `--dry-run` (or `-n`) to `:cp` or `:mv` to preview the operation without changing files, staging, or favourites.
- `:del <file>`: move to trash (confirmation)
- `:trash [directory]`: browse the Trash for the current volume, or name another mounted volume's directory to open its Trash from anywhere. Linux uses the freedesktop Trash on the home volume and private per-volume Trash elsewhere; macOS asks Finder for that volume's Trash; Windows uses a private OFiles-managed directory. Volumes remain separate.
- `:restore [trashed-path]`: restore a selected item from a Trash `files` directory; an existing original path is never overwritten
- `:pdel <file>`: permanent delete (confirmation); refuses filesystem roots and directories containing mounted volumes on Linux, macOS, and Windows, and stops if mount inspection fails
- `:rename <old> <new>`: rename in the current directory
- `:chmod <mode> [path...]`: set octal permissions on the selected item, multiple named paths, or every staged path with `--staged`, for example `:chmod 755`, `:chmod 644 "notes draft.txt"`, or `:chmod 600 --staged`. Each changed path gets an identity-checked undo step; failed paths are reported while successful paths remain undoable. Symbolic links are refused so their targets cannot be changed accidentally. Windows only exposes the read-only attribute through Go's permission API.
- `:rename-regex <pattern> <replacement>`: rename staged files in the current directory using a Go regular expression; review the old → new names before confirming. Use Up/Down, PgUp/PgDown, or Home/End to inspect the plan; Esc cancels without renaming anything. Destination collisions fail before changes apply. For example, stage photos and run `:rename-regex '^IMG_' 'photo-'`.
- `:undo`: undo the most recent successful `:N`/`:mkdir` creation, new files from `:touch`, `:chmod`, `:rename`, `:rename-regex`, `d d`, `:del`, `:cp`, or eligible `:mv`/paste operation; touching an existing path only changes its timestamp and does not add an undo entry. Repeat to step further back. OFiles keeps the latest 50 eligible operations in `undo.json` inside its user config directory, including across restarts. It verifies stable file IDs before undoing and refuses to replace a path that appeared later or act on a different file. Permission undo also checks that the file still has the mode OFiles applied, so a later manual permission change is preserved. Undoing newly created items, trees, or copies moves their output to Trash, preserving edits made afterward. A directory merge's added paths share one undo entry, and all regular-file children it replaces share another, so each group takes one `u`. When a copy or move overwrites one regular file with another, OFiles first saves the old destination in Trash so undo can restore it; undo moves the replacement to Trash. Directory child collisions involving other file types remain outside undo. Verified completed move checkpoints also become undoable after resume; batches are capped at 10,000 entries. A second OFiles instance uses session-only undo while the first instance owns the persistent journal.

OFiles uses freedesktop Trash on Linux and Finder Trash on macOS; macOS stores a private mapping so `u`, `:undo`, and `:restore` can return OFiles-deleted items to their original paths. Set `OFILES_TRASH_MODE=managed` to use OFiles-managed Trash on macOS. Windows uses `%LOCALAPPDATA%\OFiles\Trash`; when a move would cross filesystems, Windows uses an ACL-protected `.OFiles-Trash-<user-SID>` on the source volume. If Windows cannot create private storage there, the delete fails without removing the source. Windows items remain separate from the system Recycle Bin.
- `:N <path> [path...]`: create file(s) and folder(s), add `/` for folders
- `:N <base>/ {file1,dir1/,file2}`: create multiple items under a base folder (supports nested groups, capped at 10,000 paths and 64 expansion levels)
- `:mkdir <path> [path...]`: create directories
- `:touch <path> [path...]`: create empty files
- `:ln <target> [link-path]`: create a symbolic link without replacing an existing path; relative and dangling targets are kept verbatim, and `u` / `:undo` moves the new link to Trash

For example, `:ln ../shared/config.lua config.lua` creates a relative link; omitting `link-path` uses the target's basename in the current directory. Quote target or link paths that contain spaces. On Windows, symlink creation requires Developer Mode or the appropriate privilege; if unavailable, OFiles reports the error and leaves the destination untouched.
- `:view`: toggle preview
- `:preview` (alias `:sp`): toggle the preview panel
- `:edit [path]`: open the selected file, or the given path, in the external editor/application
- `:fzf`: open fuzzy finder
- `:find [--project] [--all]`: fuzzy search paths; `--project` searches from the Git root, and `--all` includes ignored paths
- `:drives` or `:mounts`: list mounted drives
- `:set <option>`: change display settings such as `hidden`, `nohidden`, `icons`, `noicons`, `sizes`, `nosizes`, `previewtext`, `nopreviewtext`, or `sort=<name|size|time|ext>`. `sizes` adds a right-aligned file-size column when the panel is wide enough; directories leave it blank.
- `:help` (alias `:h`): toggle key help
- `:history-clear`: erase saved and current-session command history
- `:shell`: suspend OFiles and open your interactive shell in the current directory; exit the shell to return
- `:write` (alias `:w`): save runtime settings; `:wq` saves and quits
- `:gs`: refresh Git status and the diff preview
- `:ga` / `:gu`: stage or unstage the whole selected file
- `:stage-all` / `:unstage-all`: stage or unstage every item currently visible in the file list, including the active search filter
- `:ghs [n]` / `:ghu [n]`: stage or unstage diff hunk `n` (defaults to `1`); if the patch cannot be applied, OFiles reports the error and leaves the rest of the file untouched
- `:gbr`: list branches; `:gco <branch>` switches branches; `:gcb <branch> [start-point]` creates and switches to a branch
- `:gconflicts`: browse merge conflicts and jump into nested conflict directories; `:gopen` / `:gd`: open the selected Git diff in a difftool
- `:q` or `:quit`: quit

The command palette (`ctrl+p`) shows one entry per action, its arguments, description, and configured shortcut where available. Advanced Git actions and legacy `:macro`/`:workflow` commands remain searchable by name but are omitted from the empty palette. Compatibility aliases such as `:vs` and `:sp` still work; `:preview` is the preferred name. Choosing a command that needs arguments opens command mode with its name ready to edit; destructive commands carry a warning marker. Permanent deletion asks you to type `DELETE` and press Enter. Headless scripts must opt in with `pdel --confirm=DELETE <path>`.
In command mode, Tab completes unique built-in commands and custom Lua aliases; ambiguous prefixes extend to their shared prefix, then show matching commands below the prompt. Unknown command prefixes show a no-match hint. Tab also completes paths (including directories), `:set` options, and branch names for `:gco` and `:gcb` from the current Git worktree.
In `:!` mode and for the program argument of `:open-with`, Tab completes commands found on `PATH`; Unix uses executable permissions, and Windows uses the executable extensions in `PATHEXT`.
Press `F5` (or run `:reload-config`) to re-read JSON and Lua settings after editing them without restarting the TUI.

Clipboard yanks use `wl-copy` on Wayland, `xclip` or `xsel` on X11, `pbcopy` on macOS, and `clip` on Windows.

Use `:shell` when you want a full interactive shell session and `:!` when you want a command's captured output inside OFiles. Shell commands are supported with `:!`, for example:

```
:!ls -la
```

Captured output opens at the beginning and wraps long lines. Use your configured up/down keys (`k`/`j` or arrows by default) to scroll, Page Up/Page Down to move a page, and Home/End to jump to either end. Enter or Esc closes the output; `:` starts another command.

Commands run through `sh` on Unix. On Windows, OFiles uses `$SHELL -c` when set, otherwise `%COMSPEC% /C` (usually `cmd.exe`).

## Common Workflows

- **Batch Copy/Move:** Select a range using `v` (Visual Mode), then `j`/`k`. Press `space` to stage them. Navigate to your target directory, and press `p` to copy them. Existing destinations require confirmation under the default overwrite policy.
- **Git Review:** Status markers and diff previews keep repository context visible; `:gfiles` jumps to changed files. Use `:lazygit` for staging, branches, and conflicts. Existing Git commands remain available for compatibility.
- **Fuzzy Jump:** Type `:fzf` (or press `ctrl+p` to open the command palette and select `fzf`). Type a part of the filename and press `Enter` to instantly jump to it.
- **Tree Jump:** Press `f` to search paths below the current folder or `g f` to search the whole Git worktree from any nested folder. `:find --project` does the same; outside Git it searches the current tree. In a Git worktree the picker includes tracked and untracked files and their folders while respecting `.gitignore`; use `:find --all` to include ignored and empty folders. The scan runs in the background; type while it scans, then press `Enter` to jump. Scans stop after 100,000 paths.
- **Customize:** Use Lua `command_aliases`, openers and preview providers. Existing `:macro` recording/playback and `:workflow` definitions remain supported; they are compatibility features rather than the recommended automation entry point.

See [daily workflows](docs/workflows.md) for file operations, pinned navigation, editor/shell handoffs, and configuration. See [compatibility](docs/compatibility.md) for retained Git and automation commands and the platform support boundary.

## Configuration

Configure OFiles through `init.lua` in `os.UserConfigDir()/ofiles`. No JSON files are needed for a new setup. Existing split JSON configuration remains supported for compatibility. Linux uses `${XDG_CONFIG_HOME:-$HOME/.config}/ofiles`, macOS uses `~/Library/Application Support/ofiles`, and Windows uses `%AppData%\ofiles`. Lua supports reusable local modules through `require`; press `F5` (or run `:reload-config`) after editing to apply changes without restarting.

Seed your user config from the installed starter and palette modules:

```sh
make install-config
```

This installs the starter and bundled palette modules under the platform config directory: `${XDG_CONFIG_HOME:-$HOME/.config}/ofiles` on Linux and `~/Library/Application Support/ofiles` on macOS. On Windows, run `pwsh -NoProfile -File scripts/install-config.ps1` from the source checkout to seed `%AppData%\ofiles`; use `-ConfigDir` to choose another destination. Both installers preserve existing files. Set `CONFIG_DIR` to choose another destination on Linux or macOS. If you installed with a custom `DATADIR`, pass the same value to `make install-config`.

The starter is in [`config/init.lua`](config/init.lua); the complete Lua guide and field reference are in [Configuration](docs/configuration.md). Shipped palettes include Catppuccin Mocha, Tokyo Night, Gruvbox Dark, Nord, Kanagawa Wave, Rosé Pine, and Everforest Dark. You can theme colors and icons, remap keys, define command aliases, and tune wide-screen Miller column ratios. Save `init.lua` and press `F5` (or run `:reload-config`) to preview changes immediately. You can keep using the split JSON files, add Lua gradually, or disable all config loading with `--no-config`. Lua executes as your user, so only load config files and modules you trust.

### Stable CLI Flags

- `--headless`: run without launching the TUI
- `--version`: print the release version and available build revision details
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
- `--choose-dir`: open in directory chooser mode (outputs selected dir to stdout and quits); add `--print0` for NUL-delimited output that safely preserves spaces and newlines in shell scripts
- `--choose-multi`: open in multi-file chooser mode (outputs staged files to stdout and quits)

### Extensions (Experimental)

OFiles supports experimental shell hooks for advanced usage. Each event starts the configured command as a subprocess and sends its JSON payload on standard input. Use a `before-copy` hook to approve or reject copy and move operations, or notification hooks to run scripts after other events:

```json
{
  "hooks": [
    {
      "event": "before-copy",
      "command": "my-extension-bin --action copy",
      "working_dir": "."
    },
    {
      "event": "after-job",
      "command": "notify-send 'OFiles job finished'"
    }
  ]
}
```

Hooks receive their JSON payload on standard input. `working_dir` is optional; relative paths resolve from the event's current directory, and `~` expands to your home directory. For payloads up to 32 KiB, OFiles also sets `OFILES_PAYLOAD` for simple shell integrations; larger batch payloads omit that environment variable to avoid operating-system environment-size limits. `OFILES_CWD`, `OFILES_NAME`, and `OFILES_PATH` are provided when those fields apply.

## Troubleshooting

- No image preview: install kitty or ensure `kitten` is in `PATH`.
- Missing icons: use a Nerd Font in your terminal.
- `:view` toggles the preview panel. Text previews read up to 64 KiB; binary files show a summary.
- Git markers missing: run inside a git repository.
- Command/search prompt not visible: run `:copy-diagnostics` to copy the OS, terminal, multiplexer, terminal size, active input mode, and `minimal_chrome` setting, then paste that report with your launch command. It excludes file paths, config contents, and multiplexer socket paths. You can also launch the same binary with `--no-config` to check the built-in layout: from a source checkout, run `make build` and then `./.build/ofiles --no-config`; for an installed binary, run `ofiles --no-config`. If that fixes it, inspect `minimal_chrome`, `keymap.command_mode`, `keymap.search_mode`, and `theme_pack` in your config.

## Development checks

Run the test suite and static checks with `make test`, `make race`, and `make vet`. On Linux or macOS, `make pty-smoke` builds the current source and exercises command execution, `:cd -` plus interactive-shell return, live search, visible command and search prompts, and the Bash chooser function with a newline-containing path; when Fish is installed, it tests that function too. The chooser checks verify an empty-folder selection, NUL-safe path handling, and that the shell changes into the exact result. The smoke also verifies clean exit and terminal-mode restoration through a real pseudo-terminal. Its bundled Lua profile edits `init.lua`, reloads it, and verifies the new command key without restarting. Linux reliability and release CI install Fish and require both shell tests; CI also checks the source launchers; release packaging builds native executables directly from source. See the [development guide](docs/development.md) for the architecture map, platform checks, UI snapshots, and benchmark workflow.

## License

MIT
