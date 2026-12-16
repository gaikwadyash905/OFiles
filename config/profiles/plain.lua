-- Portable plain-text profile for terminals without Nerd Font glyph support.
local palette = require("themes.nord")

return {
  theme_pack = palette,
  minimal_chrome = false,
  show_preview = true,
  show_preview_text = true,
  border_style = "ascii",
  no_icons = true,
  layout = { parent = 2, current = 5, preview = 3 },
  keymap = {
    up = { "k", "up" }, down = { "j", "down" },
    left = { "h", "left" }, right = { "l", "right" },
    command_mode = { ":" }, search_mode = { "/" },
    preview = { "P" }, palette = { "ctrl+p" }, undo = { "u" },
  },
}
