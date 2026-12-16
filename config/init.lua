-- Copy this file and the themes directory to your user config directory:
--   ~/.config/ofiles/init.lua
-- Lua tables override the matching values loaded from the JSON config files.

-- Set this to "compact", "developer", "light", or "plain" to use a complete bundled
-- profile instead of the editable starter below. Press F5 to apply changes.
local selected_profile = nil
if selected_profile then
  return require("profiles." .. selected_profile)
end

local palette = require("themes.catppuccin-mocha")

-- Personal command names show up in : completion and the command palette.
-- Keep these short and easy to type from the keyboard.
local aliases = {
  gst = "gs",
  git = "lazygit",
  glog = "!git log --oneline --decorate -20",
}

-- Use bat for colored, numbered source previews when it is installed. Avoid
-- interpolating paths through cmd.exe; Windows users with a POSIX-style shell
-- can use the same safely quoted provider as Unix users.
local configured_shell = os.getenv('SHELL') or ''
local windows_cmd = package.config:sub(1, 1) == '\\' and configured_shell == ''
local preview_providers
if not windows_cmd then
  preview_providers = {
    {
      name = "bat",
      extensions = {
        "go", "rs", "py", "js", "jsx", "ts", "tsx", "lua", "json", "jsonc",
        "yaml", "yml", "toml", "md", "sh", "bash", "zsh", "fish", "c", "h",
        "cpp", "hpp", "java", "kt", "swift", "sql", "html", "css", "xml", "diff",
      },
      names = { "Dockerfile", "Makefile", ".gitignore", ".env" },
      command = 'bat --color=always --style=numbers --paging=never --line-range 1:120 "$OFILES_PATH"',
      timeout_ms = 500,
    },
  }
end

local profile = {
  -- Explicit Lua view values override preferences saved with :w. Remove a view
  -- value below if you want OFiles to remember your last saved choice instead.
  -- Keep the path and mode bar visible on a fresh install so Vim-style
  -- command and search modes are obvious. Set true for a cleaner layout.
  minimal_chrome = false,
  show_preview = true,
  show_preview_text = true,
  ui_scale = 0,
  border_style = "rounded", -- rounded, normal, thick, double, or ascii
  sort_mode = "name",
  sort_reverse = false,
  show_hidden = false,
  no_icons = false,
  show_sizes = false,

  -- Relative weights for parent, current, and preview columns on wide screens.
  layout = { parent = 2, current = 6, preview = 4 },

  keymap = {
    -- Entries replace the binding list for that action. Unspecified actions
    -- keep their JSON settings or fall back to the built-in defaults.
    up = { "k", "up" },
    down = { "j", "down" },
    left = { "h", "left" },
    right = { "l", "right" },
    command_mode = { ":" },
    search_mode = { "/" },
    preview = { "P" },
    toggle_sizes = { "f6" },
    preview_down = { "ctrl+e" },
    preview_up = { "ctrl+y" },
    palette = { "ctrl+p" },
    find = { "f", "ctrl+t" },
    finder_up = { "ctrl+p" },
    finder_down = { "ctrl+n" },
    undo = { "u" },
    reload_config = { "f5" },
  },

  -- Add personal command shortcuts here. Aliases are available in : mode and
  -- the command palette; arguments are safely forwarded to OFiles commands.
  command_aliases = aliases,

  -- Route selected file types through a terminal or desktop app. Commands are
  -- executed directly (without a shell); {file}, {name}, and {dir} are safely
  -- substituted as individual arguments. Matching rules take priority over
  -- the generic VISUAL/EDITOR fallback.
  -- openers = {
  --   { extensions = { "pdf" }, command = "zathura", args = { "--", "{file}" } },
  --   { names = { "README.md" }, command = "nvim", args = { "{file}" } },
  -- },

  theme_pack = palette,

  icon_pack = {
    folder = "",
    file = "",
    names = {
      Dockerfile = "",
      Makefile = "",
      [".gitignore"] = "",
    },
    exts = {
      go = "",
      lua = "",
      md = "",
      rs = "",
    },
  },

  file_ops = {
    conflict_policy = "rename",
    workers = 4,
    resume = true,
  },

  -- Add your own paths here. Tilde paths expand to your home directory.
  favourites = { "~/src", "~/Downloads" },
}

-- Keep JSON preview providers intact when the default Windows shell cannot
-- safely run the optional POSIX-style bat command.
if preview_providers then
  profile.preview_providers = preview_providers
end

return profile
