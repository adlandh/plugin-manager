# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

A macOS desktop app (Go + Fyne) that lists installed audio plugins (AU, VST, VST3, CLAP, AAX). It never loads or runs plugin code and never changes, replaces or deletes plugin contents. It writes only two things: its own Fyne preferences and, when the user disables or enables AUs, the file names of those AUs.

## Commands

Requires Go 1.27.5+ and Xcode Command Line Tools (Fyne uses cgo, so the first build is slow).

```bash
go run .
make build                       # ./plugin-manager, gitignored
make build-app                   # ./Plugin Manager.app, gitignored
make install                     # build-app, then writes to /Applications; INSTALL_DIR=<dir> overrides
make test                        # go test -race ./...
make test-coverage
make lint                        # golangci-lint v2, must report 0 issues
go test -run TestSortByHeader .
go test -run 'TestReadBundle/повреждённый_plist' .   # subtest names are Russian, spaces become _
```

The linker warning `ignoring duplicate libraries: '-lobjc'` is harmless.

The repo has no golangci-lint config of its own: the linter picks up the shared `../.golangci.yml` when it exists. Do not run a plain `golangci-lint run --fix`: the `fieldalignment` fix drops struct field comments. `--enable-only wsl_v5 --fix` is safe.

`Plugin Manager.app` is ad-hoc signed and meant for the machine it was built on. `CFBundleIdentifier` in `Info.plist` must match the ID in `app.NewWithID`.

The app icon source is `assets/icon/AudioPlug.svg`; the PNG and ICNS next to it are generated and committed, so building the app needs no extra tools. Keep the tile at 824×824 with a 100 px margin on the 1024 canvas: macOS 26+ shrinks any other shape onto a grey plate. After editing the SVG, regenerate both (needs `brew install librsvg`):

```bash
rsvg-convert assets/icon/AudioPlug.svg -o assets/icon/AudioPlug.png
iconset="$(mktemp -d)/AudioPlug.iconset"
mkdir "$iconset"
for pt in 16 32 128 256 512; do
  rsvg-convert -w $pt -h $pt assets/icon/AudioPlug.svg -o "$iconset/icon_${pt}x${pt}.png"
  rsvg-convert -w $((pt * 2)) -h $((pt * 2)) assets/icon/AudioPlug.svg -o "$iconset/icon_${pt}x${pt}@2x.png"
done
iconutil -c icns "$iconset" -o assets/icon/AudioPlug.icns
```

## Language

UI strings, code comments, error messages, subtest names, README and OpenSpec artifacts are in Russian. Identifiers, including top-level `Test…` functions, are in English, and so are commit messages (conventional commits).

## Architecture

One `main` package:

- `scan.go`: scanning, filtering, sorting and formatting, no Fyne dependency.
- `toggle.go`: disabling and enabling an AU by renaming it, no Fyne dependency.
- `rename_darwin.go`: the rename that never replaces an existing name. `rename_other.go` is a plain `os.Rename` for CI on Ubuntu.
- `main.go`: window state and layout.
- `widgets.go`: table cell and header, title bar, buttons.
- `theme.go`: colour palette and icons.
- `titlebar_darwin.go`: AppKit code (cgo) that merges the macOS title bar with the content. `titlebar_other.go` is an empty stub: CI builds, tests and lints on Ubuntu, so it never checks the AppKit file. Run `make build-app` and look at the window after changing it.

Data flow: `defaultRoots()` → `scan()` → `ui.all` → `filter()` → `sortBy()` → `ui.shown` → table. `ui.update()` is the only place that derives `shown` from `all`; it runs after every search edit, format button, header tap and completed scan. `filter()` matches the format exactly, so `VST` does not include `VST3`.

Things that span both files:

- **Threading.** `run()` performs an optional action (renaming an AU) and then `scan` in a goroutine and hands the result back through `fyne.Do`; `rescan()` is `run()` without an action. An error of the action joins the scan errors, so it stays visible until the next scan. `ui` fields may only change on the Fyne thread. `compareVersion` is also Fyne-thread only, because its collator keeps internal buffers.
- **"Busy" state** (scanning or renaming) is `u.refresh.Disabled()`; there is no separate flag. While it is set, `updateStatus()` shows only `u.progress`, or the scanning text when that is empty, and hides `u.problems`, the label with errors.
- **Sort order.** `scan` returns plugins ordered by name, and `sortBy` is stable, so the name order from `scan` is the tie-breaker for every column in both directions. Do not re-sort `ui.all` or make `sortBy` unstable.
- **Unknown values** are empty strings in `Plugin`. The table renders them as `—`, and `sortBy` always puts them last. `Size` follows the same rule: it is a decimal byte count kept as a string, and `"0"` is a known size.
- **Marks** (check boxes) live in `ui.checked`, a set of `Plugin.Path`, so all rows of one file are marked together and `update()` never touches them. After every scan `keepMarks()` runs before `u.all` is replaced: it follows a renamed file through `togglePath`, unless a file with that name was already in the old list (an enabled and a disabled copy can coexist), and drops the ones that are gone. `updateMarks()` redraws the check boxes and the panel below the table; call it after changing `checked`. Group actions use `u.all`, so they include rows hidden by the search.
- **A click on a check box** is handled by `pluginTable.Tapped`, not by the cell, for the same reason as the right click below. The cell only draws an icon. `widget.Table` ignores a click on the cell that is already selected, so `OnSelected` moves the selection from `colCheck` to `colName`; without it the second click on the same check box would be lost. The right click and Space also select, so only `tap()` and `onSpace` may change a mark.
- **Right click** is handled by `pluginTable`, not by the cells: Fyne sends every click to the deepest object that implements any tap interface, so a cell with `TappedSecondary` would swallow left clicks and break row selection.
- **Row highlight** is painted by the cells, because `widget.Table` can only highlight one cell. `HideSeparators` hides the table's own marker and lines, and each `cell` draws its background and line over the gap to the next one. Keep the gap itself: the table detects column borders by it, and without it columns cannot be resized with the mouse. After changing `selected` or `hovered`, refresh the table.
- **Columns** are defined once in the `columns` slice (title, width, value, comparator, optional `show`, `tag`, `mono`). The first one, `colCheck`, has no title or comparator: its header is the "mark all shown" button and never sorts. Sorting uses `value`; `show` only changes how a known value looks in the cell. The last column takes the remaining window width in `pluginTable.Resize`; its `width` is the minimum. `updateHeader` records the current widths in `pluginTable.widths`, because `widget.Table` does not expose them.
- **Theme.** `setTheme()` applies, saves and highlights the mode: `"light"`, `"dark"` or `""` (automatic, also used for any unknown value). It is stored in Fyne `Preferences` under the `theme` key. `newTheme()` builds the theme: `appTheme` puts `palette` over the default theme, and manual modes wrap it in `variantTheme`; in automatic mode Fyne itself follows macOS. `main` sets the theme before creating any widget, because Fyne does not repaint widgets whose window is not shown yet. UI tests need `newTestApp`: Fyne's test theme has no colours from `palette`. `TestContrast` requires 4.5:1 for every text and background pair and 3:1 for the check boxes.
- **Icons** in `theme.go` are filled outlines: Fyne drops SVG strokes when it recolours an icon.

Scanning rules that are easy to break:

- An error in one folder is collected and shown in the status line, never aborts the walk. A missing root is not an error.
- Bundles are not descended into when looking for plugins; only `bundleSize` walks their contents. Any error in there makes the size unknown and goes to the status line: never show a partial sum. A symlink to a bundle counts as a plugin, but the callback must return `nil` for it: `SkipDir` on a non-directory would skip its siblings.
- A disabled AU is a `.component` whose file name ends with `.disabled` (`disabledSuffix`, any letter case): macOS stops registering it as an Audio Unit. `cutDisabled` is the only place that recognises the suffix, and only for the `AU` format, so `Synth.vst3.disabled` is not a plugin. `Plugin.Path` keeps the suffix; the name taken from the file name does not. The file name is the only record of the state.
- One `.component` can declare several Audio Units, giving several rows with the same path. AU vendor comes from the `Vendor: Name` component name; otherwise vendor is the second part of `CFBundleIdentifier`.

Renaming rules (`toggle.go`):

- `togglePlugins` takes any number of files and adds or removes `disabledSuffix` in the same folder. A failure with one file does not stop the others. It refuses when the new name is taken, even by a dangling symlink: never overwrite. A symlinked plugin is renamed itself, its target stays untouched.
- It tries `renameExclusive` first and asks for administrator rights only for the files that failed with `fs.ErrPermission`: one `osascript` call for all of them, so macOS asks for the password once. The password dialog belongs to macOS. This is the usual case: `/Library/Audio/Plug-Ins/Components` belongs to root.
- `renameScript` runs as root, so it must stay a constant. It takes pairs of arguments, old and new path. Pass paths only as arguments and quote them with `quoted form of`; never build the script from a path. It checks again that each new name is free, because `mv` would move the plugin into an existing directory. That check and `mv` are not atomic: a name taken between them is an accepted gap, closing it needs a helper that runs as root.
- When the script fails, `toggleAsAdmin` looks at the disk to see which files were renamed. Do not parse the message: it is localised.
- A closed password dialog is recognised by the code `-128`, not by its localised text, and is not an error: files that needed no password are still renamed.
- Tests replace the `osascript` variable, so they never ask for a password. `TestRenameScript` runs the real script without administrator rights.

The double `Resize` in `update()` works around a Fyne 2.8.5 bug in `ScrollToTop`; `TestSortScrollsToTop` covers it.

UI tests use Fyne's headless `test` package (`test.NewTempApp`), so they need no display.

## Specs

`openspec/specs/` describes the required behaviour (`plugin-inventory`: the plugin list, `plugin-selection`: check boxes for several AUs, `au-toggle`: disabling and enabling AUs, `app-bundle`: the app icon, `app-theme`: the light, dark and automatic theme, `app-window`: the title bar and readability); update it when behaviour changes. Artifacts are written in Russian, but structural headings and SHALL/MUST stay in English (`openspec/config.yaml`). `openspec/changes` is gitignored, so in-progress changes exist only locally.

## Linear

When a change comes from a Linear issue, keep the issue status in step with the work:

- **In Progress**: once the spec is written and implementation starts, as the very first step, before any code changes. Writing the spec alone does not change the status.
- **In Review**: right after the PR is created.
- **Done**: after the PR is merged, not before.
