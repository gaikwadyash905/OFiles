# Compatibility and scope

OFiles focuses on file navigation, previews and reliable file operations. Lua is
the recommended customization entry point; an editor, shell and dedicated Git
client supply their own interfaces. V1 does not add a plugin marketplace,
embedded editor, multiplexer, cloud accounts, AI assistant, or remote-filesystem
framework.

## Existing setups continue to work

- `:preview` is the canonical preview toggle. `:vs` and `:sp` remain aliases;
  neither creates an editor split.
- Command aliases remain executable and completable. Built-in aliases resolve
  to one canonical palette entry instead of duplicating the default list.
- Git status, changed-file navigation and diff previews remain core features.
  Advanced Git commands (`:ga`, `:gu`, `:ghs`, `:ghu`, `:gbr`, `:gco`, `:gcb`,
  `:gconflicts`, `:gopen`, `:gd`) remain available through command mode and
  palette search, but do not occupy the default palette. Prefer `:lazygit` for
  a full Git interface; Lazygit is optional and installed separately.
- Recorded `:macro` commands and persisted `:workflow` definitions still work.
  They remain searchable, but are omitted from the empty palette. New
  customization should use Lua command aliases, openers and preview providers.
  Lua composes configuration; it does not provide arbitrary runtime callbacks.
- Legacy JSON configuration remains readable. Browsing actions now write
  `state.json` beside the active configuration rather than rewriting those files.
  No migration deletes or edits your existing settings. Lua's explicit view
  settings win over saved preferences; interactive favourites and global marks
  are restored after Lua so reload preserves them.
- Root `ofiles` and `explorer` in a source checkout are POSIX launch scripts
  requiring Go and Make. They build the current source into `.build/ofiles`.
  On Windows build with `go build -o ofiles.exe ./cmd/explorer`. Installed and
  release executables are native binaries and require neither Go nor Make.

Windows shell completion leaves paths containing `%` or `!` unchanged because cmd variable expansion can alter them even inside quotes. POSIX completion quotes metacharacters literally.

## Release boundary

Linux is the locally exercised environment. macOS and Windows have build and
native test jobs defined in CI; a cross-build or Wine run does not establish
native desktop support. Native results matching the final source and desktop
checks remain release requirements, tracked in `TODO.md` in a checkout.
The checklist is not included in release archives; consult the repository for
current release verification status.

Windows currently uses OFiles-managed Trash, separate from the system Recycle
Bin. macOS uses Finder Trash with OFiles restore metadata. Real desktop
clipboard, openers, removable/network volumes and platform Trash behavior must
be checked on those systems before claiming equivalent support.

After the bounded V1 fixes and validation, release the file manager and choose
subsequent changes from repeated daily-use friction. Additional application
subsystems are not part of that release gate.
