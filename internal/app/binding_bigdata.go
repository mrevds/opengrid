package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/bigdata"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// OpenBigDataDialog opens a file picker for CSV/Parquet files and loads the dataset
// into a dedicated read-only BigData sheet named "BigData_N".
func (a *App) OpenBigDataDialog() (dto.BigDataSheetInfo, error) {
	if a.ctx == nil {
		return dto.BigDataSheetInfo{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Open BigData Sheet (CSV / Parquet)",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "BigData Files (*.csv;*.parquet)", Pattern: "*.csv;*.parquet"},
			{DisplayName: "CSV Files (*.csv)", Pattern: "*.csv"},
			{DisplayName: "Apache Parquet (*.parquet)", Pattern: "*.parquet"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	if path == "" {
		return dto.BigDataSheetInfo{}, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return dto.BigDataSheetInfo{}, fmt.Errorf("app: open %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	var tbl *workbook.BigDataTable
	if strings.EqualFold(filepath.Ext(path), ".parquet") {
		st, statErr := f.Stat()
		if statErr != nil {
			return dto.BigDataSheetInfo{}, fmt.Errorf("app: stat %q: %w", path, statErr)
		}
		tbl, err = bigdata.LoadParquet(f, st.Size(), path)
	} else {
		tbl, err = bigdata.LoadCSV(f, path)
	}
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	return a.createBigDataSheet("", tbl)
}

// OpenBigDataCSV streams csvText into a new read-only BigData sheet (undoable).
func (a *App) OpenBigDataCSV(name, csvText string) (dto.BigDataSheetInfo, error) {
	tbl, err := bigdata.LoadCSV(strings.NewReader(csvText), name)
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	return a.createBigDataSheet(name, tbl)
}

// OpenBigDataParquetBytes decodes a base64-encoded Parquet payload into a new read-only BigData sheet (undoable).
func (a *App) OpenBigDataParquetBytes(name, dataB64 string) (dto.BigDataSheetInfo, error) {
	trimmed := strings.TrimSpace(dataB64)
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.IndexByte(trimmed, ','); comma >= 0 {
			trimmed = trimmed[comma+1:]
		}
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return dto.BigDataSheetInfo{}, fmt.Errorf("invalid base64 parquet data: %w", err)
	}
	tbl, err := bigdata.LoadParquet(bytes.NewReader(raw), int64(len(raw)), name)
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	return a.createBigDataSheet(name, tbl)
}

func (a *App) createBigDataSheet(name string, tbl *workbook.BigDataTable) (dto.BigDataSheetInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.BigDataSheetInfo{}, err
	}

	base := ""
	if clean := strings.TrimSpace(name); clean != "" {
		ext := filepath.Ext(clean)
		if strings.EqualFold(ext, ".csv") || strings.EqualFold(ext, ".parquet") {
			clean = strings.TrimSuffix(clean, ext)
		}
		base = sanitizeCSVSheetName(clean)
	}
	if base == "" {
		base = fmt.Sprintf("BigData_%d", len(a.wb.Sheets)+1)
	}
	sheetName := a.uniqueSheetNameLocked(base)

	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Open BigData Sheet",
		SheetName: sheetName,
		Populate: func(sh *workbook.Sheet) error {
			sh.BigData = tbl
			sh.Protected = true
			return nil
		},
	})
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	sh, err := a.wb.SheetByID(cs.SheetID)
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	return bigDataInfoFromSheet(sh), nil
}

// GetBigDataInfo returns metadata and active filter dimensions for a BigData sheet.
func (a *App) GetBigDataInfo(sheetID string) dto.BigDataSheetInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh := a.resolveSheetReadLocked(sheetID)
	return bigDataInfoFromSheet(sh)
}

// FilterBigDataSheet applies a columnar filter to a BigData sheet and invalidates its revision.
func (a *App) FilterBigDataSheet(sheetID string, colIdx int, op, val string) (dto.BigDataSheetInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.resolveBigDataSheetLocked(sheetID)
	if err != nil {
		return dto.BigDataSheetInfo{}, err
	}
	bigdata.Filter(sh.BigData, colIdx, op, val)
	sh.Touch()
	return bigDataInfoFromSheet(sh), nil
}

// PivotBigDataSheet aggregates a BigData sheet and materializes the summary onto a new standard sheet (undoable).
func (a *App) PivotBigDataSheet(sheetID string, groupCol, valCol int, agg string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.resolveBigDataSheetLocked(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	headers, rows, err := bigdata.Pivot(sh.BigData, groupCol, valCol, agg)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	pivotBase := sanitizeCSVSheetName(sh.Name)
	if runes := []rune(pivotBase); len(runes) > 22 {
		pivotBase = string(runes[:22])
	}
	if pivotBase == "" {
		pivotBase = "BigData"
	}
	pivotName := a.uniqueSheetNameLocked(pivotBase + "_Pivot")

	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Pivot BigData Sheet",
		SheetName: pivotName,
		Populate: func(dst *workbook.Sheet) error {
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#E2E8F0"})
			for c, h := range headers {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				dst.Grid.SetValue(ref, value.String(h))
				setCellStyle(dst, ref, hdrStyle)
			}
			maxDataRows := min(len(rows), int(coord.MaxRows)-1)
			for r := range maxDataRows {
				for c, v := range rows[r] {
					if v.IsEmpty() {
						continue
					}
					dst.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
				}
			}
			autoFitImportedColumns(a.wb, dst, 0, 0, maxDataRows+1, len(headers))
			dst.Freeze = workbook.FreezePanes{Rows: 1}
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

func (a *App) resolveSheetReadLocked(sheetID string) *workbook.Sheet {
	if sheetID == "" {
		return a.wb.ActiveSheet()
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil
	}
	return sh
}

func (a *App) resolveBigDataSheetLocked(sheetID string) (*workbook.Sheet, error) {
	var (
		sh  *workbook.Sheet
		err error
	)
	if sheetID == "" {
		sh = a.wb.ActiveSheet()
		if sh == nil {
			return nil, fmt.Errorf("app: no active sheet")
		}
	} else {
		sh, err = a.wb.SheetByID(sheetID)
		if err != nil {
			return nil, err
		}
	}
	if sh.BigData == nil {
		return nil, fmt.Errorf("sheet %q is not a big-data sheet", sh.Name)
	}
	return sh, nil
}

func bigDataInfoFromSheet(sh *workbook.Sheet) dto.BigDataSheetInfo {
	if sh == nil {
		return dto.BigDataSheetInfo{}
	}
	if sh.BigData == nil {
		return dto.BigDataSheetInfo{
			SheetID:   sh.ID,
			IsBigData: false,
		}
	}
	headers := make([]string, len(sh.BigData.Columns))
	for i, col := range sh.BigData.Columns {
		headers[i] = col.Name
	}
	return dto.BigDataSheetInfo{
		SheetID:     sh.ID,
		IsBigData:   true,
		SourcePath:  sh.BigData.SourcePath,
		Format:      sh.BigData.Format,
		RowCount:    sh.BigData.RowCount,
		VisibleRows: sh.BigData.VisibleRowCount(),
		ColCount:    len(sh.BigData.Columns),
		Headers:     headers,
	}
}
