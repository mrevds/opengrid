# Excel parity harness

Compares OpenGrid's formula results with a real Excel, cell by cell.

1. `go run ./tools/parity/gen tools/parity/formulas.txt out/parity.xlsx out/og.json`
   writes one formula per row (every 8th row, column A; data in H:L) and OpenGrid's own results.
2. Copy `out/parity.xlsx` into Excel's sandbox (`~/Library/Containers/com.microsoft.Excel/Data/`) and run
   `osascript tools/parity/excel_dump.scpt <that file> out/excel_vals.tsv` (closes only its own workbook).
3. Put `og.json` and `excel_vals.tsv` next to `cmp.py` and run `python3 cmp.py`.

Caveats: Excel formats results with the Mac's regional settings (decimal comma, currency, `TEXT()` separators),
so `TEXT`/`DOLLAR`/`VALUE` differences are noise unless Excel is set to an English (US) region. A perpetual-license
Excel (2016/2019) answers `#NAME?` for functions it does not have (dynamic arrays, `XLOOKUP`, `LET`…).
