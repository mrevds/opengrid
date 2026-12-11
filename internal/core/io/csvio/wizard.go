package csvio

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Encoding identifies the character encoding for CSV wizard decoding.
type Encoding string

// Supported encodings.
const (
	EncodingAuto   Encoding = "auto"
	EncodingUTF8   Encoding = "utf-8"
	EncodingCP1251 Encoding = "windows-1251"
	EncodingCP866  Encoding = "cp866"
)

// ColumnType controls how cells in a CSV column are parsed and formatted.
type ColumnType string

// Column parse modes.
const (
	ColAuto   ColumnType = "auto"
	ColText   ColumnType = "text"
	ColNumber ColumnType = "number"
	ColDate   ColumnType = "date"
	ColSkip   ColumnType = "skip"
)

// WizardOptions configures CSV preview and import.
type WizardOptions struct {
	Encoding    Encoding
	Delimiter   rune // 0 enables auto-detection among ',', ';', '\t', '|'
	SkipRows    int  // Number of initial raw lines to skip before parsing CSV records
	DecimalSep  rune // 0 = auto (',' when delimiter is ';', else '.'), ',', or '.'
	HasHeader   bool
	ColumnTypes []ColumnType
}

// PreviewResult contains decoded preview rows and auto-detected CSV parameters.
type PreviewResult struct {
	DetectedEncoding  Encoding
	DetectedDelimiter rune
	TotalRows         int
	NumCols           int
	SuggestedTypes    []ColumnType
	RawRows           [][]string
	DisplayRows       [][]string
}

// DecodedCell represents one parsed CSV cell ready to be written into a worksheet or command.
type DecodedCell struct {
	Row        int32
	Col        int32
	Value      value.Value
	IsFormula  bool
	FormulaRaw string
	NumFmt     string
	Bold       bool
}

// DecodeBytes decodes raw file bytes into a UTF-8 string according to enc (auto-detecting UTF-8 vs Windows-1251).
func DecodeBytes(data []byte, enc Encoding) (string, Encoding, error) {
	if enc == "" {
		enc = EncodingAuto
	}
	hasBOM := bytes.HasPrefix(data, utf8BOMBytes)
	if hasBOM && (enc == EncodingAuto || enc == EncodingUTF8) {
		data = data[len(utf8BOMBytes):]
	}

	switch enc {
	case EncodingAuto:
		if hasBOM || utf8.Valid(data) {
			return string(data), EncodingUTF8, nil
		}
		decoded, err := charmap.Windows1251.NewDecoder().Bytes(data)
		if err != nil {
			return "", "", fmt.Errorf("csvio: decode windows-1251: %w", err)
		}
		return string(decoded), EncodingCP1251, nil
	case EncodingUTF8:
		return string(data), EncodingUTF8, nil
	case EncodingCP1251:
		decoded, err := charmap.Windows1251.NewDecoder().Bytes(data)
		if err != nil {
			return "", "", fmt.Errorf("csvio: decode windows-1251: %w", err)
		}
		return string(decoded), EncodingCP1251, nil
	case EncodingCP866:
		decoded, err := charmap.CodePage866.NewDecoder().Bytes(data)
		if err != nil {
			return "", "", fmt.Errorf("csvio: decode cp866: %w", err)
		}
		return string(decoded), EncodingCP866, nil
	default:
		return "", "", fmt.Errorf("неподдерживаемая кодировка %q", enc)
	}
}

// skipRawLines drops the first n newline-terminated lines from text (handling \r\n and \n).
func skipRawLines(text string, n int) string {
	if n <= 0 {
		return text
	}
	pos := 0
	for skipped := 0; skipped < n && pos < len(text); skipped++ {
		nl := strings.IndexByte(text[pos:], '\n')
		if nl < 0 {
			return ""
		}
		pos += nl + 1
	}
	return text[pos:]
}

// detectDelimiterWizard picks the most likely delimiter from the first non-empty line.
func detectDelimiterWizard(text string) rune {
	line := ""
	rest := text
	for rest != "" {
		var cur string
		cur, rest, _ = strings.Cut(rest, "\n")
		cur = strings.TrimRight(cur, "\r")
		if strings.TrimSpace(cur) != "" {
			line = cur
			break
		}
	}
	candidates := []rune{';', ',', '\t', '|'}
	best := ','
	bestCount := 0
	for _, cand := range candidates {
		cnt := strings.Count(line, string(cand))
		if cnt > bestCount {
			bestCount = cnt
			best = cand
		}
	}
	return best
}

// SuggestColumnTypes inspects parsed rows and suggests ColText for columns containing
// leading-zero identifiers (INN, BIK, account numbers, postal codes) or 15+ digit numeric codes
// that would lose precision if parsed as IEEE-754 floats.
func SuggestColumnTypes(rows [][]string, hasHeader bool) []ColumnType {
	numCols := 0
	for _, r := range rows {
		if len(r) > numCols {
			numCols = len(r)
		}
	}
	suggested := make([]ColumnType, numCols)
	for c := range suggested {
		suggested[c] = ColAuto
	}
	startRow := 0
	if hasHeader && len(rows) > 1 {
		startRow = 1
	}
	for c := range numCols {
		for r := startRow; r < len(rows); r++ {
			if c >= len(rows[r]) {
				continue
			}
			s := strings.TrimSpace(rows[r][c])
			if looksLikeTextCode(s) {
				suggested[c] = ColText
				break
			}
		}
	}
	return suggested
}

// looksLikeTextCode reports whether s is an all-digit code with a leading zero (e.g. "0077012345",
// "044525225") or >= 15 digits (e.g. a 20-digit bank account number).
func looksLikeTextCode(s string) bool {
	if len(s) < 2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s[0] == '0' || len(s) >= 15
}

// Preview decodes raw CSV bytes and parses up to maxRows preview records using opts.
func Preview(data []byte, opts WizardOptions, maxRows int) (PreviewResult, error) {
	if maxRows <= 0 {
		maxRows = 25
	}
	if opts.SkipRows < 0 {
		return PreviewResult{}, fmt.Errorf("число пропускаемых строк не может быть отрицательным")
	}
	text, detEnc, err := DecodeBytes(data, opts.Encoding)
	if err != nil {
		return PreviewResult{}, err
	}
	trimmed := skipRawLines(text, opts.SkipRows)
	delim := opts.Delimiter
	if delim == 0 {
		delim = detectDelimiterWizard(trimmed)
	}
	commaDec := resolveCommaDecimal(opts.DecimalSep, delim)

	cr := csv.NewReader(strings.NewReader(trimmed))
	cr.Comma = delim
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	var rawRows [][]string
	totalRows := 0
	numCols := 0
	for {
		rec, readErr := cr.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return PreviewResult{}, fmt.Errorf("ошибка чтения CSV в строке %d: %w", opts.SkipRows+totalRows+1, readErr)
		}
		totalRows++
		if len(rec) > numCols {
			numCols = len(rec)
		}
		if len(rawRows) < maxRows {
			rowCopy := make([]string, len(rec))
			copy(rowCopy, rec)
			rawRows = append(rawRows, rowCopy)
		}
	}

	suggested := SuggestColumnTypes(rawRows, opts.HasHeader)
	effTypes := effectiveColumnTypes(numCols, opts.ColumnTypes, suggested)

	displayRows := make([][]string, len(rawRows))
	for r, row := range rawRows {
		out := make([]string, numCols)
		for c := range numCols {
			raw := ""
			if c < len(row) {
				raw = row[c]
			}
			colType := effTypes[c]
			if colType == ColSkip {
				out[c] = ""
				continue
			}
			if opts.HasHeader && r == 0 {
				out[c] = raw
				continue
			}
			cell := parseWizardCell(raw, colType, commaDec)
			switch {
			case cell.IsFormula:
				out[c] = cell.FormulaRaw
			case cell.Value.Kind == value.KindEmpty:
				out[c] = ""
			case cell.NumFmt != "" && cell.NumFmt != "@":
				out[c] = numfmt.Format(cell.Value, cell.NumFmt)
			default:
				out[c] = cell.Value.DisplayString()
			}
		}
		displayRows[r] = out
	}

	return PreviewResult{
		DetectedEncoding:  detEnc,
		DetectedDelimiter: delim,
		TotalRows:         totalRows,
		NumCols:           numCols,
		SuggestedTypes:    suggested,
		RawRows:           rawRows,
		DisplayRows:       displayRows,
	}, nil
}

// ParseAll decodes and converts all records from data according to opts into DecodedCells
// (skipping ColSkip columns and shifting remaining columns densely from 0).
func ParseAll(data []byte, opts WizardOptions) ([]DecodedCell, int, int, error) {
	if opts.SkipRows < 0 {
		return nil, 0, 0, fmt.Errorf("число пропускаемых строк не может быть отрицательным")
	}
	text, _, err := DecodeBytes(data, opts.Encoding)
	if err != nil {
		return nil, 0, 0, err
	}
	trimmed := skipRawLines(text, opts.SkipRows)
	delim := opts.Delimiter
	if delim == 0 {
		delim = detectDelimiterWizard(trimmed)
	}
	commaDec := resolveCommaDecimal(opts.DecimalSep, delim)

	cr := csv.NewReader(strings.NewReader(trimmed))
	cr.Comma = delim
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	var allRows [][]string
	numCols := 0
	for {
		rec, readErr := cr.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, 0, 0, fmt.Errorf("ошибка чтения CSV в строке %d: %w", opts.SkipRows+len(allRows)+1, readErr)
		}
		if len(allRows) >= int(coord.MaxRows) {
			break
		}
		if len(rec) > numCols {
			numCols = len(rec)
		}
		allRows = append(allRows, rec)
	}

	if len(allRows) == 0 {
		return nil, 0, 0, fmt.Errorf("в файле нет данных для импорта")
	}

	effTypes := effectiveColumnTypes(numCols, opts.ColumnTypes, nil)
	colMap := make([]int32, numCols)
	outCols := int32(0)
	for c := range numCols {
		if effTypes[c] == ColSkip {
			colMap[c] = -1
			continue
		}
		colMap[c] = outCols
		outCols++
	}
	if outCols == 0 {
		return nil, 0, 0, fmt.Errorf("все столбцы помечены как «Пропустить» — выберите хотя бы один столбец")
	}

	cells := make([]DecodedCell, 0, len(allRows)*int(outCols))
	for r, row := range allRows {
		for c, raw := range row {
			if c >= numCols || colMap[c] < 0 {
				continue
			}
			dstCol := colMap[c]
			if dstCol >= coord.MaxCols || raw == "" {
				continue
			}
			if opts.HasHeader && r == 0 {
				cells = append(cells, DecodedCell{
					Row:   int32(r),
					Col:   dstCol,
					Value: value.String(raw),
					Bold:  true,
				})
				continue
			}
			dc := parseWizardCell(raw, effTypes[c], commaDec)
			dc.Row = int32(r)
			dc.Col = dstCol
			cells = append(cells, dc)
		}
	}
	return cells, len(allRows), int(outCols), nil
}

// PopulateSheet writes parsed CSV cells directly into sh starting at (startRow, startCol) with styling.
func PopulateSheet(wb *workbook.Workbook, sh *workbook.Sheet, startRow, startCol int32, data []byte, opts WizardOptions) (int, int, error) {
	cells, rows, cols, err := ParseAll(data, opts)
	if err != nil {
		return 0, 0, err
	}
	if int(startRow)+rows > int(coord.MaxRows) || int(startCol)+cols > int(coord.MaxCols) {
		return 0, 0, fmt.Errorf("импортируемая таблица (%d×%d) не помещается на лист", rows, cols)
	}

	baseSt := wb.Styles.Get(style.DefaultStyleID)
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
		id := wb.Styles.Intern(st)
		styleCache[key] = id
		return id
	}

	for _, dc := range cells {
		ref := coord.CellRef{Row: startRow + dc.Row, Col: startCol + dc.Col}
		rec := sh.Grid.GetRecord(ref)
		rec.FormulaID = 0
		rec.Spilled = false
		if dc.IsFormula {
			rec.FormulaID = sh.InternFormula(dc.FormulaRaw)
			sh.Grid.ApplyValue(&rec, value.Empty())
		} else {
			sh.Grid.ApplyValue(&rec, dc.Value)
		}
		if stID := getStyleID(dc.NumFmt, dc.Bold); stID != style.DefaultStyleID {
			rec.StyleID = stID
		}
		sh.Grid.SetRecord(ref, rec)
	}
	sh.Touch()
	return rows, cols, nil
}

func resolveCommaDecimal(decimalSep, delim rune) bool {
	switch decimalSep {
	case ',':
		return true
	case '.':
		return false
	default:
		return delim == ';'
	}
}

func effectiveColumnTypes(numCols int, explicit, fallback []ColumnType) []ColumnType {
	out := make([]ColumnType, numCols)
	for c := range numCols {
		switch {
		case c < len(explicit) && explicit[c] != "":
			out[c] = explicit[c]
		case c < len(fallback) && fallback[c] != "":
			out[c] = fallback[c]
		default:
			out[c] = ColAuto
		}
	}
	return out
}

func parseWizardCell(raw string, colType ColumnType, commaDec bool) DecodedCell {
	if raw == "" {
		return DecodedCell{Value: value.Empty()}
	}
	switch colType {
	case ColText:
		return DecodedCell{Value: value.String(raw), NumFmt: "@"}
	case ColNumber:
		if n, ok := parseNumberStrict(raw, commaDec); ok {
			return DecodedCell{Value: value.Number(n)}
		}
		return DecodedCell{Value: value.String(raw)}
	case ColDate:
		parsed := value.ParseUserInputWithLocale(raw, commaDec)
		if parsed.IsDate {
			fmtCode := parsed.DateFormat
			if fmtCode == "" {
				fmtCode = "dd.mm.yyyy"
			}
			return DecodedCell{Value: parsed.Value, NumFmt: fmtCode}
		}
		return DecodedCell{Value: value.String(raw)}
	default: // ColAuto
		parsed := value.ParseUserInputWithLocale(raw, commaDec)
		if parsed.IsFormula {
			return DecodedCell{IsFormula: true, FormulaRaw: parsed.FormulaRaw, Value: value.Empty()}
		}
		var fmtCode string
		if parsed.IsDate {
			fmtCode = parsed.DateFormat
			if fmtCode == "" {
				fmtCode = "dd.mm.yyyy"
			}
		} else if parsed.IsPercent {
			fmtCode = "0%"
		}
		return DecodedCell{Value: parsed.Value, NumFmt: fmtCode}
	}
}

// parseNumberStrict parses numbers with optional thousand spaces/NBSP and localized decimal separator.
func parseNumberStrict(raw string, commaDec bool) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsSpace(r) || r == '\u00A0' || r == '\u202F' {
			continue
		}
		b.WriteRune(r)
	}
	clean := b.String()
	if commaDec {
		// In Russian locale, ',' is decimal and '.' (if present alongside ',') is thousands.
		if strings.Contains(clean, ",") {
			clean = strings.ReplaceAll(clean, ".", "")
			clean = strings.ReplaceAll(clean, ",", ".")
		}
	} else {
		// In English locale, ',' is thousands and '.' is decimal.
		switch {
		case strings.Contains(clean, "."):
			clean = strings.ReplaceAll(clean, ",", "")
		case strings.Count(clean, ",") == 1:
			// Single comma with <= 2 trailing digits (e.g. "123,45") or > 3 digits -> treat as decimal;
			// "1,000" -> thousands.
			_, after, _ := strings.Cut(clean, ",")
			if len(after) == 3 {
				clean = strings.ReplaceAll(clean, ",", "")
			} else {
				clean = strings.ReplaceAll(clean, ",", ".")
			}
		case strings.Count(clean, ",") > 1:
			clean = strings.ReplaceAll(clean, ",", "")
		}
	}
	n, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
