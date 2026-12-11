<p align="center">
  <img src="packaging/linux/icons/opengrid.svg" width="92" height="92" alt="OpenGrid Logo" />
</p>

<h1 align="center">OpenGrid</h1>

<p align="center">
  <strong>Fast, clean, open-source desktop spreadsheet editor</strong><br/>
  Built with Go, Wails v2, and TypeScript + HTML5 Canvas (zero heavy JS frameworks)
</p>

---

Designed with a familiar Microsoft Excel Ribbon interface, native `.xlsx` compatibility, and a pure-Go calculation engine capable of handling `1,048,576 × 16,384` sparse grids at 60 FPS.

## Key Features

- **High-Performance Sparse Grid**: `64×64` bitmask-indexed chunk storage + interned string pool + HiDPI Canvas virtualized rendering (~43 kB gzipped frontend bundle, ~16 MB native macOS app).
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

## License

MIT — see [LICENSE](LICENSE).
