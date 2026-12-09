// Package csvio implements streaming CSV/TSV import and export with delimiter auto-detection.
package csvio

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

var utf8BOMBytes = []byte{0xEF, 0xBB, 0xBF}

// ReadOptions configures CSV/TSV import behavior.
type ReadOptions struct {
	Delimiter    rune // 0 enables auto-detection among ',', ';', '\t'
	SheetName    string
	OnProgress   func(rowsRead int32)
}

// Read parses a CSV/TSV stream into a new Workbook.
func Read(r io.Reader, opts ReadOptions) (*workbook.Workbook, error) {
	br := bufio.NewReaderSize(r, 64*1024)

	// Strip optional UTF-8 BOM.
	hasBOM := false
	if bom, err := br.Peek(3); err == nil && bytes.Equal(bom, utf8BOMBytes) {
		_, _ = br.Discard(3)
		hasBOM = true
	}

	// Auto-detect Windows-1251 (CP1251) when stream contains invalid UTF-8 bytes
	// (e.g. 1C / Russian bank exports), without misclassifying a valid multi-byte
	// UTF-8 rune split across the peek boundary.
	var src io.Reader = br
	if !hasBOM {
		probe, peekErr := br.Peek(4096)
		if len(probe) > 0 {
			validUTF8 := utf8.Valid(probe)
			if !validUTF8 && !errors.Is(peekErr, io.EOF) {
				validUTF8 = isValidUTF8Prefix(probe)
			}
			if !validUTF8 {
				src = charmap.Windows1251.NewDecoder().Reader(br)
				br = bufio.NewReaderSize(src, 64*1024)
			}
		}
	}

	delim := opts.Delimiter
	if delim == 0 {
		sample, _ := br.Peek(4096)
		delim = detectDelimiter(string(sample))
	}

	cr := csv.NewReader(br)
	cr.Comma = delim
	cr.FieldsPerRecord = -1 // allow jagged rows
	cr.LazyQuotes = true

	wb := workbook.New()
	sh := wb.ActiveSheet()
	if opts.SheetName != "" {
		if err := workbook.ValidateSheetName(opts.SheetName); err == nil {
			sh.Name = opts.SheetName
		}
	}

	var rowIdx int32
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("csvio: row %d: %w", rowIdx+1, err)
		}
		if rowIdx >= coord.MaxRows {
			break
		}
		for c, raw := range fields {
			if int32(c) >= coord.MaxCols || raw == "" {
				continue
			}
			parsed := value.ParseUserInputWithLocale(raw, delim == ';')
			ref := coord.CellRef{Row: rowIdx, Col: int32(c)}
			if parsed.IsFormula {
				rec := sh.Grid.GetRecord(ref)
				rec.FormulaID = sh.InternFormula(parsed.FormulaRaw)
				sh.Grid.SetRecord(ref, rec)
			} else {
				sh.Grid.SetValue(ref, parsed.Value)
			}
		}
		rowIdx++
		if opts.OnProgress != nil && rowIdx%5000 == 0 {
			opts.OnProgress(rowIdx)
		}
	}

	sh.Touch()
	return wb, nil
}

// Write exports sh to w using the requested delimiter (defaults to ',').
func Write(w io.Writer, sh *workbook.Sheet, delimiter rune) error {
	return WriteFormatted(w, nil, sh, delimiter)
}

// WriteFormatted exports sh to w formatting cells via styles/numfmt when styles is non-nil
// (so dates export as "15.03.2025", percentages as "15%", and numbers respect their cell format).
func WriteFormatted(w io.Writer, styles *style.Table, sh *workbook.Sheet, delimiter rune) error {
	if delimiter == 0 {
		delimiter = ','
	}
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return nil
	}

	cw := csv.NewWriter(w)
	cw.Comma = delimiter

	cols := int(bounds.End.Col + 1)
	rowBuf := make([]string, cols)
	for r := int32(0); r <= bounds.End.Row; r++ {
		for c := 0; c < cols; c++ {
			ref := coord.CellRef{Row: r, Col: int32(c)}
			rec := sh.Grid.GetRecord(ref)
			v := sh.Grid.RecordToValue(rec)
			if styles != nil && rec.StyleID != style.DefaultStyleID {
				st := styles.Get(rec.StyleID)
				if st.NumFmt != "" && !strings.EqualFold(st.NumFmt, "General") {
					rowBuf[c] = numfmt.Format(v, st.NumFmt)
					continue
				}
			}
			rowBuf[c] = v.DisplayString()
		}
		if err := cw.Write(rowBuf); err != nil {
			return fmt.Errorf("csvio: write row %d: %w", r+1, err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("csvio: flush: %w", err)
	}
	return nil
}

// WriteFileAtomic writes sh to path atomically via a temporary file in the same
// directory, optionally prepending a UTF-8 BOM for Excel on Windows and preserving
// existing file permissions (or 0644 for new files).
func WriteFileAtomic(path string, sh *workbook.Sheet, delimiter rune, utf8BOM bool) error {
	return WriteFileAtomicFormatted(path, nil, sh, delimiter, utf8BOM)
}

// WriteFileAtomicFormatted writes sh atomically using styles for formatted display output.
func WriteFileAtomicFormatted(path string, styles *style.Table, sh *workbook.Sheet, delimiter rune, utf8BOM bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("csvio: create dir: %w", err)
	}

	targetPerm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		targetPerm = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(dir, ".opengrid-csv-*.tmp")
	if err != nil {
		return fmt.Errorf("csvio: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if utf8BOM {
		if _, err := tmp.Write(utf8BOMBytes); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("csvio: write bom: %w", err)
		}
	}
	if err := WriteFormatted(tmp, styles, sh, delimiter); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("csvio: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("csvio: close: %w", err)
	}
	if err := os.Chmod(tmpPath, targetPerm); err != nil {
		return fmt.Errorf("csvio: chmod: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("csvio: atomic rename: %w", err)
	}
	cleanup = false
	return nil
}

func isValidUTF8Prefix(b []byte) bool {
	if utf8.Valid(b) {
		return true
	}
	maxTrim := min(3, len(b))
	for trim := 1; trim <= maxTrim; trim++ {
		tail := b[len(b)-trim:]
		if isIncompleteUTF8Start(tail) {
			return utf8.Valid(b[:len(b)-trim])
		}
	}
	return false
}

func isIncompleteUTF8Start(tail []byte) bool {
	if len(tail) == 0 {
		return false
	}
	lead := tail[0]
	var expected int
	switch {
	case lead >= 0xC2 && lead <= 0xDF:
		expected = 2
	case lead >= 0xE0 && lead <= 0xEF:
		expected = 3
	case lead >= 0xF0 && lead <= 0xF4:
		expected = 4
	default:
		return false
	}
	if len(tail) >= expected {
		return false
	}
	for _, c := range tail[1:] {
		if c&0xC0 != 0x80 {
			return false
		}
	}
	return true
}

func detectDelimiter(sample string) rune {
	firstLine, _, _ := strings.Cut(sample, "\n")
	candidates := []rune{',', ';', '\t'}
	best := ','
	bestCount := 0
	for _, cand := range candidates {
		cnt := strings.Count(firstLine, string(cand))
		if cnt > bestCount {
			bestCount = cnt
			best = cand
		}
	}
	return best
}
