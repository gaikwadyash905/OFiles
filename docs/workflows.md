# Daily workflows

OFiles is a keyboard-driven file manager. Its core loop is navigate, select,
inspect, and act. Your editor, shell, and Git tools remain separate applications.
Bindings below are defaults; the command palette shows configured shortcuts.

## Navigate and find

Use `h/j/k/l` to go to the parent, down the list, up the list, and into a folder. `/` filters the
current folder; Enter keeps the filter and Esc clears it. `f` finds paths below
the current folder; `g f` searches the Git project. Type immediately while the
index builds. Pickers accept arrows and configured `finder_up`/`finder_down`
bindings (Ctrl+P/Ctrl+N by default). Enter chooses; Esc closes.

Ctrl+O/Ctrl+I go back/forward, preserving the prior filter, selection and scroll
where the listing allows. `:cd -` toggles between the last two folders. Ctrl+R
refreshes after outside changes without deliberately resetting your selection.

## Keep frequently used destinations close

Run `:pin` to pin the current folder. `m` pins or unpins the selected file or
folder. `F` opens favourites; the first nine entries have numbered slots.
Press `,1` through `,9`, or run `:jump 1`, to jump directly. A file favourite
opens its parent with the file selected. In the favourites picker, `/` filters
and `m` removes an entry. Filtering does not change slot numbers.

Favourites are an ordered persistent destination list. Marks are saved positions:
`,ma` saves session mark `a`, and `,'a` returns to it. Uppercase marks persist
across launches. Use `g r` to jump to the Git root; `g f` finds project files
without maintaining a second collection of bookmarks.

## Copy and move

Space toggles items in the shared staging area. The cursor indicates the current
row; `*` marks a staged copy and `>` marks a staged move. Visual mode (`v`) selects
a range; Space stages that range. `yy` sets copy intent; `ym` sets move intent.
That intent applies to **every staged item**, including items from other folders.

Navigate to the destination. The footer shows COPY or MOVE, the staged count,
and the current destination. Press `p` to paste. `D` clears pending staging.
Nothing is moved merely by choosing move intent.

Conflicts use the configured policy; an overwrite requires confirmation. Failed,
skipped and dry-run items remain staged. Ctrl+J shows job progress, failures,
cancellation and retry. Progress remains visible with minimal chrome enabled.

## Rename, Trash and undo

`r` renames the selected item. For a batch, stage files in the current folder
and run `:rename-regex '^draft-' 'final-'`. Review each old → new mapping before
confirming. Use arrows, PgUp/PgDown or Home/End to scroll the plan. Esc cancels;
the plan itself changes no files. Colliding destinations are rejected.

`dd` moves the selected item to Trash after confirmation. `u` undoes supported
operations; `:trash` opens Trash and `:restore` restores a selected trashed item.
Permanent deletion (`dD`) requires typing DELETE and cannot be undone. Directory
merge moves and some overwrite shapes are outside undo; see the full operation
reference in the [README](../README.md).

## Hand off to your tools

`o` opens the selected file using a matching Lua opener, then `$VISUAL`/`$EDITOR`
or the system opener. `:open-with nvim` chooses an application once and passes
the selected path directly, without shell interpolation.

`:shell` opens your interactive shell here; exit it to return to the refreshed
file list. `:!command` captures output inside OFiles. For full terminal apps use
the shell handoff. `:lazygit` opens a separately installed Lazygit here and
refreshes OFiles when it exits. OFiles keeps status and diff previews close to
your files without requiring you to manage Git inside the file manager.

To change the calling shell's directory when leaving OFiles, use the `o()`
directory-chooser function from the [README](../README.md).

## Customize without rebuilding

Install the starter, run `:config`, edit `init.lua`, save and press F5. A bad
reload leaves the working configuration active. Themes, bindings, openers and
custom command aliases live in this one entry point. `:theme` and `:profile`
offer session previews. Use `no_icons = true` and `border_style = "ascii"` for
a plain terminal, or try `:profile plain` if installed.

`:w` saves browsing preferences in `state.json`; it never edits your Lua.
Explicit Lua values win over saved view preferences. Remove a view field from
Lua to let `:w` remember it. See the [configuration guide](configuration.md)
for precedence, reusable modules, and the complete reference.
