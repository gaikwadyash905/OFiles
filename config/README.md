# Configuration

Use `init.lua` for a new setup: it configures appearance, bindings, file operations, openers, and custom command aliases in one place. No JSON configuration is required. `:config` opens it and F5 reloads it; an invalid reload preserves the active settings.

`state.json` stores browsing preferences saved with `:w`, favourites, persistent marks, and first-run state. OFiles does not rewrite your Lua or legacy JSON files. Explicit Lua view settings win over saved preferences; saved favourites and marks preserve your interactive changes across reloads. Remove a view setting from Lua if you want `:w` to control it.

The following JSON files remain supported for existing setups:
- `default.json`: core UI and state settings.
- `keymap.json`: keybindings.
- `fileops.json`: copy/move conflict policy and worker tuning.
- `theme.json`: color overrides.
- `icons.json`: Nerd Font icon overrides.
- `extensions.json`: hooks, preview providers, per-file openers, and hook timeout.
- `init.lua`: Lua overlay, loaded after the JSON files.

The default user config directory is `os.UserConfigDir()/ofiles`: `${XDG_CONFIG_HOME:-$HOME/.config}/ofiles` on Linux, `~/Library/Application Support/ofiles` on macOS, and `%AppData%\ofiles` on Windows. Lua settings override JSON settings with the same key; nested tables merge and arrays replace. Lua modules can be placed beside `init.lua` and loaded with `require()`. From inside the app, `:config` opens `init.lua` in `$VISUAL` or `$EDITOR` (or the system default opener); save changes and press `F5` (or run `:reload-config`) to apply them live.

Misspelled keys in JSON files and Lua overlays produce a useful load or reload error instead of being silently ignored. A config declaring a newer version than the installed OFiles supports reports that mismatch rather than applying partial settings.

Install the application with `make install`, then run `make install-config` to seed the platform config directory with [`init.lua`](init.lua), the [`themes`](themes) palettes, and the [`profiles`](profiles) presets. Existing user files are preserved; set `CONFIG_DIR` to choose another destination. The Makefile target supports Linux and macOS. Release archives include portable seeders: run `scripts/install-config.sh [--config-dir PATH]` on Linux/macOS or `pwsh -NoProfile -File scripts/install-config.ps1 [-ConfigDir PATH]` on Windows. Inside OFiles, run `:config` to edit `init.lua`, then press `F5` (or run `:reload-config`) to apply changes live. A complete setup walkthrough and field reference is in [`docs/configuration.md`](../docs/configuration.md).

The bundled Lua starter uses Catppuccin Mocha and Nerd Font glyphs, Vim-style `h/j/k/l` movement, a visible mode bar, and familiar preview and command shortcuts. Type `:profile` to list presets or `:profile light` to preview the light rice for the session; set `selected_profile = "light"` in `init.lua` and press `F5` to keep it after restart. Type `:theme` to list palettes or `:theme catppuccin-latte` to preview only the light palette; set `theme_pack = require("themes.catppuccin-latte")` in Lua to keep it after restart. Set `selected_profile = nil` to return to the editable starter. On Unix or with a POSIX-style shell, `bat` provides colored, numbered previews for source and config files when installed; if it is missing or fails, OFiles uses its built-in text preview. The default Windows `cmd.exe` profile uses built-in previews to avoid shell interpolation of file paths. `bat` is optional and adds no install dependency. The profile is designed for ricing: swap the palette, icon maps, layout ratios, keymaps, preview providers, or command aliases to match your terminal setup. Bundled palettes: Catppuccin Latte and Mocha, Tokyo Night, Gruvbox Dark, Nord, Kanagawa Wave, Rosé Pine, and Everforest Dark. Ready-made Lua profiles: `compact`, `developer`, `light`, and `plain`. Set `minimal_chrome = true` for a cleaner screen; command and search retain a full-width colored prompt either way. See the [configuration guide](../docs/configuration.md) for module layouts, theme switching, and the complete field reference.

Set `border_style` in Lua to `rounded`, `normal`, `thick`, `double`, or `ascii` to restyle panels, the path bar, and popups live.
