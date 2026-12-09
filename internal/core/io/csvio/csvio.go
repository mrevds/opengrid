// Package csvio implements streaming CSV/TSV import and export with delimiter auto-detection.
package csvio

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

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
	if bom, err := br.Peek(3); err == nil && bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}

	// Auto-detect Windows-1251 (CP1251) when stream contains invalid UTF-8 bytes (e.g. 1C / Russian bank exports).
	var src io.Reader = br
	if probe, _ := br.Peek(4096); len(probe) > 0 && !utf8.Valid(probe) {
		src = charmap.Windows1251.NewDecoder().Reader(br)
		br = bufio.NewReaderSize(src, 64*1024)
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
			parsed := value.ParseUserInput(raw)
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
			v := sh.ValueAt(coord.CellRef{Row: r, Col: int32(c)})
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
