package app

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/dataio"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ImportParquetDialog asks for an Apache Parquet file and imports it into a new worksheet.
func (a *App) ImportParquetDialog() (dto.DataImportResult, error) {
	if a.ctx == nil {
		return dto.DataImportResult{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Import Apache Parquet",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Apache Parquet (*.parquet)", Pattern: "*.parquet"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return dto.DataImportResult{Mutation: a.GetWorkbookMetaAsMutation()}, err
	}
	raw, err := readLimited(path)
	if err != nil {
		return dto.DataImportResult{}, err
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return a.importParquetRaw(base, raw, path)
}

// ImportParquetBytes decodes a base64-encoded Apache Parquet payload and imports it into a new worksheet (undoable).
func (a *App) ImportParquetBytes(name, dataB64 string) (dto.DataImportResult, error) {
	trimmed := strings.TrimSpace(dataB64)
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.IndexByte(trimmed, ','); comma >= 0 {
			trimmed = trimmed[comma+1:]
		}
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return dto.DataImportResult{}, fmt.Errorf("invalid base64 parquet data: %w", err)
	}
	return a.importParquetRaw(name, raw, "")
}

func (a *App) importParquetRaw(name string, raw []byte, sourcePath string) (dto.DataImportResult, error) {
	headers, rows, err := dataio.ParseParquet(raw)
	if err != nil {
		return dto.DataImportResult{}, err
	}
	if len(rows)+1 > int(coord.MaxRows) || len(headers) > int(coord.MaxCols) {
		return dto.DataImportResult{}, fmt.Errorf("table does not fit on the sheet")
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.DataImportResult{}, err
	}

	cleanName := strings.TrimSpace(name)
	if strings.EqualFold(filepath.Ext(cleanName), ".parquet") {
		cleanName = strings.TrimSuffix(cleanName, filepath.Ext(cleanName))
	}
	base := sanitizeCSVSheetName(cleanName)
	if base == "" {
		base = "Parquet"
	}
	sheetName := a.uniqueSheetNameLocked(base)

	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText:      "Import Parquet",
		SheetName:      sheetName,
		RecalcOnChange: true,
		Populate: func(sh *workbook.Sheet) error {
			hdrStyle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#E2E8F0"})
			for c, h := range headers {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				sh.Grid.SetValue(ref, value.String(h))
				setCellStyle(sh, ref, hdrStyle)
			}
			for r, row := range rows {
				for c, v := range row {
					if v.IsEmpty() {
						continue
					}
					sh.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
				}
			}
			autoFitImportedColumns(a.wb, sh, 0, 0, len(rows)+1, len(headers))
			sh.Freeze = workbook.FreezePanes{Rows: 1}
			if len(headers) > 0 {
				af := coord.RangeRef{End: coord.CellRef{Row: int32(len(rows)), Col: int32(len(headers) - 1)}}
				sh.AutoFilterRange = &af
			}
			return nil
		},
	})
	if err != nil {
		return dto.DataImportResult{}, err
	}
	return dto.DataImportResult{
		Mutation:  a.mutationRespLocked(cs.SheetID, true),
		SheetName: sheetName,
		Rows:      len(rows),
		Cols:      len(headers),
		Path:      sourcePath,
	}, nil
}
