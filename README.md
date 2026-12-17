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

Designed with a familiar spreadsheet Ribbon interface, native `.xlsx` compatibility, and a pure-Go calculation engine capable of handling `1,048,576 × 16,384` sparse grids at 60 FPS (plus 10M+ row columnar Big-Data sheets).

## Key Features

- **High-Performance Sparse Grid & Fast Open**:
  - `64×64` bitmask-indexed chunk storage + interned string pool + HiDPI Canvas virtualized rendering (~140 kB gzipped frontend bundle, ~16 MB native macOS app).
  - Streaming zip + byte-level `.xlsx` reader with lazy `RecalcOnOpen` opens a 50 MB workbook in under 2 seconds.
- **Spreadsheet Formula Engine**:
  - **200+ built-in functions** (`XLOOKUP`, `VLOOKUP`, `INDEX/MATCH`, `SUMIFS`, `FILTER`, `SORT`, `UNIQUE`, `LET`, `LAMBDA`, `MAP`, `REDUCE`, `SCAN`, `VSTACK`, `HSTACK`, `TAKE`, `DROP`, `TOCOL`, `CHOOSECOLS`, `REGEXTEST/EXTRACT/REPLACE`, financial `PMT/NPV/IRR/XIRR`, `ODDFPRICE/ODDFYIELD/ODDLPRICE/ODDLYIELD`, `ALLOCATE`, etc.).
  - Dynamic array spilling without `#SPILL!` (`cm="1"` + `xl/metadata.xml` `XLDAPR` `.xlsx` roundtrip), Structured Table references (`Table1[@Price]*Table1[@Qty]`, `SUM(Table1[Amount])`), 3D cross-sheet references (`Jan:Dec!B5`), **R1C1 reference style**, plain-language error explanations (`#N/A`, `#VALUE!`, `#REF!`, `#DIV/0!`, `#NAME?`, `#SPILL!`), formula autocorrect prompts, and automatic formula rewriting on row/column inserts, deletes, and sheet renames.
  - Level-parallel topological DAG recalculation, cycle detection (`#CYCLE!`), and optional **Iterative Calculation** mode for circular financial models.
- **Native `.xlsx`, `.xlsm`, `.xls`, `.ods`, `.csv`, `.tsv`, `.parquet`, and Print/PDF**:
  - Atomic `.xlsx` read/write (formulas, Document Themes & indexed colors, exact Accounting format alignment and zero-dash padding, cell styles gallery & custom `<cellStyles>`, threaded comments + legacy notes, borders, text rotation, merges, freeze panes, hyperlinks, Defined Names, AutoFilter, Data Validation, Conditional Formatting with Top/Bottom N & rule priority, Structured Tables, embedded Charts & Pictures, hidden sheets/rows/cols, pass-through preservation of VBA/customXml, and password-encrypted `.xlsx`).
  - Fast `StreamWriter` / `BulkWriter` for large sheets (`>50,000` cells) and live progress reporting when opening heavy workbooks.
  - Automatic CSV delimiter & UTF-8 / Windows-1251 / CP866 encoding detection.
- **Analyst & BI Suite**:
  - **Pivot Tables v3 + OOXML Roundtrip**: multiple value fields, multi-level rows & columns, calculated fields, value sorting, double-click drill-down sheets, slicers, timelines, and `pivotTableDefinition`/`pivotCacheDefinition` roundtrip.
  - **SQLite SQL Console**: pure-Go in-memory `modernc.org/sqlite` supporting `JOIN`, `WITH` CTEs, subqueries, `OR`/`IN`/`LIKE`/`BETWEEN`/`IS NULL`, `HAVING`, multi-key `ORDER BY`, strict unknown-column errors, and Big-Data sheets.
  - **Step-Based Power Query & Database Connections**: recorded transformation pipelines (`source → filter → join → group → column types / unpivot / computed_col / dedup / sort`) saved in `customXml`, live connections to **PostgreSQL, MySQL, SQLite, ClickHouse, and MSSQL** (passwords kept in session memory only) with one-click Refresh.
  - **Parquet & 10M+ Row Big-Data Sheets**: direct **Parquet** import (`Data → From Parquet`) and read-only `BigDataTable` columnar sheets for 10M+ row CSV/Parquet files beyond the 1,048,576-row limit with virtualized viewport streaming, filtering, pivots, and SQL.
  - **Dashboards & KPI Cards**: dedicated canvas dashboard sheets (`IsDashboard`) with pinned charts, KPI cards (value, delta vs. previous period, sparkline), 1-page print layout, and `.xlsx` roundtrip.
  - **Equations, SmartArt, Screenshots & Embedded Objects**: LaTeX-to-`m:oMath` Equation editor & `.xlsx` roundtrip, 9-layout SmartArt gallery with `xl/diagrams/*` export and read-only cache fallback, region/window Screenshot capture (`Insert → Screenshot`), and embedded file objects (`xl/embeddings/*`) with OS open & edit sync.
  - **Charts, Analysis & ETL**: combo/waterfall/Pareto/histogram/box-whisker/bar/line/pie/scatter charts, sparklines, JSON/JSONL/XML & URL/Google Sheets import, column profiling, Solver (simplex & Nelder-Mead), Forecast Sheet (`FORECAST.ETS`), What-If Data Tables & Scenario Manager (with Scenario PivotTable reports), Analysis ToolPak, fuzzy deduplication & fuzzy JOIN.
- **Automation & Extensibility**:
  - **Starlark Sandboxed Macros & Macro Recorder**: `go.starlark.net` sandbox (200k step & 5 s limits, 1 run = 1 undo step) plus interactive recording of cell edits, clears, style patches, and new sheets into runnable Starlark scripts.
  - **Headless CLI (`opengrid-cli`) & Public Go SDK (`pkg/opengrid`)**: scriptable conversions, recalculations, and SQL queries with zero GUI dependencies, plus an embeddable pure-Go library.
  - **Opt-In Local Python (`PY()`)**: disabled by default; executes isolated local `python3 -I -S` formulas when explicitly enabled in Settings.
- **Accounting & 1C Interoperability**:
  - `1CClientBankExchange` bank statement import, 1C report → normalized table (multi-level headers, totals removal, number/date parsing), two-table reconciliation, and page subtotals / "Page N of M" printing.
- **Desktop Spreadsheet UX & Multi-Workbook Productivity**:
  - Single-window **multi-workbook tabs** with isolated per-tab undo and engine state, **Excel-like mode** & JSON/XML settings/shortcut import (`F4` repeat/ref toggle), and AutoFill series (months, weekdays, quarters, step by working days).
  - Tab-based Ribbon (`File` Backstage, `Home`, `Insert`, `Page Layout`, `Formulas`, `Data`, `Review`, `View`), 10×6 Theme Color Palette, Live Cell Styles Gallery, Command Palette (`Ctrl/Cmd+Shift+P`), regex Find & Replace, rich HTML clipboard paste from desktop spreadsheets and Google Sheets, file version history with cell diff, crash recovery snapshots, opt-in crash & "Report File Issue" diagnostics (with path redaction and zero workbook data), Light/Dark themes, and in-app update check.

## Architecture

```text
cmd/opengrid/           Desktop entrypoint (Wails v2, Linux, macOS, and Windows)
cmd/opengrid-cli/       Headless CLI (`convert`, `calc`, `sql`; zero GUI dependencies)
pkg/opengrid/           Public Go SDK wrapping the pure-Go spreadsheet engine
internal/core/          Pure-Go spreadsheet engine (zero OS/UI dependencies)
  ├── coord/            A1/R1C1/range/absolute coordinates (1M x 16K)
  ├── value/            Tagged cell values, errors, localized parser
  ├── style/            Deduplicated immutable styles (fonts, borders, rotation, indent)
  ├── storage/          64x64 chunked SparseGrid + BulkWriter + StringPool
  ├── workbook/         Workbook, Sheet, Named Ranges, Tables, Charts, Images, Dashboards
  ├── command/          Bounded Undo/Redo history & structural edit commands
  ├── formula/          Lexer, Parser (+Fuzz), AST rewriter, 200+ Funcs, Eval, Parallel DAG
  ├── numfmt/           4-section number/currency/accounting/date/duration formatter
  ├── query/            Multi-level sort, AutoFilter, Advanced Filter, Find/Replace
  ├── solver/           Simplex & Nelder-Mead optimization solver
  ├── bigdata/          10M+ row columnar CSV/Parquet sheet engine
  ├── analysis/         Pivot v3, CF, Validation, Charts, SQLite SQL, Power Query, ETL, Starlark Macros, Goal Seek
  └── io/               .xlsx (fast streaming reader & OOXML roundtrip), .xls, .ods, .csv/.tsv, Parquet, DBs, Clipboard, Print HTML/PDF
internal/platform/      OS isolation layer (Linux XDG/Wayland/X11, macOS Cocoa, Windows)
internal/app/           Thread-safe Wails bindings, multi-tab state, DTOs, diagnostics, and crash-recovery autosave
frontend/src/           Zero-framework TypeScript + HTML5 Canvas grid & Spreadsheet Ribbon UI
packaging/              macOS (.app/.dmg), Linux (.deb/.rpm/.tar.gz/Flatpak), Windows (.zip/.msi WiX)
site/                   Static compatibility matrix & comparison landing page
```

## Install

Ready-made builds: Go, Node.js and other build tools are **not** needed.

**macOS, Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.sh | bash
```

Options go after `bash -s --`, for example `... | bash -s -- --system --deps`:
`--version 0.2.0` (a specific release), `--system` (Linux: for all users, into `/opt`), `--deps` (Linux: install GTK 3 and WebKitGTK 4.1).

- Update: `opengrid-update` (`--check` only tells whether there is a new version). The app also checks it: File → Check for Updates.
- Uninstall: `opengrid-uninstall` (settings and version history are kept; `--purge` removes them too).
- Linux needs the system libraries `libgtk-3-0` and `libwebkit2gtk-4.1-0`; `.deb`, `.rpm`, `.tar.gz`, and Flatpak (`.flatpak`) packages are on the releases page as well.

**Windows 10/11** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.ps1 | iex
```

Run it again to update, or download the `.msi` (WiX) installer / `.zip` archive from the releases page. Uninstall: Settings → Apps → OpenGrid.

Every download is checked against `SHA256SUMS` from the release. When Apple signing credentials are configured in CI, macOS builds are Developer ID signed and notarized; otherwise the build is ad-hoc signed and the installer clears the quarantine flag on `OpenGrid.app` only.

### Manual download

| System | File | |
|---|---|---|
| macOS 12+ (Apple Silicon and Intel) | `opengrid_<version>_macos_universal.dmg`, `.zip` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |
| Linux x86_64 | `opengrid_<version>_linux_amd64.tar.gz`, `.deb`, `.rpm`, `.flatpak` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |
| Linux ARM64 | `opengrid_<version>_linux_arm64.tar.gz`, `.deb`, `.rpm` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |
| Windows 10/11 x64 | `opengrid_<version>_windows_amd64.zip`, `.msi` | [latest release](https://github.com/mrevds/opengrid/releases/latest) |

Check a file against `SHA256SUMS` from the same release: `shasum -a 256 -c SHA256SUMS --ignore-missing`.

### Making a release

Push a tag: `git tag v0.2.0 && git push origin v0.2.0`. The `Release` workflow builds a universal macOS app (`.zip`, `.dmg`, with optional Developer ID signing & notarization), Linux `amd64`/`arm64` (`.tar.gz`, `.deb`, `.rpm`, plus `amd64` `.flatpak`), and Windows `amd64` (`.zip`, WiX `.msi`), writes `SHA256SUMS`, and publishes the GitHub release. Locally: `make release VERSION=0.2.0` builds the archives for the current OS into `dist/`.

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

For Ubuntu 22.04/24.04 LTS desktop QA verification (Wayland/X11, fractional scaling, clipboard interoperability, `.deb`/`.flatpak` install, and Nautilus `.xlsx` file association), see [`packaging/linux/UBUNTU_QA_CHECKLIST.md`](packaging/linux/UBUNTU_QA_CHECKLIST.md).

### Tests & Linters
```bash
make test
make lint
```

## CLI Mode

Run headless spreadsheet conversions, formula recalculations, and SQL queries from scripts or CI pipelines with `opengrid-cli`:

```bash
go build -o opengrid-cli ./cmd/opengrid-cli

# Convert between .xlsx, .csv, .ods, and .parquet
opengrid-cli convert input.csv output.xlsx

# Recalculate all formulas and save the result
opengrid-cli calc model.xlsx --out calculated.xlsx

# Query workbook sheets with SQL
opengrid-cli sql sales.xlsx "SELECT Region, SUM(Amount) AS Total FROM Sheet1 GROUP BY Region"
```

## Go Library

Embed OpenGrid's pure-Go spreadsheet engine directly in your Go applications via `pkg/opengrid`:

```bash
go get opengrid/pkg/opengrid
```

```go
package main

import (
	"fmt"
	"log"

	"opengrid/pkg/opengrid"
)

func main() {
	wb := opengrid.New()
	sh := wb.ActiveSheet()
	_ = sh.Set("A1", "10")
	_ = sh.Set("A2", "20")
	_ = sh.Set("A3", "=SUM(A1:A2)")
	wb.Recalc()

	total, err := sh.Float("A3")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Total:", total)

	if err := wb.SaveXLSX("out.xlsx"); err != nil {
		log.Fatal(err)
	}
}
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
