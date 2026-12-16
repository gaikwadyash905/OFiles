-- Compact, low-noise profile. Copy the profiles directory beside init.lua.
local palette = require("themes.tokyo-night")

return {
  theme_pack = palette,
  minimal_chrome = true,
  show_preview = true,
  show_preview_text = true,
  border_style = "rounded",
  no_icons = false,
  layout = { parent = 1, current = 7, preview = 2 },
  keymap = {
    up = { "k", "up" }, down = { "j", "down" },
    left = { "h", "left" }, right = { "l", "right" },
    command_mode = { ":" }, search_mode = { "/" },
    preview = { "P" }, preview_down = { "ctrl+e" }, preview_up = { "ctrl+y" },
    palette = { "ctrl+p" }, undo = { "u" },
  },
}
