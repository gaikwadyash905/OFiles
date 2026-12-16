# Development

This guide maps the code paths that are useful when changing OFiles and shows the checks that catch the most common regressions.

## Repository map

- `cmd/explorer` owns flags, startup, config loading, and the Bubble Tea program lifecycle.
- `internal/ui` owns terminal input, rendering, command dispatch, previews, Git workflows, and background jobs. `app.go` is the Bubble Tea model; `commands.go` handles command-mode actions; `miller.go` renders the main browser; `commands_registry.go` supplies command help and palette metadata.
- `internal/fs` owns filesystem operations, directory listing and cache behavior, Trash, mounts, and Git status. Keep operating-system-specific code in files with Go build constraints, such as `mounts_linux.go` and `trash_mount_windows.go`.
- `internal/config` owns JSON and Lua decoding, validation, merging, and config paths. `config/` contains the installed Lua starter, themes, and profiles; `docs/configuration.md` explains how users customize them.
- `internal/models` contains shared UI and file data. `internal/search` contains reusable matching and ranking logic. `internal/util` contains path, command, clipboard, and terminal-text helpers.

## Change boundaries

Bubble Tea's `Update` path should stay responsive. Do filesystem scans, external commands, and long-running mutations in a `tea.Cmd` or job worker, then publish a typed message back to the model. Associate asynchronous preview and Git work with its request token or generation so stale results cannot replace newer UI state.

Keep destructive filesystem behavior in `internal/fs`, where it can be exercised without a terminal. Treat symlinks and mount boundaries deliberately; use no-replace moves where overwriting would lose data. UI code should present the operation and its result, not reimplement its safety rules.

When changing command behavior, update `commands_registry.go` so help and the command palette stay in sync. When changing key names or defaults, check both `config/keymap.json` and the Lua starter in `config/init.lua`. Keep user-visible settings documented in `docs/configuration.md` and the main workflow in `README.md`.

## Local checks

Run the checks from the repository root:

```sh
make test
make race
make vet
make pty-smoke
```

`make pty-smoke` builds the current source and drives it through a real pseudo-terminal. It checks command execution, live search, indexed fuzzy matching and configured result selection (Ctrl+N by default, Alt+J in the Lua rice), rename of the selected result, the shell handoff, prompt visibility at normal and minimal sizes, live config reload, clean exit, and terminal restoration. Run `make pty-smoke-terminals` to repeat those flows with `screen-256color` and `tmux-256color`, or set `OFILES_TEST_TERM` to another terminfo name. Run `python3 scripts/pty_smoke.py ./ofiles` or `./explorer` when changing the checked-in launchers; these scripts build the current source, while release packaging builds native executables directly.

Cross-build platform-specific code before changing build tags or system integrations:

```sh
GOOS=darwin GOARCH=arm64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=arm64 go build ./...
```

These checks prove compilation, not runtime behavior on that operating system. Native CI runs the unit suite on macOS and Windows; real desktop behavior for mounts, clipboard, Trash, openers, and interactive terminals still needs platform runtime coverage.

## UI snapshots and screenshots

Rendering snapshots live in `internal/ui/testdata/snapshots`. Update them only when the terminal output change is intentional, and review the text diff. The checked-in search screenshot is generated from the search snapshot:

```sh
python3 scripts/render_snapshot_svg.py \
  internal/ui/testdata/snapshots/search.snap \
  assets/screenshots/search_mode.svg
```

CI regenerates the SVG and compares it with the checked-in artifact, so commit both changes when the search rendering intentionally changes.

The fuzzy-finder screenshot is generated from its current-folder UI snapshot:

```sh
python3 scripts/render_fzf_snapshot_svg.py \
  internal/ui/testdata/snapshots/finder.snap \
  assets/screenshots/fuzzy_finder.svg
```

CI also regenerates this SVG and compares it with the checked-in artifact.

CI checks local Markdown links and image paths in the README and bundled configuration guides:

```sh
python3 scripts/check_markdown_links.py
```

The Lua palette gallery in `docs/theme-gallery.svg` is generated from the bundled theme modules. Regenerate it after changing a palette:

```sh
python3 scripts/render_theme_gallery.py config/themes docs/theme-gallery.svg
```

CI also checks that generated gallery against the source palettes.

## Benchmarks

Run focused benchmarks with `go test` and `-benchmem`, for example:

```sh
go test ./internal/search -run '^$' -bench BenchmarkFuzzyIndex -benchmem
go test ./internal/fs -run '^$' -bench BenchmarkListDir -benchmem
```

Directory benchmarks create their fixtures outside the timed section. Compare the same benchmark, fixture, architecture, and Go version before attributing a change to an optimization.
