package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/csvio"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ChooseCSVFile opens a native OS file picker filtered to CSV/TSV/TXT files and returns the chosen path.
func (a *App) ChooseCSVFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("app: desktop runtime not initialized")
	}
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Выберите CSV-файл для импорта",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "CSV / TSV / Текст (*.csv, *.tsv, *.txt)", Pattern: "*.csv;*.tsv;*.txt"},
			{DisplayName: "Все файлы (*.*)", Pattern: "*.*"},
		},
	})
}

// PreviewCSVFile decodes and previews the first 25 rows of opts.Path without mutating the workbook.
func (a *App) PreviewCSVFile(opts dto.CSVWizardOptions) (dto.CSVPreviewResponse, error) {
	path := strings.TrimSpace(opts.Path)
	if path == "" {
		return dto.CSVPreviewResponse{}, fmt.Errorf("выберите CSV-файл")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return dto.CSVPreviewResponse{}, fmt.Errorf("не удалось прочитать файл: %w", err)
	}
	wOpts, err := parseCSVWizardOptions(opts, path)
	if err != nil {
		return dto.CSVPreviewResponse{}, err
	}
	prev, err := csvio.Preview(data, wOpts, 25)
	if err != nil {
		return dto.CSVPreviewResponse{}, err
	}
	suggested := make([]string, len(prev.SuggestedTypes))
	for i, ct := range prev.SuggestedTypes {
		suggested[i] = string(ct)
	}
	return dto.CSVPreviewResponse{
		Path:              path,
		FileName:          filepath.Base(path),
		DetectedEncoding:  string(prev.DetectedEncoding),
		DetectedDelimiter: string(prev.DetectedDelimiter),
		TotalRows:         prev.TotalRows,
		NumCols:           prev.NumCols,
		SuggestedTypes:    suggested,
		Rows:              prev.DisplayRows,
		RawRows:           prev.RawRows,
	}, nil
}

// ImportCSVWithOptions imports opts.Path into either a new worksheet or starting at (StartRow, StartCol)
// on sheetID, applying encoding, delimiter, skipRows, and per-column types as a single Undo step.
func (a *App) ImportCSVWithOptions(sheetID string, opts dto.CSVWizardOptions) (dto.CSVImportResponse, error) {
	path := strings.TrimSpace(opts.Path)
	if path == "" {
		return dto.CSVImportResponse{}, fmt.Errorf("выберите CSV-файл")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return dto.CSVImportResponse{}, fmt.Errorf("не удалось прочитать файл: %w", err)
	}
	wOpts, err := parseCSVWizardOptions(opts, path)
	if err != nil {
		return dto.CSVImportResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	dest := strings.TrimSpace(opts.Destination)
	if dest == "" || dest == "newSheet" {
		baseName := sanitizeCSVSheetName(opts.SheetName)
		if baseName == "" {
			baseName = sanitizeCSVSheetName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
		}
		if baseName == "" {
			baseName = "Импорт CSV"
		}
		sheetName := a.uniqueSheetNameLocked(baseName)
		var rowsWritten, colsWritten int
		cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
			LabelText:      "Импорт CSV",
			SheetName:      sheetName,
			RecalcOnChange: true,
			Populate: func(sh *workbook.Sheet) error {
				r, c, popErr := csvio.PopulateSheet(a.wb, sh, 0, 0, data, wOpts)
				if popErr != nil {
					return popErr
				}
				rowsWritten, colsWritten = r, c
				autoFitImportedColumns(a.wb, sh, 0, 0, r, c)
				return nil
			},
		})
		if err != nil {
			return dto.CSVImportResponse{}, err
		}
		return dto.CSVImportResponse{
			Mutation:     a.mutationRespLocked(cs.SheetID, true),
			RowsImported: rowsWritten,
			ColsImported: colsWritten,
			SheetName:    sheetName,
		}, nil
	}

	if dest != "activeCell" {
		return dto.CSVImportResponse{}, fmt.Errorf("неизвестное назначение импорта %q", dest)
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.CSVImportResponse{}, err
	}
	cells, rows, cols, err := csvio.ParseAll(data, wOpts)
	if err != nil {
		return dto.CSVImportResponse{}, err
	}
	startRow := max(int32(0), opts.StartRow)
	startCol := max(int32(0), opts.StartCol)
	endRow := startRow + int32(rows) - 1
	endCol := startCol + int32(cols) - 1
	if endRow >= coord.MaxRows || endCol >= coord.MaxCols {
		return dto.CSVImportResponse{}, fmt.Errorf("импортируемая таблица (%d×%d) не помещается на лист", rows, cols)
	}
	if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{
		Start: coord.CellRef{Row: startRow, Col: startCol},
		End:   coord.CellRef{Row: endRow, Col: endCol},
	}); err != nil {
		return dto.CSVImportResponse{}, err
	}

	baseSt := a.wb.Styles.Get(style.DefaultStyleID)
	styleCache := make(map[string]uint32)
	getStyleID := func(numFmt string, bold bool) uint32 {
		if numFmt == "" && !bold {
			return style.DefaultStyleID
		}
		key := numFmt
		if bold {
			key = "B|" + key
		}
		if id, ok := styleCache[key]; ok {
			return id
		}
		st := baseSt
		st.NumFmt = numFmt
		if bold {
			st.Font.Bold = true
		}
		id := a.wb.Styles.Intern(st)
		styleCache[key] = id
		return id
	}

	cmds := make([]command.Command, 0, len(cells)*2)
	for _, dc := range cells {
		ref := coord.CellRef{Row: startRow + dc.Row, Col: startCol + dc.Col}
		var raw string
		switch {
		case dc.IsFormula:
			raw = dc.FormulaRaw
		case dc.Value.Kind == value.KindString:
			raw = "'" + dc.Value.Str
		default:
			raw = valueRaw(dc.Value)
		}
		cmds = append(cmds, &command.SetCellInputCommand{
			SheetID: sheetID,
			Ref:     ref,
			Raw:     raw,
		})
		if stID := getStyleID(dc.NumFmt, dc.Bold); stID != style.DefaultStyleID {
			cmds = append(cmds, &command.SetCellStyleIDCommand{
				SheetID: sheetID,
				Ref:     ref,
				StyleID: stID,
			})
		}
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Импорт CSV",
		Commands: cmds,
	}); err != nil {
		return dto.CSVImportResponse{}, err
	}
	return dto.CSVImportResponse{
		Mutation:     a.mutationRespLocked(sheetID, true),
		RowsImported: rows,
		ColsImported: cols,
		SheetName:    sh.Name,
	}, nil
}

func parseCSVWizardOptions(opts dto.CSVWizardOptions, path string) (csvio.WizardOptions, error) {
	enc := csvio.Encoding(strings.ToLower(strings.TrimSpace(opts.Encoding)))
	if enc == "" {
		enc = csvio.EncodingAuto
	}
	var delim rune
	switch opts.Delimiter {
	case "", "auto":
		if strings.EqualFold(filepath.Ext(path), ".tsv") {
			delim = '\t'
		}
	case "tab", "\\t", "\t":
		delim = '\t'
	default:
		r, size := utf8.DecodeRuneInString(opts.Delimiter)
		if r == utf8.RuneError || size != len(opts.Delimiter) {
			return csvio.WizardOptions{}, fmt.Errorf("разделитель должен быть одним символом")
		}
		delim = r
	}

	var decSep rune
	switch strings.TrimSpace(opts.DecimalSep) {
	case "", "auto":
		decSep = 0
	case ",":
		decSep = ','
	case ".":
		decSep = '.'
	default:
		return csvio.WizardOptions{}, fmt.Errorf("некорректный десятичный разделитель %q", opts.DecimalSep)
	}

	colTypes := make([]csvio.ColumnType, len(opts.ColumnTypes))
	for i, t := range opts.ColumnTypes {
		ct := csvio.ColumnType(strings.ToLower(strings.TrimSpace(t)))
		if ct == "" {
			ct = csvio.ColAuto
		}
		switch ct {
		case csvio.ColAuto, csvio.ColText, csvio.ColNumber, csvio.ColDate, csvio.ColSkip:
			colTypes[i] = ct
		default:
			return csvio.WizardOptions{}, fmt.Errorf("неизвестный тип столбца %q", t)
		}
	}

	return csvio.WizardOptions{
		Encoding:    enc,
		Delimiter:   delim,
		SkipRows:    opts.SkipRows,
		DecimalSep:  decSep,
		HasHeader:   opts.HasHeader,
		ColumnTypes: colTypes,
	}, nil
}

func sanitizeCSVSheetName(raw string) string {
	clean := strings.TrimSpace(raw)
	for _, bad := range []string{"\\", "/", "?", "*", "[", "]", ":"} {
		clean = strings.ReplaceAll(clean, bad, "_")
	}
	runes := []rune(clean)
	if len(runes) > 28 {
		clean = string(runes[:28])
	}
	return strings.TrimSpace(clean)
}

func autoFitImportedColumns(wb *workbook.Workbook, sh *workbook.Sheet, startRow, startCol int32, rows, cols int) {
	sampleRows := min(rows, 50)
	for c := range cols {
		maxLen := 8
		for r := range sampleRows {
			ref := coord.CellRef{Row: startRow + int32(r), Col: startCol + int32(c)}
			rec := sh.Grid.GetRecord(ref)
			v := sh.Grid.RecordToValue(rec)
			if v.Kind == value.KindEmpty {
				continue
			}
			n := utf8.RuneCountInString(v.DisplayString())
			if n > maxLen {
				maxLen = n
			}
		}
		w := float64(maxLen)*8.0 + 20.0
		if w < 90 {
			w = 90
		} else if w > 260 {
			w = 260
		}
		sh.SetColWidth(startCol+int32(c), w)
	}
	_ = wb
}
