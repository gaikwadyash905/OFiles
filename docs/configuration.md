# Lua configuration

OFiles reads an executable Lua config at startup, so you can change the app's look and key feel after installation without rebuilding it. The bundled starter gives you a ready-to-edit Vim-style profile; save changes and press `F5` (or run `:reload-config`) to see them live.

## Install and personalize

The user config directory is Go's `os.UserConfigDir()` followed by `ofiles`: `${XDG_CONFIG_HOME:-$HOME/.config}/ofiles` on Linux, `~/Library/Application Support/ofiles` on macOS, and `%AppData%\ofiles` on Windows. Create `init.lua` there. The project ships a Catppuccin Mocha starter and Catppuccin Mocha, Tokyo Night, Gruvbox Dark, Nord, Kanagawa Wave, Rosé Pine, and Everforest Dark palette modules:

```sh
config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/ofiles"
mkdir -p "$config_dir/themes" "$config_dir/profiles"
[ -e "$config_dir/init.lua" ] || cp config/init.lua "$config_dir/init.lua"
for source in config/themes/*.lua; do
  destination="$config_dir/themes/$(basename "$source")"
  [ -e "$destination" ] || cp "$source" "$destination"
done
for source in config/profiles/*.lua; do
  destination="$config_dir/profiles/$(basename "$source")"
  [ -e "$destination" ] || cp "$source" "$destination"
done
```

From a source checkout, install the binary and seed your personal config in one step:

```sh
make install-config
ofiles
```

For a tagged release archive, extract it and run `scripts/install-config.sh` on Linux/macOS or `pwsh -NoProfile -File scripts/install-config.ps1` on Windows. Both scripts copy the bundled starter, palette modules, and complete profiles into the platform user config directory and preserve existing files. The release archive includes the config assets, so a source checkout is not needed.

If OFiles is already installed, `make install-config` is safe to run again: it adds the starter, palettes, and profiles only when those files do not already exist. It will not replace your edits. The Makefile selects the matching default path on Linux and macOS; set `CONFIG_DIR` to choose another destination. On Windows, run `pwsh -NoProfile -File scripts/install-config.ps1` from the source checkout; it seeds `%AppData%\ofiles` and preserves existing files. Pass `-ConfigDir` to choose another destination. If you used a custom `DATADIR`, pass the same value to `make install-config`.

Inside OFiles, run `:config` to open the active `init.lua` in `$VISUAL` or `$EDITOR`; if neither is set, OFiles uses the system's default opener. Change the palette or keymap, save, then press `F5` (or run `:reload-config`); the change applies immediately, while a bad edit leaves the last working settings active and displays a scrollable error report identifying the file or setting. Press Esc to close it, or use the retained reload binding to retry. The bundled keymap assigns `reload_config` to `f5`; remap or disable it in Lua like any other action. If the file has not been installed yet, `:config` tells you to run `make install-config` (or the release seeder). The starter is a complete Catppuccin Mocha rice with Vim movement, Nerd Font icons, visible command and search prompts, a preview panel, and command shortcuts. Install a Nerd Font in your terminal for the icons; set `no_icons = true` if you prefer plain text. On Unix or with a POSIX-style shell, the starter also configures `bat` for colored, numbered code previews. It is optional: if the command is missing, times out, or fails on a recognized text file, OFiles falls back to its built-in safe preview. The default Windows `cmd.exe` profile uses built-in previews to avoid interpolating paths through the shell.

### Ready-made profiles

![Bundled Lua palette gallery](theme-gallery.svg)

`make install-config` and the release seeders install four complete profiles into `profiles/`, alongside palette modules in `themes/`. Existing profile files are preserved. The installed starter includes a one-line selector: set `selected_profile` near the top of `init.lua` to `"compact"`, `"developer"`, `"light"`, or `"plain"`, then press `F5`. Leave it as `nil` to keep using the editable starter. For example:

```lua
local selected_profile = "compact"
```

The compact profile uses Tokyo Night, a low-noise layout, and Vim movement. The developer profile uses Kanagawa, a roomy preview, Nerd Font icons, and Git aliases (`:gst`, `:branch`, and `:glog`). The light profile uses Catppuccin Latte with readable chrome and the starter's Vim movement. The plain profile uses Nord, ASCII borders, and no Nerd Font icons. You can also type `:profile` to list installed presets or `:profile light` to try the light rice for the current session; this leaves `init.lua` untouched. Set `selected_profile = "light"` in Lua to keep that choice after restart, then press `F5`. Profiles are ordinary Lua tables, so you can edit them or copy their fields into `init.lua` and combine them with your own modules. Set `selected_profile = nil` to return to the starter rice.

Use `:theme` to list installed palettes or `:theme catppuccin-latte` to preview the light palette for this session. This keeps your current layout, keymaps, aliases, and preview settings. To persist a palette choice, set `theme_pack = require("themes.catppuccin-latte")` in `init.lua` and press `F5`.

To try another bundled palette, change the first line to one of these module names and reload:

```lua
local palette = require("themes.kanagawa")
-- themes.catppuccin-latte, themes.catppuccin-mocha, themes.tokyo-night,
-- themes.gruvbox-dark,
-- themes.nord, themes.kanagawa, themes.rose-pine, themes.everforest
```

OFiles reads the `themes` folder beside `init.lua`, so these modules work after installation without a source checkout or rebuild. You can keep all settings in `init.lua`, or split your own modules beside it and load them with `require()`.

With `--config /path/to/config.json`, OFiles looks for `/path/to/init.lua`. `--no-config` skips both JSON and Lua configuration.

## How the config is loaded

For a new setup, edit only `init.lua`; all other configuration files are optional.

Precedence for view settings is: built-in defaults → existing JSON configuration → preferences saved with `:w` in `state.json` → explicit `init.lua` values. Nested Lua tables merge; arrays replace. To let `:w` remember a view option, omit that option from Lua. For example, remove `show_hidden = false` if hidden-file visibility should follow your saved preference.

Favourites, global marks and first-run state are browsing state rather than appearance settings. Once saved interactively, they are restored from `state.json` after Lua loads, so reload does not undo your pins or marks. Lua `favourites` and legacy JSON marks provide the initial values until you save your own. Existing JSON configuration is read for compatibility but is never rewritten by browsing actions. Removing the relevant navigation field from `state.json` restores configured defaults on the next reload.

`:w` writes browsing preferences only. Themes, bindings, layout and custom actions are kept in `init.lua`. A failed reload identifies the offending file or setting and keeps the previous configuration active. `--no-config` disables both configuration and browsing-state persistence.

For existing setups, OFiles still reads `config.json` and optional sibling files (`keymap.json`, `fileops.json`, `theme.json`, `icons.json`, `extensions.json`). The Lua file must return a table: Keys use the same names as the legacy JSON fields:

```lua
return {
  minimal_chrome = false,
  show_preview_text = true,
  keymap = {
    up = { "k", "up" },
    down = { "j", "down" },
  },
  command_aliases = {
    gst = "gs",
    branch = "gco", -- :branch feature/ui forwards arguments to :gco
    gitlog = "!git log --oneline --decorate -20",
  },
}
```

Lua overrides matching JSON values, so you can migrate in small pieces. Nested tables merge recursively; arrays such as key binding lists and favourites replace the corresponding JSON arrays. On Windows using the default `cmd.exe`, the starter omits `preview_providers`, so providers in `extensions.json` remain active. Unknown keys, invalid types, and sparse arrays produce an error that identifies the Lua config file and setting path. Lua syntax and execution errors can also include a source line. The returned table is checked against the actual OFiles config fields; Lua functions are for composing the config, not runtime callbacks.

`require()` can load modules next to `init.lua`, including modules in subdirectories. The bundled starter uses this to keep its Catppuccin palette in `themes/catppuccin-mocha.lua`. To use the light Catppuccin palette, change the require to `themes.catppuccin-latte`; other bundled options include `themes.tokyo-night`, `themes.gruvbox-dark`, `themes.nord`, `themes.kanagawa`, `themes.rose-pine`, and `themes.everforest`:

```lua
local palette = require("themes.catppuccin-mocha")

return {
  theme_pack = palette,
  keymap = {
    command_mode = { ":" },
    search_mode = { "/" },
    preview_down = { "ctrl+e" },
    preview_up = { "ctrl+y" },
  },
}
```

## What you can tune

The complete user-facing top-level settings are `show_preview_text`, `show_preview`, `quiet_mode`, `no_noise_mode`, `minimal_chrome`, `favourites`, `keymap`, `global_marks`, `file_ops`, `hooks`, `preview_providers`, `openers`, `command_aliases`, `theme_pack`, `icon_pack`, `layout`, `border_style`, `hook_timeout_ms`, `ui_scale`, `sort_mode`, `sort_reverse`, `show_hidden`, `show_sizes`, and `no_icons`. The `version` field is managed as config metadata, while `first_run_done` is application state; you normally do not set either in Lua. The sections below describe the nested settings. Set `show_sizes = true` in Lua or `"show_sizes": true` in JSON to add a compact, right-aligned file-size column when the current panel is wide enough; directory rows leave it blank.

`border_style` changes the Miller panels, path bar, and popup outlines. Choose `rounded` for a soft look, `normal` for classic terminal corners, `thick` or `double` for a heavier frame, or `ascii` for a portable box drawing style. For example, set `border_style = "normal"` in `init.lua`, save, and press `F5` (or run `:reload-config`) to preview it immediately.

Undo history is saved separately as `undo.json` in the OFiles user config directory. It keeps up to 50 operations and is written with private permissions through an atomic replace. Linux, macOS, and Windows journal entries use filesystem identity IDs; if OFiles cannot capture a strong ID, it keeps that undo available for the current session but does not save it for restart. The journal refuses to undo when the path now points to a different file. A file lock prevents multiple OFiles instances from overwriting the same journal; additional instances keep their undo history in memory only.

The starter keeps `minimal_chrome = false` so the current path and browsing hints remain visible while you learn the keybindings. Command and search use a full-width, colored row above the file panels, including in minimal mode, so pressing `:` or `/` gives immediate feedback without relying on the terminal's bottom row. Set `minimal_chrome = true` to hide the path and normal browsing footer; active input prompts stay on screen.

## Make it yours

Treat `init.lua` as your personal profile. Keep palettes and reusable values in modules beside it, then compose them with `require()`:

```text
~/.config/ofiles/
├── init.lua
├── keymap.lua
└── themes/
    └── tokyo-night.lua
```

For example, set `local palette = require("themes.kanagawa")` and `local keys = require("keymap")`, then return a table containing `theme_pack = palette` and `keymap = keys`. Split out modules when the profile grows; a single `init.lua` is easiest when starting out. Use the bundled starter or one of the ready-made profiles as a complete working profile and change one section at a time.

Here is a compact starting point for a personal module at `~/.config/ofiles/keymap.lua`:

```lua
return {
  up = { "k", "up" },
  down = { "j", "down" },
  left = { "h", "left" },
  right = { "l", "right" },
  command_mode = { ":" },
  search_mode = { "/" },
  palette = { "ctrl+p" },
  undo = { "u" },
}
```

Then compose that module in `init.lua` with `keymap = require("keymap")`. The Lua keys are action names, matching the keys in `config/keymap.json`; each action can have one or more terminal key names. `toggle_sizes` remaps the `F6` inline file-size toggle.

To switch palettes, edit the `require()` line in `init.lua` to one of `themes.catppuccin-latte`, `themes.catppuccin-mocha`, `themes.tokyo-night`, `themes.gruvbox-dark`, `themes.nord`, `themes.kanagawa`, `themes.rose-pine`, or `themes.everforest`. To use a terminal's own background, set the palette's `background` to an empty string. For a compact setup, set `minimal_chrome = true`; for a more informative setup, keep it false. If Nerd Font glyphs render as boxes, disable icons with `no_icons = true` or replace the glyphs in `icon_pack`.

You can preview an installed palette without editing your config by running `:theme` to list palettes, then `:theme kanagawa` to apply one for the current session. This changes colors only; it keeps the other settings and session changes intact. To make the palette permanent, set `theme_pack = require("themes.kanagawa")` in `init.lua`.

Changes to Lua are live: save the module and press `F5` (or run `:reload-config`). A reload reapplies settings and theme colors without restarting OFiles. JSON settings and Lua overlays reject unknown keys, wrong value types, and invalid values with an error message, leaving the currently active settings intact. A JSON config declaring a version newer than this OFiles build supports reports that version mismatch instead of applying a partial configuration.

`layout` controls the wide-screen Miller column proportions using relative weights. The default `{ parent = 2, current = 5, preview = 3 }` gives the current directory half the width. For a roomier preview, try `{ parent = 2, current = 6, preview = 4 }`; for long filenames, try `{ parent = 1, current = 7, preview = 2 }`. Below 72 columns, the parent column is hidden and the current directory and preview stack vertically when the terminal has enough height. Toggle previews with `P` when you want the file list to use the full screen.

`keymap` accepts every action name in [`config/keymap.json`](../config/keymap.json): `up`, `down`, `left`, `right`, `enter`, `command_mode`, `search_mode`, `quit`, `esc`, `tab`, `backspace`, `preview`, `preview_down`, `preview_up`, `stage`, `paste`, `new_item`, `job_queue`, `toggle_favs`, `mark_fav`, `mounts`, `clear_staged`, `open_external`, `git_conflicts`, `help`, `repeat`, `undo`, `back`, `forward`, `leader`, `palette`, `find`, `finder_up`, `finder_down`, `macro_record`, `macro_play`, `zoom_in`, `zoom_out`, `reset_zoom`, `refresh`, and `reload_config`. `finder_up` and `finder_down` move the selection in `:fzf` and `:find` without consuming characters in the fuzzy query; they default to `ctrl+p` and `ctrl+n`, alongside arrows and Shift+Tab/Tab. Each value is a list of terminal key names. The two finder directions must remain distinct and cannot use Enter, Esc, Backspace, or Ctrl+U, which select, close, edit, or clear the query in finder mode. `reload_config` defaults to `f5`, so you can save `init.lua` in your editor, return to OFiles, and apply the new rice with one keypress. An omitted action keeps its JSON value or built-in default; an explicitly empty list disables that action, for example `up = {}`. OFiles rejects duplicate normal-mode bindings and keys reserved for built-in Vim sequences, search cycling, or numeric prefixes. For example, `command_mode = { "!" }` conflicts with the default `macro_play = { "!" }`; disable or remap one of them. Modal-only bindings such as Tab and Backspace can reuse a normal-mode key. For a modal Vim feel, keep `:` and `/` for command and search, and map movement to `h`, `j`, `k`, and `l`, as the bundled starter does.

`command_aliases` maps a short command name to an OFiles command. Arguments typed after the alias are forwarded as separate, safely quoted arguments, so `branch = "gco"` lets `:branch feature/ui` switch branches. Aliases can point to other aliases (cycles are reported), appear in the fuzzy command palette, and complete with Tab. A target beginning with `!` runs a fixed shell command, such as `gitlog = "!git log --oneline --decorate -20"`; shell aliases intentionally do not accept extra arguments. Aliases take precedence over built-in command names, so choose names that do not collide unless overriding is intended. Reload after editing to make aliases available immediately.

`openers` maps filename extensions or exact filenames to applications for the `o` action. Rules are checked in array order; extensions ignore case and may include multiple suffixes such as `tar.gz`. A matching rule takes priority over the generic `$VISUAL`/`$EDITOR` fallback. Commands run directly without a shell, and the file path is passed as a single argument. Use `{file}`, `{name}`, and `{dir}` inside arguments; if `{file}` is omitted, OFiles appends the full path:

```lua
openers = {
  { extensions = { "pdf" }, command = "zathura", args = { "--", "{file}" } },
  { extensions = { "png", "jpg" }, command = "imv", args = { "{file}" } },
  { names = { "README.md" }, command = "nvim", args = { "{file}" } },
}
```

The same array can be stored in `extensions.json`. These rules choose the external app only; directory navigation and Git diff opening keep their normal behavior. Reload the Lua config to apply changes. For a one-time override, use `:open-with <program> [args...]`; OFiles passes your arguments directly and appends the selected file path, so `:open-with mpv --force-window` opens the current selection without changing your persistent rules.

`theme_pack` accepts these fields: `background`, `foreground`, `comment`, `cyan`, `green`, `orange`, `pink`, `purple`, `red`, `yellow`; `subtle_light`/`subtle_dark`, `highlight_light`/`highlight_dark`, `selection_light`/`selection_dark`, `special_light`/`special_dark`, and `text_light`/`text_dark`; plus `git_modified`, `git_untracked`, `git_added`, `git_deleted`, `git_ignored`, `git_symlink`, and `git_staged`. Hex colors use `#RRGGBB`. If `background` is set, OFiles paints its full view with that color; omit it or set it to `""` to use the terminal's background. Palette colors such as `purple`, `cyan`, `green`, `yellow`, and `red` also supply matching accent or Git-state colors unless you set a more specific field. In Git status badges, the first status character uses `git_staged` when the index has a change; the second uses `git_modified`, `git_added`, `git_deleted`, or `git_untracked` for the worktree state. The bundled palette in [`config/themes/catppuccin-mocha.lua`](../config/themes/catppuccin-mocha.lua) shows all fields.

`icon_pack` accepts `folder`, `file`, `names` (exact filename to glyph), and `exts` (extension to glyph). Use a Nerd Font in your terminal for the bundled glyph examples; the file manager remains usable with icons disabled.

`file_ops` accepts `conflict_policy` (`overwrite`, `skip`, `rename`, or `newer`), `dry_run`, `buffer_size`, `workers`, `retry_limit`, and `resume`.

## Hooks and preview providers

Hooks are shell commands run for OFiles events. Each hook accepts `event`, `command`, optional `timeout_ms`, and optional `working_dir`. `working_dir` resolves relative to the event's current directory. The built-in events are `before-copy`, `on-enter-dir`, `on-select`, and `after-job`. Only `before-copy` can stop an operation; the other events are notifications and cannot block their associated action. `before-copy` receives `event`, `cwd`, the `items` and `options` being copied or moved, plus `action`; direct `:cp` and `:mv` calls also include `src` and `dst`. `on-enter-dir` and `on-select` include `cwd`, `path`, and `name`. `after-job` includes job totals and any failed or skipped items.

A hook can print JSON to allow or reject an operation and show a message:

```json
{"allow": false, "message": "Run the project check before copying."}
```

Empty output allows the operation. Hook output that is not JSON is shown as a message and allows it. A hook's `timeout_ms` overrides `hook_timeout_ms`; the built-in fallback is two seconds. For example, keep a pre-copy policy in a script beside your config and configure it with `command = "./before-copy.sh"`.

Preview providers are tried in array order; the first provider matching a filename or extension runs. Each entry accepts `name`, `command`, optional `names`, optional `extensions`, and optional `timeout_ms`:

```lua
preview_providers = {
  {
    name = "scope",
    extensions = { "md", "rst" },
    command = 'scope.sh "$OFILES_PATH"',
    timeout_ms = 1200,
  },
}
```

The command receives `OFILES_PATH`, `OFILES_CWD`, and `OFILES_NAME`; it also receives a JSON payload on stdin and in `OFILES_PAYLOAD` when that payload is small enough for an environment variable. Return plain text or JSON with a non-empty `preview` or `text` field. A provider timeout defaults to two seconds. If it fails for a recognized text file, OFiles falls back to its built-in text preview. Commands run through the configured shell, so only load provider and hook commands you trust.

## Configuration safety

Lua config is code that runs as your user. OFiles opens Lua's standard libraries, including `io`, `os`, and `require`, so only use config files and modules you trust. To avoid a frozen launch, the main config is limited to 1 MiB and Lua execution has a three-second timeout. Keep config setup fast; do long-running work in external preview providers or hooks instead.

For the JSON settings reference and split-file layout, see [`config/README.md`](../config/README.md). For a complete working Lua example, see [`config/init.lua`](../config/init.lua).
