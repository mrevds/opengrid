// Package opengrid provides a public pure-Go facade for creating, loading,
// editing, recalculating, querying, automating, and exporting spreadsheets.
package opengrid

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/csvio"
	"opengrid/internal/core/io/dataio"
	"opengrid/internal/core/io/odsio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Workbook represents an in-memory spreadsheet document with undo/redo history
// and a formula dependency engine.
type Workbook struct {
	wb     *workbook.Workbook
	hist   *command.History
	engine *dag.Engine
}

// Sheet represents a single worksheet within a Workbook.
type Sheet struct {
	wb *Workbook
	sh *workbook.Sheet
}

// SQLResult holds the tabular output of an in-memory SQL query executed against
// the sheets of a Workbook.
type SQLResult struct {
	Columns []string
	Rows    [][]string
}

// MacroResult summarizes the execution of a sandboxed automation macro.
type MacroResult struct {
	CommandsApplied int
	Logs            []string
}

func newWorkbook(wb *workbook.Workbook) *Workbook {
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	return &Workbook{
		wb:     wb,
		hist:   command.NewHistory(0),
		engine: eng,
	}
}

// New creates a new empty Workbook containing a single active worksheet ("Sheet1").
func New() *Workbook {
	return newWorkbook(workbook.New())
}

// Open loads a spreadsheet file from path, auto-detecting .xlsx, .xlsm, .csv,
// .tsv, .ods, and .parquet by file extension, and runs an initial recalculation.
func Open(path string) (*Workbook, error) {
	ext := strings.ToLower(filepath.Ext(path))

	var (
		loaded *workbook.Workbook
		err    error
	)
	switch ext {
	case ".xlsx", ".xlsm":
		loaded, err = xlsxio.ReadFile(path)
		if err == nil && ext == ".xlsm" {
			loaded.IsMacroEnabled = true
		}
	case ".ods":
		loaded, err = odsio.ReadFile(path)
	case ".csv", ".tsv":
		loaded, err = readCSVFile(path, ext == ".tsv")
	case ".parquet":
		loaded, err = readParquetFile(path)
	default:
		return nil, fmt.Errorf("opengrid: unsupported file extension %q", ext)
	}
	if err != nil {
		return nil, err
	}

	loaded.FilePath = path
	w := newWorkbook(loaded)
	w.Recalc()
	return w, nil
}

func readCSVFile(path string, isTSV bool) (*workbook.Workbook, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opengrid: open %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	var delim rune
	if isTSV {
		delim = '\t'
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return csvio.Read(f, csvio.ReadOptions{
		Delimiter: delim,
		SheetName: base,
	})
}

func readParquetFile(path string) (*workbook.Workbook, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("opengrid: open %q: %w", path, err)
	}
	headers, rows, err := dataio.ParseParquet(raw)
	if err != nil {
		return nil, err
	}
	if len(rows)+1 > int(coord.MaxRows) || len(headers) > int(coord.MaxCols) {
		return nil, fmt.Errorf("opengrid: parquet table exceeds grid dimensions")
	}

	wb := workbook.New()
	sh := wb.ActiveSheet()
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if base != "" {
		if err := workbook.ValidateSheetName(base); err == nil {
			sh.Name = base
		}
	}

	for c, h := range headers {
		sh.Grid.SetValue(coord.CellRef{Row: 0, Col: int32(c)}, value.String(h))
	}
	for r, row := range rows {
		for c, v := range row {
			if v.IsEmpty() {
				continue
			}
			sh.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
		}
	}
	sh.Touch()
	return wb, nil
}

// OpenXLSX decodes an .xlsx stream from r and runs an initial recalculation.
func OpenXLSX(r io.Reader) (*Workbook, error) {
	if r == nil {
		return nil, fmt.Errorf("opengrid: reader is nil")
	}
	loaded, err := xlsxio.Read(r)
	if err != nil {
		return nil, err
	}
	w := newWorkbook(loaded)
	w.Recalc()
	return w, nil
}

// ActiveSheet returns the currently active worksheet.
func (w *Workbook) ActiveSheet() *Sheet {
	sh := w.wb.ActiveSheet()
	if sh == nil {
		return nil
	}
	return &Sheet{wb: w, sh: sh}
}

// Sheet returns the worksheet with the given name (case-insensitive).
func (w *Workbook) Sheet(name string) (*Sheet, error) {
	sh, err := w.wb.SheetByName(name)
	if err != nil {
		return nil, err
	}
	return &Sheet{wb: w, sh: sh}, nil
}

// AddSheet appends a new worksheet (undoable) and makes it active.
// If name is empty, a unique default name such as "Sheet2" is generated.
func (w *Workbook) AddSheet(name string) (*Sheet, error) {
	cs, err := w.hist.Execute(w.wb, &command.AddSheetCommand{Name: name})
	if err != nil {
		return nil, err
	}
	sh, err := w.wb.SheetByID(cs.SheetID)
	if err != nil {
		return nil, err
	}
	return &Sheet{wb: w, sh: sh}, nil
}

// SheetNames returns the display names of all worksheets in workbook order.
func (w *Workbook) SheetNames() []string {
	names := make([]string, 0, len(w.wb.Sheets))
	for _, sh := range w.wb.Sheets {
		names = append(names, sh.Name)
	}
	return names
}

// Recalc rebuilds the dependency graph and recalculates all formulas in the workbook.
func (w *Workbook) Recalc() {
	if w.engine == nil {
		w.engine = dag.NewEngine(nil)
		w.wb.Recalc = w.engine
	}
	w.engine.RecalcAll(w.wb)
}

// RunSQL executes a read-only SQL query against all worksheets using an
// ephemeral in-memory SQLite engine.
func (w *Workbook) RunSQL(query string) (SQLResult, error) {
	res, err := analysis.RunSheetSQL(w.wb, query)
	if err != nil {
		return SQLResult{}, err
	}
	cols := make([]string, len(res.Columns))
	copy(cols, res.Columns)
	rows := make([][]string, len(res.Rows))
	for r, row := range res.Rows {
		outRow := make([]string, len(row))
		for c, v := range row {
			outRow[c] = v.DisplayString()
		}
		rows[r] = outRow
	}
	return SQLResult{Columns: cols, Rows: rows}, nil
}

// RunMacro executes a sandboxed automation script against sheetName as a single
// undoable operation.
func (w *Workbook) RunMacro(sheetName, source string) (MacroResult, error) {
	sh, err := w.wb.SheetByName(sheetName)
	if err != nil {
		return MacroResult{}, err
	}
	out, err := analysis.RunMacro(w.wb, w.hist, sh.ID, source)
	if err != nil {
		return MacroResult{}, err
	}
	logs := make([]string, len(out.Logs))
	copy(logs, out.Logs)
	return MacroResult{
		CommandsApplied: out.CommandsApplied,
		Logs:            logs,
	}, nil
}

// Undo reverts the most recent edit or sheet operation, reporting whether an
// operation was undone.
func (w *Workbook) Undo() bool {
	if !w.hist.CanUndo() {
		return false
	}
	_, err := w.hist.Undo(w.wb)
	return err == nil
}

// Redo re-applies the most recently undone operation, reporting whether an
// operation was redone.
func (w *Workbook) Redo() bool {
	if !w.hist.CanRedo() {
		return false
	}
	_, err := w.hist.Redo(w.wb)
	return err == nil
}

// SaveXLSX writes the workbook atomically as an .xlsx file at path.
func (w *Workbook) SaveXLSX(path string) error {
	return xlsxio.WriteFileAtomic(path, w.wb)
}

// WriteXLSX encodes the workbook as an .xlsx stream into w.
func (w *Workbook) WriteXLSX(dst io.Writer) error {
	if dst == nil {
		return fmt.Errorf("opengrid: writer is nil")
	}
	return xlsxio.Write(dst, w.wb)
}

// Name returns the display name of the worksheet.
func (s *Sheet) Name() string {
	return s.sh.Name
}

// Set writes raw user input (literal value or "=" formula) into cell a1 as an
// undoable command.
func (s *Sheet) Set(a1, raw string) error {
	ref, err := coord.ParseA1(a1)
	if err != nil {
		return err
	}
	_, err = s.wb.hist.Execute(s.wb.wb, &command.SetCellInputCommand{
		SheetID: s.sh.ID,
		Ref:     ref,
		Raw:     raw,
	})
	return err
}

// Get returns the evaluated and formatted display string of cell a1.
func (s *Sheet) Get(a1 string) (string, error) {
	ref, err := coord.ParseA1(a1)
	if err != nil {
		return "", err
	}
	rec := s.sh.Grid.GetRecord(ref)
	val := s.sh.Grid.RecordToValue(rec)
	if s.wb != nil && s.wb.wb != nil && s.wb.wb.Styles != nil {
		sid := s.sh.EffectiveStyleID(ref, rec.StyleID)
		if sid != 0 {
			return numfmt.Format(val, s.wb.wb.Styles.Get(sid).NumFmt), nil
		}
	}
	return val.DisplayString(), nil
}

// Float returns the numeric float64 value of evaluated cell a1, or an error if
// the cell reference is invalid, non-numeric, or evaluated to an error.
func (s *Sheet) Float(a1 string) (float64, error) {
	ref, err := coord.ParseA1(a1)
	if err != nil {
		return 0, err
	}
	val := s.sh.ValueAt(ref)
	switch val.Kind {
	case value.KindNumber:
		return val.Num, nil
	case value.KindError:
		return 0, fmt.Errorf("opengrid: cell %s evaluated to %s", a1, val.Err.String())
	default:
		return 0, fmt.Errorf("opengrid: cell %s is not numeric", a1)
	}
}

// Raw returns the raw formula text (starting with '=') or literal input string
// stored in cell a1.
func (s *Sheet) Raw(a1 string) (string, error) {
	ref, err := coord.ParseA1(a1)
	if err != nil {
		return "", err
	}
	return s.sh.RawInputAt(ref), nil
}
