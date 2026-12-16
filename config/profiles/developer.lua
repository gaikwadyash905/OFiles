-- Git-oriented profile with a roomy preview and readable chrome.
local palette = require("themes.kanagawa")

return {
  theme_pack = palette,
  minimal_chrome = false,
  show_preview = true,
  show_preview_text = true,
  border_style = "double",
  no_icons = false,
  layout = { parent = 2, current = 5, preview = 5 },
  sort_mode = "name",
  keymap = {
    up = { "k", "up" }, down = { "j", "down" },
    left = { "h", "left" }, right = { "l", "right" },
    command_mode = { ":" }, search_mode = { "/" },
    preview = { "P" }, preview_down = { "ctrl+e" }, preview_up = { "ctrl+y" },
    palette = { "ctrl+p" }, find = { "f", "ctrl+t" }, undo = { "u" },
  },
  command_aliases = {
    gst = "gs",
    branch = "gco",
    glog = "!git log --oneline --decorate -20",
  },
  icon_pack = {
    names = { Dockerfile = "", Makefile = "", [".gitignore"] = "" },
    exts = { go = "", lua = "", md = "", rs = "" },
  },
}
