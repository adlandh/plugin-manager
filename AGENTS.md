# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

A macOS desktop app (Go + Fyne) that lists installed audio plugins (AU, VST, VST3, CLAP, AAX). It only reads plugin files: it never loads or runs plugin code. The only thing it writes is its own Fyne preferences.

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

The app icon source is `icon/AudioPlug.svg`; the PNG and ICNS next to it are generated and committed, so building the app needs no extra tools. Keep the tile at 824×824 with a 100 px margin on the 1024 canvas: macOS 26+ shrinks any other shape onto a grey plate. After editing the SVG, regenerate both (needs `brew install librsvg`):

```bash
rsvg-convert icon/AudioPlug.svg -o icon/AudioPlug.png
iconset="$(mktemp -d)/AudioPlug.iconset"
mkdir "$iconset"
for pt in 16 32 128 256 512; do
  rsvg-convert -w $pt -h $pt icon/AudioPlug.svg -o "$iconset/icon_${pt}x${pt}.png"
  rsvg-convert -w $((pt * 2)) -h $((pt * 2)) icon/AudioPlug.svg -o "$iconset/icon_${pt}x${pt}@2x.png"
done
iconutil -c icns "$iconset" -o icon/AudioPlug.icns
```

## Language

UI strings, code comments, error messages, subtest names, README and OpenSpec artifacts are in Russian. Identifiers, including top-level `Test…` functions, are in English, and so are commit messages (conventional commits).

## Architecture

One `main` package: `scan.go` has no Fyne dependency, `main.go` is the window.

Data flow: `defaultRoots()` → `scan()` → `ui.all` → `filter()` → `sortBy()` → `ui.shown` → table. `ui.update()` is the only place that derives `shown` from `all`; it runs after every search edit, header tap and completed scan.

Things that span both files:

- **Threading.** `rescan()` runs `scan` in a goroutine and hands the result back through `fyne.Do`. `ui` fields may only change on the Fyne thread. `compareVersion` is also Fyne-thread only, because its collator keeps internal buffers.
- **"Scanning" state** is `u.refresh.Disabled()`; there is no separate flag. While it is set, `updateStatus()` shows only the scanning text.
- **Sort order.** `scan` returns plugins ordered by name, and `sortBy` is stable, so the name order from `scan` is the tie-breaker for every column in both directions. Do not re-sort `ui.all` or make `sortBy` unstable.
- **Unknown values** are empty strings in `Plugin`. The table renders them as `—`, and `sortBy` always puts them last. `Size` follows the same rule: it is a decimal byte count kept as a string, and `"0"` is a known size.
- **Right click** is handled by `pluginTable`, not by the cells: Fyne sends every click to the deepest object that implements any tap interface, so a cell with `TappedSecondary` would swallow left clicks and break row selection.
- **Columns** are defined once in the `columns` slice (title, width, value, comparator, optional `show`). Sorting uses `value`; `show` only changes how a known value looks in the cell.

- **Theme.** `setTheme()` is the only place that applies, saves and highlights the mode: `"light"`, `"dark"` or `""` (automatic, also used for any unknown value). It is stored in Fyne `Preferences` under the `theme` key. Manual modes wrap the default theme in `variantTheme`; in automatic mode Fyne itself follows macOS. `main` applies the saved mode, not `newUI`: otherwise UI tests would lose Fyne's test theme.

Scanning rules that are easy to break:

- An error in one folder is collected and shown in the status line, never aborts the walk. A missing root is not an error.
- Bundles are not descended into when looking for plugins; only `bundleSize` walks their contents. Any error in there makes the size unknown and goes to the status line: never show a partial sum. A symlink to a bundle counts as a plugin, but the callback must return `nil` for it: `SkipDir` on a non-directory would skip its siblings.
- One `.component` can declare several Audio Units, giving several rows with the same path. AU vendor comes from the `Vendor: Name` component name; otherwise vendor is the second part of `CFBundleIdentifier`.

The double `Resize` in `update()` works around a Fyne 2.8.5 bug in `ScrollToTop`; `TestSortScrollsToTop` covers it.

UI tests use Fyne's headless `test` package (`test.NewTempApp`), so they need no display.

## Specs

`openspec/specs/` describes the required behaviour (`plugin-inventory`: the plugin list, `app-bundle`: the app icon, `app-theme`: the light, dark and automatic theme); update it when behaviour changes. Artifacts are written in Russian, but structural headings and SHALL/MUST stay in English (`openspec/config.yaml`). `openspec/changes` is gitignored, so in-progress changes exist only locally.

## Linear

When a change comes from a Linear issue, keep the issue status in step with the work:

- **In Progress**: once the spec is written and implementation starts, as the very first step, before any code changes. Writing the spec alone does not change the status.
- **In Review**: right after the PR is created.
- **Done**: after the PR is merged, not before.
