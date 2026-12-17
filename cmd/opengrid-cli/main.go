// Command opengrid-cli provides a headless CLI for converting, recalculating,
// and querying spreadsheets without launching the desktop GUI.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/csvio"
	"opengrid/internal/core/io/dataio"
	"opengrid/internal/core/io/odsio"
	"opengrid/internal/core/io/printio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 1
	}

	sub := args[0]
	switch sub {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "convert":
		if err := runConvert(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	case "calc":
		if err := runCalc(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	case "sql":
		if err := runSQL(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "error: unknown subcommand %q\n\n", sub)
		printUsage(stderr)
		return 1
	}
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage: opengrid-cli <command> [arguments]

Commands:
  convert <input> <output>
      Convert between .xlsx, .csv, .ods, .parquet (input) and .xlsx, .csv, .ods, .pdf (output).
  calc <file> [--sheet NAME] [--cell A1] [--json]
      Recalculate formulas and print a cell value or full sheet output.
  sql <file> <query> [--format table|csv|json]
      Execute a read-only SQL query across all sheets in the workbook.
  help, -h, --help
      Show this help message.
`)
}

// parseInterspersedFlags parses flags from args even when flags appear after positional arguments.
func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	cur := args
	for len(cur) > 0 {
		if err := fs.Parse(cur); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if rest[0] == "--" {
			pos = append(pos, rest[1:]...)
			break
		}
		pos = append(pos, rest[0])
		cur = rest[1:]
	}
	return pos, nil
}

func newFlagSet(name string, helpText string, stdout, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {
		_, _ = fmt.Fprint(stdout, helpText)
	}
	_ = stderr
	return fs
}

func runConvert(args []string, stdout, stderr io.Writer) error {
	const help = "Usage: opengrid-cli convert <input> <output>\n"
	fs := newFlagSet("convert", help, stdout, stderr)
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.Usage()
			return flag.ErrHelp
		}
		return err
	}
	if len(pos) != 2 {
		return fmt.Errorf("convert requires <input> and <output> arguments")
	}

	inputPath, outputPath := pos[0], pos[1]
	wb, err := loadAndRecalcWorkbook(inputPath)
	if err != nil {
		return err
	}

	if err := exportWorkbook(outputPath, wb); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "converted %s -> %s\n", inputPath, outputPath)
	return nil
}

type calcCellOutput struct {
	Sheet string `json:"sheet"`
	Cell  string `json:"cell"`
	Value string `json:"value"`
	Raw   string `json:"raw"`
}

type calcSheetOutput struct {
	Sheet string     `json:"sheet"`
	Rows  [][]string `json:"rows"`
}

func runCalc(args []string, stdout, stderr io.Writer) error {
	const help = "Usage: opengrid-cli calc <file> [--sheet NAME] [--cell A1] [--json]\n"
	fs := newFlagSet("calc", help, stdout, stderr)
	sheetFlag := fs.String("sheet", "", "target worksheet name (defaults to active sheet)")
	cellFlag := fs.String("cell", "", "target cell reference (e.g. A1)")
	jsonFlag := fs.Bool("json", false, "output JSON")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.Usage()
			return flag.ErrHelp
		}
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("calc requires <file> argument")
	}

	wb, err := loadAndRecalcWorkbook(pos[0])
	if err != nil {
		return err
	}

	var sh *workbook.Sheet
	if strings.TrimSpace(*sheetFlag) != "" {
		sh, err = wb.SheetByName(*sheetFlag)
		if err != nil {
			return fmt.Errorf("sheet %q not found: %w", *sheetFlag, err)
		}
	} else {
		sh = wb.ActiveSheet()
		if sh == nil {
			return fmt.Errorf("workbook has no active sheet")
		}
	}

	if strings.TrimSpace(*cellFlag) != "" {
		ref, parseErr := coord.ParseA1(strings.TrimSpace(*cellFlag))
		if parseErr != nil {
			return fmt.Errorf("invalid cell reference %q: %w", *cellFlag, parseErr)
		}
		formatted := formatCellDisplay(wb, sh, ref)
		if *jsonFlag {
			out := calcCellOutput{
				Sheet: sh.Name,
				Cell:  ref.String(),
				Value: formatted,
				Raw:   sh.RawInputAt(ref),
			}
			return writeJSON(stdout, out)
		}
		_, err = fmt.Fprintln(stdout, formatted)
		return err
	}

	if *jsonFlag {
		rows := collectUsedRangeStrings(wb, sh)
		out := calcSheetOutput{
			Sheet: sh.Name,
			Rows:  rows,
		}
		return writeJSON(stdout, out)
	}

	return writeSheetCSV(stdout, wb, sh)
}

func runSQL(args []string, stdout, stderr io.Writer) error {
	const help = "Usage: opengrid-cli sql <file> <query> [--format table|csv|json]\n"
	fs := newFlagSet("sql", help, stdout, stderr)
	formatFlag := fs.String("format", "table", "output format: table, csv, or json")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.Usage()
			return flag.ErrHelp
		}
		return err
	}
	if len(pos) != 2 {
		return fmt.Errorf("sql requires <file> and <query> arguments")
	}

	format := strings.ToLower(strings.TrimSpace(*formatFlag))
	switch format {
	case "table", "csv", "json":
	default:
		return fmt.Errorf("unsupported format %q (expected table, csv, or json)", *formatFlag)
	}

	wb, err := loadAndRecalcWorkbook(pos[0])
	if err != nil {
		return err
	}

	res, err := analysis.RunSheetSQL(wb, pos[1])
	if err != nil {
		return err
	}

	switch format {
	case "table":
		return writeSQLTable(stdout, res)
	case "csv":
		return writeSQLCSV(stdout, res)
	case "json":
		return writeSQLJSON(stdout, res)
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}

func loadAndRecalcWorkbook(path string) (*workbook.Workbook, error) {
	wb, err := loadWorkbook(path)
	if err != nil {
		return nil, err
	}
	dag.NewEngine(nil).RecalcAll(wb)
	return wb, nil
}

func loadWorkbook(path string) (*workbook.Workbook, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".xlsx", ".xlsm":
		return xlsxio.ReadFile(path)
	case ".csv", ".tsv":
		return loadCSVWorkbook(path, ext)
	case ".ods":
		return odsio.ReadFile(path)
	case ".parquet":
		return loadParquetWorkbook(path)
	default:
		return nil, fmt.Errorf("unsupported input format %q (expected .xlsx, .csv, .ods, or .parquet)", ext)
	}
}

func loadCSVWorkbook(path, ext string) (*workbook.Workbook, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var delim rune
	if ext == ".tsv" {
		delim = '\t'
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	wb, err := csvio.Read(f, csvio.ReadOptions{
		Delimiter: delim,
		SheetName: base,
	})
	if err != nil {
		return nil, err
	}
	wb.FilePath = path
	return wb, nil
}

func loadParquetWorkbook(path string) (*workbook.Workbook, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	headers, rows, err := dataio.ParseParquet(raw)
	if err != nil {
		return nil, err
	}
	if len(rows)+1 > int(coord.MaxRows) || len(headers) > int(coord.MaxCols) {
		return nil, fmt.Errorf("parquet table exceeds maximum sheet dimensions")
	}

	wb := workbook.New()
	wb.FilePath = path
	sh := wb.ActiveSheet()
	if sh == nil {
		return nil, fmt.Errorf("failed to initialize worksheet")
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if workbook.ValidateSheetName(base) == nil {
		sh.Name = base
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

func exportWorkbook(path string, wb *workbook.Workbook) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".xlsx", ".xlsm":
		return xlsxio.WriteFileAtomic(path, wb)
	case ".csv":
		sh := wb.ActiveSheet()
		if sh == nil {
			return fmt.Errorf("workbook has no active sheet")
		}
		return csvio.WriteFileAtomicFormatted(path, wb.Styles, sh, ',', false)
	case ".ods":
		return odsio.WriteFileAtomic(path, wb)
	case ".pdf":
		return exportPDF(path, wb)
	default:
		return fmt.Errorf("unsupported output format %q (expected .xlsx, .csv, .ods, or .pdf)", ext)
	}
}

func formatCellDisplay(wb *workbook.Workbook, sh *workbook.Sheet, ref coord.CellRef) string {
	rec := sh.Grid.GetRecord(ref)
	v := sh.Grid.RecordToValue(rec)
	if wb.Styles != nil && rec.StyleID != style.DefaultStyleID {
		st := wb.Styles.Get(rec.StyleID)
		if st.NumFmt != "" && !strings.EqualFold(st.NumFmt, "General") {
			return numfmt.Format(v, st.NumFmt)
		}
	}
	return v.DisplayString()
}

func collectUsedRangeStrings(wb *workbook.Workbook, sh *workbook.Sheet) [][]string {
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return [][]string{}
	}
	rowCount := int(bounds.End.Row - bounds.Start.Row + 1)
	colCount := int(bounds.End.Col - bounds.Start.Col + 1)
	rows := make([][]string, rowCount)
	for r := 0; r < rowCount; r++ {
		row := make([]string, colCount)
		for c := 0; c < colCount; c++ {
			ref := coord.CellRef{
				Row: bounds.Start.Row + int32(r),
				Col: bounds.Start.Col + int32(c),
			}
			row[c] = formatCellDisplay(wb, sh, ref)
		}
		rows[r] = row
	}
	return rows
}

func writeSheetCSV(w io.Writer, wb *workbook.Workbook, sh *workbook.Sheet) error {
	rows := collectUsedRangeStrings(wb, sh)
	if len(rows) == 0 {
		return nil
	}
	cw := csv.NewWriter(w)
	for _, row := range rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeSQLTable(w io.Writer, res analysis.SQLResult) error {
	if len(res.Columns) == 0 {
		return nil
	}
	widths := make([]int, len(res.Columns))
	for c, col := range res.Columns {
		widths[c] = utf8.RuneCountInString(col)
	}
	strRows := make([][]string, len(res.Rows))
	for r, row := range res.Rows {
		sr := make([]string, len(res.Columns))
		for c := range res.Columns {
			var s string
			if c < len(row) {
				s = row[c].DisplayString()
			}
			sr[c] = s
			if rl := utf8.RuneCountInString(s); rl > widths[c] {
				widths[c] = rl
			}
		}
		strRows[r] = sr
	}

	if err := writeTableRow(w, res.Columns, widths); err != nil {
		return err
	}
	for c, width := range widths {
		if c > 0 {
			if _, err := io.WriteString(w, "-+-"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, strings.Repeat("-", width)); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	for _, sr := range strRows {
		if err := writeTableRow(w, sr, widths); err != nil {
			return err
		}
	}
	return nil
}

func writeTableRow(w io.Writer, cells []string, widths []int) error {
	for c, cell := range cells {
		if c > 0 {
			if _, err := io.WriteString(w, " | "); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, cell); err != nil {
			return err
		}
		if c < len(cells)-1 {
			pad := widths[c] - utf8.RuneCountInString(cell)
			if pad > 0 {
				if _, err := io.WriteString(w, strings.Repeat(" ", pad)); err != nil {
					return err
				}
			}
		}
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func writeSQLCSV(w io.Writer, res analysis.SQLResult) error {
	if len(res.Columns) == 0 {
		return nil
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(res.Columns); err != nil {
		return err
	}
	rowBuf := make([]string, len(res.Columns))
	for _, row := range res.Rows {
		for c := range res.Columns {
			if c < len(row) {
				rowBuf[c] = row[c].DisplayString()
			} else {
				rowBuf[c] = ""
			}
		}
		if err := cw.Write(rowBuf); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeSQLJSON(w io.Writer, res analysis.SQLResult) error {
	out := make([]map[string]string, 0, len(res.Rows))
	for _, row := range res.Rows {
		obj := make(map[string]string, len(res.Columns))
		for c, col := range res.Columns {
			if c < len(row) {
				obj[col] = row[c].DisplayString()
			} else {
				obj[col] = ""
			}
		}
		out = append(out, obj)
	}
	return writeJSON(w, out)
}

func exportPDF(path string, wb *workbook.Workbook) error {
	sh := wb.ActiveSheet()
	if sh == nil {
		return fmt.Errorf("workbook has no active sheet")
	}
	ps := printio.EffectivePageSetup(sh, printio.DefaultPrintOptions())
	paper, ok := workbook.PaperSizes[ps.Paper]
	if !ok {
		paper = workbook.PaperSizes["A4"]
	}
	pageW := paper.Width * 72.0
	pageH := paper.Height * 72.0
	if ps.Landscape {
		pageW, pageH = pageH, pageW
	}

	margins := ps.EffectiveMargins()
	leftM := margins.Left * 72.0
	rightM := margins.Right * 72.0
	topM := margins.Top * 72.0
	bottomM := margins.Bottom * 72.0
	usableW := max(72.0, pageW-leftM-rightM)
	usableH := max(72.0, pageH-topM-bottomM)

	bounds, hasBounds := sh.Grid.UsedBounds()
	if ps.PrintArea != nil {
		n := ps.PrintArea.Normalize()
		if n.Valid() {
			bounds = n
			hasBounds = true
		}
	}

	pages := buildPDFPageStreams(wb, sh, ps, bounds, hasBounds, pageH, leftM, topM, usableW, usableH)
	pdfBytes := assemblePDFDocument(pageW, pageH, pages)
	return writeFileAtomicBytes(path, pdfBytes, ".opengrid-*.pdf.tmp")
}

func buildPDFPageStreams(
	wb *workbook.Workbook,
	sh *workbook.Sheet,
	ps workbook.PageSetup,
	bounds coord.RangeRef,
	hasBounds bool,
	pageH, leftM, topM, usableW, usableH float64,
) []string {
	titleY := pageH - topM - 12.0
	if !hasBounds {
		var sb strings.Builder
		_, _ = fmt.Fprintf(&sb, "BT /F2 11 Tf %.2f %.2f Td (%s) Tj ET\n", leftM, titleY, pdfEscapeWinAnsi(sh.Name))
		_, _ = fmt.Fprintf(&sb, "BT /F1 9 Tf %.2f %.2f Td ((empty sheet)) Tj ET\n", leftM, titleY-20.0)
		return []string{sb.String()}
	}

	colCount := int(bounds.End.Col - bounds.Start.Col + 1)
	colWidths := make([]float64, colCount)
	totalColW := 0.0
	for c := 0; c < colCount; c++ {
		w := sh.ColWidth(bounds.Start.Col + int32(c))
		if w <= 0 {
			w = workbook.DefaultColWidth
		}
		colWidths[c] = w
		totalColW += w
	}
	if totalColW <= 0 {
		totalColW = float64(colCount) * workbook.DefaultColWidth
	}
	for c := range colWidths {
		colWidths[c] = colWidths[c] / totalColW * usableW
	}

	const headerGap = 22.0
	const rowH = 16.0
	rowsPerPage := max(1, int((usableH-headerGap)/rowH))
	totalRows := int(bounds.End.Row - bounds.Start.Row + 1)
	pageCount := (totalRows + rowsPerPage - 1) / rowsPerPage
	pages := make([]string, 0, pageCount)

	for startRow := 0; startRow < totalRows; startRow += rowsPerPage {
		endRow := min(totalRows, startRow+rowsPerPage)
		var sb strings.Builder
		_, _ = fmt.Fprintf(&sb, "BT /F2 11 Tf %.2f %.2f Td (%s) Tj ET\n", leftM, titleY, pdfEscapeWinAnsi(sh.Name))

		tableTopY := titleY - 10.0
		for rIdx := startRow; rIdx < endRow; rIdx++ {
			localRow := rIdx - startRow
			rowTop := tableTopY - float64(localRow)*rowH
			rowBottom := rowTop - rowH
			textY := rowBottom + 4.5
			x := leftM

			for c := 0; c < colCount; c++ {
				cw := colWidths[c]
				if ps.PrintGridlines {
					_, _ = fmt.Fprintf(&sb, "0.82 0.82 0.82 RG 0.4 w %.2f %.2f %.2f %.2f re S\n", x, rowBottom, cw, rowH)
				}
				ref := coord.CellRef{
					Row: bounds.Start.Row + int32(rIdx),
					Col: bounds.Start.Col + int32(c),
				}
				txt := formatCellDisplay(wb, sh, ref)
				if txt != "" {
					maxChars := max(1, int((cw-6.0)/5.0))
					clipped := truncateRunes(txt, maxChars)
					_, _ = fmt.Fprintf(&sb, "0 0 0 rg BT /F1 9 Tf %.2f %.2f Td (%s) Tj ET\n", x+3.0, textY, pdfEscapeWinAnsi(clipped))
				}
				x += cw
			}
		}
		pages = append(pages, sb.String())
	}
	return pages
}

func assemblePDFDocument(pageW, pageH float64, pageStreams []string) []byte {
	// Objects:
	// 1: Catalog, 2: Pages, 3: Helvetica, 4: Helvetica-Bold
	// Then for each page i: (5 + 2*i) = Page, (6 + 2*i) = Content stream
	numPages := len(pageStreams)
	totalObjs := 4 + 2*numPages
	offsets := make([]int, totalObjs+1)

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	writeObj := func(id int, body string) {
		offsets[id] = buf.Len()
		_, _ = fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	kids := make([]string, numPages)
	for i := 0; i < numPages; i++ {
		kids[i] = fmt.Sprintf("%d 0 R", 5+2*i)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), numPages))
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")

	for i, stream := range pageStreams {
		pageID := 5 + 2*i
		contentID := pageID + 1
		writeObj(pageID, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, contentID,
		))
		writeObj(contentID, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}

	xrefOffset := buf.Len()
	_, _ = fmt.Fprintf(&buf, "xref\n0 %d\n", totalObjs+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= totalObjs; i++ {
		_, _ = fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	_, _ = fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefOffset)
	return buf.Bytes()
}

func pdfEscapeWinAnsi(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\\' || r == '(' || r == ')':
			sb.WriteByte('\\')
			sb.WriteByte(byte(r))
		case r >= 32 && r <= 126:
			sb.WriteByte(byte(r))
		case r >= 160 && r <= 255:
			sb.WriteByte(byte(r))
		case r == '\t' || r == '\n' || r == '\r':
			sb.WriteByte(' ')
		default:
			sb.WriteByte('?')
		}
	}
	return sb.String()
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func writeFileAtomicBytes(path string, data []byte, pattern string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}
