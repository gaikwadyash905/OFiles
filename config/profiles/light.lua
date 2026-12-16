-- Light palette profile with the starter's readable chrome and Vim movement.
local palette = require("themes.catppuccin-latte")

return {
  theme_pack = palette,
  minimal_chrome = false,
  show_preview = true,
  show_preview_text = true,
  border_style = "rounded",
  no_icons = false,
  show_sizes = false,
  layout = { parent = 2, current = 6, preview = 4 },
  keymap = {
    up = { "k", "up" }, down = { "j", "down" },
    left = { "h", "left" }, right = { "l", "right" },
    command_mode = { ":" }, search_mode = { "/" },
    preview = { "P" }, preview_down = { "ctrl+e" }, preview_up = { "ctrl+y" },
    palette = { "ctrl+p" }, undo = { "u" },
  },
}
