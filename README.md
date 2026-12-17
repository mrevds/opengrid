<p align="center">
  <img src="packaging/linux/icons/opengrid.svg" width="120" height="120" alt="OpenGrid logo" />
  &nbsp;&nbsp;&nbsp;
  <a href="https://github.com/mrevds"><img src=".github/assets/mrevds-higanbana.svg" width="120" height="120" alt="mrevds — higanbana logo" title="by mrevds" /></a>
</p>

<h1 align="center">OpenGrid</h1>

<p align="center">
  <strong>Fast, clean, open-source desktop spreadsheet editor</strong><br/>
  Built with Go, Wails v2, and TypeScript + HTML5 Canvas (zero heavy JS frameworks)
</p>

<p align="center">
  <a href="https://github.com/mrevds/opengrid/releases/latest"><img src="https://img.shields.io/github/v/release/mrevds/opengrid?label=release&color=f97316" alt="Latest release" /></a>
  <a href="https://github.com/mrevds/opengrid/releases"><img src="https://img.shields.io/github/downloads/mrevds/opengrid/total?label=downloads&color=f59e0b" alt="Total downloads" /></a>
  <a href="https://github.com/mrevds/opengrid/releases/latest"><img src="https://img.shields.io/github/downloads/mrevds/opengrid/latest/total?label=latest%20release%20downloads&color=0ea5e9" alt="Latest release downloads" /></a>
  <a href="https://github.com/mrevds/opengrid/stargazers"><img src="https://img.shields.io/github/stars/mrevds/opengrid?style=flat&color=eab308" alt="Stars" /></a>
</p>
<p align="center">
  <a href="https://github.com/mrevds/opengrid/actions/workflows/ci.yml"><img src="https://github.com/mrevds/opengrid/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/mrevds/opengrid/actions/workflows/release.yml"><img src="https://github.com/mrevds/opengrid/actions/workflows/release.yml/badge.svg" alt="Release build" /></a>
  <img src="https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-18223d" alt="Platforms" />
  <img src="https://img.shields.io/github/go-mod/go-version/mrevds/opengrid?color=00add8" alt="Go version" />
  <a href="https://github.com/mrevds/opengrid/commits/main"><img src="https://img.shields.io/github/last-commit/mrevds/opengrid?color=64748b" alt="Last commit" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/mrevds/opengrid?color=16a34a" alt="License" /></a>
</p>

<p align="center">
  <a href="#install"><strong>Install</strong></a> ·
  <a href="https://github.com/mrevds/opengrid/releases/latest"><strong>Download</strong></a> ·
  <a href="https://github.com/mrevds/opengrid/issues">Issues</a>
</p>

---

Designed with a familiar Microsoft Excel Ribbon interface, native `.xlsx` compatibility, and a pure-Go calculation engine capable of handling `1,048,576 × 16,384` sparse grids at 60 FPS.

## Key Features

- **High-Performance Sparse Grid**: `64×64` bitmask-indexed chunk storage + interned string pool + HiDPI Canvas virtualized rendering (~140 kB gzipped frontend bundle, ~16 MB native macOS app).
- **Excel-Compatible Formula Engine**:
  - **200+ built-in functions** (`XLOOKUP`, `VLOOKUP`, `INDEX/MATCH`, `SUMIFS`, `FILTER`, `SORT`, `UNIQUE`, `LET`, `LAMBDA`, `MAP`, `REDUCE`, `SCAN`, `VSTACK`, `HSTACK`, `TAKE`, `DROP`, `TOCOL`, `CHOOSECOLS`, `REGEXTEST/EXTRACT/REPLACE`, financial `PMT/NPV/IRR/XIRR`, etc.) + **160+ Russian Excel aliases** (`СУММ`, `ВПР`, `ЕСЛИ`, `ФИЛЬТР`, `ПРОСМОТРХ`, ...).
  - Dynamic array spilling (`#SPILL!`), Structured Table references (`Table1[@Price]*Table1[@Qty]`, `SUM(Table1[Amount])`), 3D cross-sheet references (`Jan:Dec!B5`), automatic formula rewriting on row/column inserts, deletes, and sheet renames.
  - Level-parallel topological DAG recalculation, cycle detection (`#CYCLE!`), and optional **Iterative Calculation** mode for circular financial models.
- **Native `.xlsx`, `.csv`, `.tsv`, and Print/PDF**:
  - Atomic `.xlsx` read/write (formulas, Office Theme & indexed colors, styles, borders, text rotation, merges, freeze panes, comments, hyperlinks, Defined Names, AutoFilter, Data Validation, Conditional Formatting, Structured Tables, embedded Charts & Pictures, hidden sheets/rows/cols, and password-encrypted `.xlsx`).
  - Fast `StreamWriter` export for large sheets (`>50,000` cells) and live progress reporting when opening heavy workbooks.
  - Automatic CSV delimiter & UTF-8 / Windows-1251 (CP1251) encoding detection.
- **Analytics & Office Data Tools**:
  - **Pivot Tables v2**: visual column picker, 2-level row grouping with subtotals, report filters, `% of Grand/Row/Column`, date grouping (Year/Quarter/Month), and one-click refresh.
  - **Live Charts & Sparklines**: draggable/resizable Column, Line, Pie, and Scatter SVG charts + in-cell mini sparklines.
  - **Conditional Formatting**: 3-Color Scales, Data Bars, Icon Sets (`↑/→/↓`), Duplicates, and custom formula rules with a Rules Manager.
  - **Data & ETL**: multi-column AutoFilter (AND), multi-level sorting, Data Validation dropdowns, Goal Seek, Remove Duplicates, Text-to-Columns, Unpivot, Sheet JOIN (`INNER`/`LEFT`), Sheet Diff, in-memory SQL Console, and undoable Macro Sandbox.
- **For accountants**: 1C bank statements (`1CClientBankExchange`), EDO XML (UPD, invoices, acts), «1C report → table» (finds the header and totals, numbers from text), reconciliation report, templates with live formulas, «print like 1C».
- **For analysts**: import JSON / JSON Lines / XML and from a URL or a Google Sheets link, one-click column profile, fix numbers and dates stored as text, split by regular expression, descriptive statistics and linear regression (Analysis ToolPak), Solver, Forecast Sheet, What-If tables and scenarios.
- **Comfort**: command palette (`Ctrl/Cmd+Shift+P`), find & replace across the workbook with regex, rich paste from Excel and Google Sheets, file version history with diff, pinned recent files, status bar aggregates, first-run tour, in-app update check.
- **Excel-Style Desktop UX**:
  - Fluent Excel Ribbon (`File` Backstage, `Home`, `Insert`, `Formulas`, `Data`, `Review`, `View`), 10×6 Theme Color Palette, Borders menu, Format Cells (`Cmd/Ctrl+1`), Drag & Drop range moving, Fill Handle, live formula argument highlighting, Sheet Protection, Outline Row/Column Groups (`+/-`), Light/Dark themes, and automatic crash-recovery snapshots.

## Architecture

```text
cmd/opengrid/           Desktop entrypoint (Wails v2, Linux & macOS native options)
internal/core/          Pure-Go spreadsheet engine (zero OS/UI dependencies)
  ├── coord/            A1/range/absolute coordinates (1M x 16K)
  ├── value/            Tagged cell values, errors, localized parser
  ├── style/            Deduplicated immutable styles (fonts, borders, rotation, indent)
  ├── storage/          64x64 chunked SparseGrid + StringPool
  ├── workbook/         Workbook, Sheet, Named Ranges, Tables, Charts, Images
  ├── command/          Bounded Undo/Redo history & structural edit commands
  ├── formula/          Lexer, Parser (+Fuzz), AST rewriter, 200+ Funcs, Eval, Parallel DAG
  ├── numfmt/           4-section Excel number/currency/date/duration formatter
  ├── query/            Multi-level sort, AutoFilter, Find/Replace
  ├── analysis/         Pivot v2, CF, Validation, Charts, SQL, ETL, Macros, Goal Seek
  └── io/               .xlsx (excelize), .csv/.tsv (UTF-8/CP1251), Clipboard, Print HTML
internal/platform/      OS isolation layer (Linux XDG/Wayland/X11, macOS Cocoa)
internal/app/           Thread-safe Wails bindings, DTOs, and crash-recovery autosave
frontend/src/           Zero-framework TypeScript + HTML5 Canvas grid & Excel Ribbon UI
packaging/              Linux (.desktop, MIME, nfpm .deb) & macOS (.app Info.plist + build script)
```

## Install

Ready-made builds: Go, Node.js and other build tools are **not** needed.

**macOS, Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.sh | bash
```

Options go after `bash -s --`, for example `... | bash -s -- --system --deps`:
`--version 0.2.0` (a specific release), `--system` (Linux: for all users, into `/opt`), `--deps` (Linux: install GTK 3 and WebKitGTK 4.1).

- Update: `opengrid-update` (`--check` only tells whether there is a new version). The app also checks it: File → «Проверить обновления».
- Uninstall: `opengrid-uninstall` (settings and version history are kept; `--purge` removes them too).
- Linux needs the system libraries `libgtk-3-0` and `libwebkit2gtk-4.1-0`; `.deb` and `.rpm` packages are on the releases page as well.

**Windows 10/11** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.ps1 | iex
```

Run it again to update. Uninstall: Settings → Apps → OpenGrid.

Every download is checked against `SHA256SUMS` from the release. The macOS build is ad-hoc signed (not notarized), so the installer clears the quarantine flag of `OpenGrid.app` only.

### Manual download

| System | File | |
|---|---|---|
| macOS 12+ (Apple Silicon and Intel) | `opengrid_<version>_macos_universal.dmg` / `.zip` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |
| Linux x86_64 | `opengrid_<version>_linux_amd64.tar.gz`, `.deb`, `.rpm` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |
| Linux ARM64 | `opengrid_<version>_linux_arm64.tar.gz`, `.deb`, `.rpm` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |
| Windows 10/11 x64 | `opengrid_<version>_windows_amd64.zip` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |

Check a file against `SHA256SUMS` from the same release: `shasum -a 256 -c SHA256SUMS --ignore-missing`.

### Making a release

Push a tag: `git tag v0.2.0 && git push origin v0.2.0`. The `Release` workflow builds a universal macOS app (`.zip`, `.dmg`), Linux `amd64`/`arm64` (`.tar.gz`, `.deb`, `.rpm`) and Windows (`.zip`), writes `SHA256SUMS` and publishes the GitHub release. Locally: `make release VERSION=0.2.0` builds the archives for the current OS into `dist/`.

## Building & Running

### Prerequisites
- **Go** `1.26+`
- **Node.js** `20+` & `npm`
- **Ubuntu / Debian Linux**: `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` (`sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`)
- **macOS**: Xcode Command Line Tools (`xcode-select --install`)

### macOS
```bash
# Build & ad-hoc sign build/bin/OpenGrid.app
make build-mac

# Run directly
open build/bin/OpenGrid.app

# Or install into /Applications
make install-mac
```

### Ubuntu / Linux
```bash
# Install Wails v2 CLI (once)
go install github.com/wailsapp/wails/v2/cmd/wails@latest

# Development mode (hot reload)
make dev

# Production binary
make build
```

### Tests & Linters
```bash
make test
make lint
```

## Project stats

<p align="center">
  <img src="https://img.shields.io/github/downloads/mrevds/opengrid/total?style=for-the-badge&label=downloads&color=f59e0b" alt="Total downloads" />
  <img src="https://img.shields.io/github/release-date/mrevds/opengrid?style=for-the-badge&label=last%20release&color=f97316" alt="Last release date" />
  <img src="https://img.shields.io/github/commit-activity/m/mrevds/opengrid?style=for-the-badge&label=commits%2Fmonth&color=64748b" alt="Commit activity" />
  <img src="https://img.shields.io/github/repo-size/mrevds/opengrid?style=for-the-badge&label=repo%20size&color=18223d" alt="Repository size" />
</p>
<p align="center">
  <img src="https://img.shields.io/github/issues/mrevds/opengrid?color=dc2626" alt="Open issues" />
  <img src="https://img.shields.io/github/issues-closed/mrevds/opengrid?color=16a34a" alt="Closed issues" />
  <img src="https://img.shields.io/github/forks/mrevds/opengrid?color=64748b" alt="Forks" />
  <img src="https://img.shields.io/github/contributors/mrevds/opengrid?color=64748b" alt="Contributors" />
</p>

[![Star history](https://api.star-history.com/svg?repos=mrevds/opengrid&type=Date)](https://star-history.com/#mrevds/opengrid&Date)

## License

MIT — see [LICENSE](LICENSE).
