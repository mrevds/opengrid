// Package bigdata provides streaming columnar loaders and analytical helpers
// for large CSV and Apache Parquet datasets (10M+ rows) stored outside SparseGrid.
package bigdata

import (
	"bufio"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"

	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

type colState uint8

const (
	colUnknown colState = iota
	colNumber
	colBool
	colString
)

// LoadCSV streams a CSV reader directly into a columnar BigDataTable without row limits.
// Columns start with dynamic type inference and promote in-place to "string" if mixed types appear.
func LoadCSV(r io.Reader, sourcePath string) (*workbook.BigDataTable, error) {
	if r == nil {
		return nil, errors.New("bigdata: nil csv reader")
	}

	br := bufio.NewReaderSize(r, 64*1024)
	if bom, err := br.Peek(3); err == nil && len(bom) == 3 && bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF {
		_, _ = br.Discard(3)
	}

	cr := csv.NewReader(br)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	hdrRec, err := cr.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("bigdata: empty csv")
		}
		return nil, fmt.Errorf("bigdata: read csv header: %w", err)
	}
	if len(hdrRec) == 0 {
		return nil, errors.New("bigdata: empty csv header")
	}

	cols := make([]workbook.BigDataColumn, len(hdrRec))
	states := make([]colState, len(hdrRec))
	for i, h := range hdrRec {
		if i == 0 {
			h = strings.TrimPrefix(h, "\ufeff")
		}
		cols[i] = workbook.BigDataColumn{Name: h}
	}

	var rowCount int64
	for {
		rec, readErr := cr.Read()
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, fmt.Errorf("bigdata: read csv row %d: %w", rowCount+1, readErr)
		}

		// Extend columns if a data row has more fields than the header row.
		for len(cols) < len(rec) {
			extraIdx := len(cols)
			var nulls []bool
			if rowCount > 0 {
				nulls = make([]bool, rowCount)
				for i := range nulls {
					nulls[i] = true
				}
			}
			cols = append(cols, workbook.BigDataColumn{
				Name:  fmt.Sprintf("Column%d", extraIdx+1),
				Nulls: nulls,
			})
			states = append(states, colUnknown)
		}

		for c := range cols {
			if c >= len(rec) || rec[c] == "" {
				appendNull(&cols[c], states[c], rowCount)
				continue
			}

			raw := rec[c]
			if states[c] == colString {
				appendString(&cols[c], raw)
				continue
			}

			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				promoteToString(&cols[c], states[c], rowCount)
				states[c] = colString
				appendString(&cols[c], raw)
				continue
			}

			if b, ok := parseCSVBool(trimmed); ok {
				switch states[c] {
				case colUnknown:
					cols[c].Kind = "bool"
					cols[c].Bools = make([]bool, rowCount+1)
					cols[c].Bools[rowCount] = b
					if cols[c].Nulls != nil {
						cols[c].Nulls = append(cols[c].Nulls, false)
					}
					states[c] = colBool
				case colBool:
					cols[c].Bools = append(cols[c].Bools, b)
					if cols[c].Nulls != nil {
						cols[c].Nulls = append(cols[c].Nulls, false)
					}
				default:
					promoteToString(&cols[c], states[c], rowCount)
					states[c] = colString
					appendString(&cols[c], raw)
				}
				continue
			}

			if n, ok := parseCSVNumber(trimmed); ok {
				switch states[c] {
				case colUnknown:
					cols[c].Kind = "number"
					cols[c].Nums = make([]float64, rowCount+1)
					cols[c].Nums[rowCount] = n
					if cols[c].Nulls != nil {
						cols[c].Nulls = append(cols[c].Nulls, false)
					}
					states[c] = colNumber
				case colNumber:
					cols[c].Nums = append(cols[c].Nums, n)
					if cols[c].Nulls != nil {
						cols[c].Nulls = append(cols[c].Nulls, false)
					}
				default:
					promoteToString(&cols[c], states[c], rowCount)
					states[c] = colString
					appendString(&cols[c], raw)
				}
				continue
			}

			if states[c] == colUnknown {
				cols[c].Kind = "string"
				cols[c].Strs = make([]string, rowCount+1)
				cols[c].Strs[rowCount] = raw
				if cols[c].Nulls != nil {
					cols[c].Nulls = append(cols[c].Nulls, false)
				}
				states[c] = colString
			} else {
				promoteToString(&cols[c], states[c], rowCount)
				states[c] = colString
				appendString(&cols[c], raw)
			}
		}

		rowCount++
	}

	for i := range cols {
		if states[i] == colUnknown {
			cols[i].Kind = "string"
		}
	}

	return &workbook.BigDataTable{
		SourcePath: sourcePath,
		Format:     "csv",
		RowCount:   rowCount,
		Columns:    cols,
	}, nil
}

func appendNull(col *workbook.BigDataColumn, st colState, rowCount int64) {
	if col.Nulls == nil {
		col.Nulls = make([]bool, rowCount+1)
	} else {
		col.Nulls = append(col.Nulls, false)
	}
	col.Nulls[rowCount] = true

	switch st {
	case colNumber:
		col.Nums = append(col.Nums, 0)
	case colBool:
		col.Bools = append(col.Bools, false)
	case colString:
		col.Strs = append(col.Strs, "")
	}
}

func appendString(col *workbook.BigDataColumn, s string) {
	col.Strs = append(col.Strs, s)
	if col.Nulls != nil {
		col.Nulls = append(col.Nulls, false)
	}
}

func promoteToString(col *workbook.BigDataColumn, st colState, rowCount int64) {
	strs := make([]string, rowCount)
	switch st {
	case colNumber:
		for i := int64(0); i < rowCount; i++ {
			if col.Nulls == nil || !col.Nulls[i] {
				strs[i] = strconv.FormatFloat(col.Nums[i], 'g', 15, 64)
			}
		}
		col.Nums = nil
	case colBool:
		for i := int64(0); i < rowCount; i++ {
			if col.Nulls == nil || !col.Nulls[i] {
				if col.Bools[i] {
					strs[i] = "TRUE"
				} else {
					strs[i] = "FALSE"
				}
			}
		}
		col.Bools = nil
	}
	col.Strs = strs
	col.Kind = "string"
}

func parseCSVBool(s string) (bool, bool) {
	if strings.EqualFold(s, "true") {
		return true, true
	}
	if strings.EqualFold(s, "false") {
		return false, true
	}
	return false, false
}

func parseCSVNumber(s string) (float64, bool) {
	if s == "" || isPreservedDigitString(s) {
		return 0, false
	}
	// Reject Go's underscore separators and NaN/Inf literals so identifiers/text stay strings.
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '_' || ch == 'n' || ch == 'N' || ch == 'i' || ch == 'I' {
			return 0, false
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f == 0 {
		f = 0
	}
	return f, true
}

func isPreservedDigitString(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	if len(s) > 1 && s[0] == '0' {
		return true
	}
	return len(s) > 15
}

// LoadParquet streams an Apache Parquet source directly into a columnar BigDataTable without row/cell caps.
func LoadParquet(r io.ReaderAt, size int64, sourcePath string) (*workbook.BigDataTable, error) {
	if r == nil || size <= 0 {
		return nil, errors.New("bigdata: empty parquet data")
	}

	f, err := parquet.OpenFile(r, size)
	if err != nil {
		return nil, fmt.Errorf("bigdata: not valid parquet: %w", err)
	}
	schema := f.Schema()
	if schema == nil {
		return nil, errors.New("bigdata: parquet file has no schema")
	}
	colPaths := schema.Columns()
	if len(colPaths) == 0 {
		return nil, errors.New("bigdata: parquet schema has no columns")
	}

	numCols := len(colPaths)
	cols := make([]workbook.BigDataColumn, numCols)
	colTypes := make([]parquet.Type, numCols)

	capRows := 0
	if nr := f.NumRows(); nr > 0 && nr <= int64(math.MaxInt32) {
		capRows = int(nr)
	}

	for i, path := range colPaths {
		name := strings.Join(path, ".")
		var pt parquet.Type
		if lc, ok := schema.Lookup(path...); ok && lc.Node != nil {
			pt = lc.Node.Type()
		}
		colTypes[i] = pt
		kind := parquetColumnKind(pt)
		col := workbook.BigDataColumn{
			Name: name,
			Kind: kind,
		}
		if capRows > 0 {
			switch kind {
			case "number":
				col.Nums = make([]float64, 0, capRows)
			case "bool":
				col.Bools = make([]bool, 0, capRows)
			default:
				col.Strs = make([]string, 0, capRows)
			}
		}
		cols[i] = col
	}

	var rowCount int64
	seen := make([]bool, numCols)
	buf := make([]parquet.Row, 256)

	for _, rg := range f.RowGroups() {
		rr := rg.Rows()
		for {
			n, readErr := rr.ReadRows(buf)
			for i := 0; i < n; i++ {
				clear(seen)
				for c := range cols {
					switch cols[c].Kind {
					case "number":
						cols[c].Nums = append(cols[c].Nums, 0)
					case "bool":
						cols[c].Bools = append(cols[c].Bools, false)
					default:
						cols[c].Strs = append(cols[c].Strs, "")
					}
					if cols[c].Nulls != nil {
						cols[c].Nulls = append(cols[c].Nulls, false)
					}
				}

				rowIdx := rowCount
				buf[i].Range(func(colIdx int, colVals []parquet.Value) bool {
					if colIdx < 0 || colIdx >= numCols {
						return true
					}
					seen[colIdx] = true
					assignParquetCell(&cols[colIdx], colTypes[colIdx], rowIdx, colVals)
					return true
				})

				for c := range cols {
					if !seen[c] {
						markNull(&cols[c], rowIdx)
					}
				}
				rowCount++
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					break
				}
				_ = rr.Close()
				return nil, fmt.Errorf("bigdata: read parquet rows: %w", readErr)
			}
			if n == 0 {
				break
			}
		}
		if err := rr.Close(); err != nil {
			return nil, fmt.Errorf("bigdata: close parquet row reader: %w", err)
		}
	}

	return &workbook.BigDataTable{
		SourcePath: sourcePath,
		Format:     "parquet",
		RowCount:   rowCount,
		Columns:    cols,
	}, nil
}

func parquetColumnKind(pt parquet.Type) string {
	if pt == nil {
		return "string"
	}
	if lt := pt.LogicalType(); lt != nil && lt.Value != nil {
		switch lt.Value.(type) {
		case *format.IntType, *format.DecimalType, *format.Float16Type:
			return "number"
		case *format.StringType, *format.EnumType, *format.JsonType,
			*format.DateType, *format.TimeType, *format.TimestampType,
			*format.UUIDType, *format.NullType:
			return "string"
		}
	}
	switch pt.Kind() {
	case parquet.Int32, parquet.Int64, parquet.Float, parquet.Double:
		return "number"
	case parquet.Boolean:
		return "bool"
	default:
		return "string"
	}
}

func markNull(col *workbook.BigDataColumn, rowIdx int64) {
	if col.Nulls == nil {
		col.Nulls = make([]bool, rowIdx+1)
	}
	col.Nulls[rowIdx] = true
}

func assignParquetCell(col *workbook.BigDataColumn, pt parquet.Type, rowIdx int64, vals []parquet.Value) {
	if len(vals) == 0 {
		markNull(col, rowIdx)
		return
	}
	if len(vals) == 1 {
		v := vals[0]
		if v.IsNull() {
			markNull(col, rowIdx)
			return
		}
		switch col.Kind {
		case "number":
			num, ok := parquetValueToNumber(v, pt)
			if !ok {
				markNull(col, rowIdx)
				return
			}
			col.Nums[rowIdx] = num
		case "bool":
			col.Bools[rowIdx] = v.Boolean()
		default:
			col.Strs[rowIdx] = parquetValueToString(v, pt)
		}
		return
	}

	// Repeated values: store joined display string for string columns, or first non-null for typed columns.
	if col.Kind == "string" {
		parts := make([]string, 0, len(vals))
		for _, v := range vals {
			if v.IsNull() {
				continue
			}
			parts = append(parts, parquetValueToString(v, pt))
		}
		if len(parts) == 0 {
			markNull(col, rowIdx)
			return
		}
		col.Strs[rowIdx] = strings.Join(parts, "; ")
		return
	}

	for _, v := range vals {
		if v.IsNull() {
			continue
		}
		assignParquetCell(col, pt, rowIdx, []parquet.Value{v})
		return
	}
	markNull(col, rowIdx)
}

func parquetValueToNumber(v parquet.Value, colType parquet.Type) (float64, bool) {
	if colType != nil {
		if lt := colType.LogicalType(); lt != nil && lt.Value != nil {
			switch t := lt.Value.(type) {
			case *format.NullType:
				return 0, false
			case *format.DecimalType:
				f := parquetDecimalToFloat(v, colType.Kind(), int(t.Scale))
				return normalizeNumber(f)
			case *format.IntType:
				return normalizeNumber(parquetIntToFloat(v, t.BitWidth, t.IsSigned))
			case *format.Float16Type:
				b := v.ByteArray()
				if len(b) == 2 {
					return normalizeNumber(float16ToFloat64(binary.LittleEndian.Uint16(b)))
				}
			}
		}
	}
	switch v.Kind() {
	case parquet.Int32:
		return float64(v.Int32()), true
	case parquet.Int64:
		return float64(v.Int64()), true
	case parquet.Float:
		return normalizeNumber(float64(v.Float()))
	case parquet.Double:
		return normalizeNumber(v.Double())
	default:
		return 0, false
	}
}

func normalizeNumber(f float64) (float64, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f == 0 {
		f = 0
	}
	return f, true
}

func parquetValueToString(v parquet.Value, colType parquet.Type) string {
	if colType != nil {
		if lt := colType.LogicalType(); lt != nil && lt.Value != nil {
			switch t := lt.Value.(type) {
			case *format.StringType, *format.EnumType, *format.JsonType:
				return string(v.ByteArray())
			case *format.DateType:
				return time.Unix(int64(v.Int32())*86400, 0).UTC().Format("2006-01-02")
			case *format.TimeType:
				return formatParquetTime(v, colType.Kind(), t.Unit)
			case *format.TimestampType:
				return parquetTimestamp(v.Int64(), t.Unit).UTC().Format(time.RFC3339Nano)
			case *format.UUIDType:
				b := v.ByteArray()
				if len(b) == 16 {
					return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
				}
			}
		}
	}
	switch v.Kind() {
	case parquet.Boolean:
		if v.Boolean() {
			return "TRUE"
		}
		return "FALSE"
	case parquet.Int32:
		return strconv.FormatInt(int64(v.Int32()), 10)
	case parquet.Int64:
		return strconv.FormatInt(v.Int64(), 10)
	case parquet.Int96:
		return parquetInt96ToString(v)
	case parquet.Float:
		return strconv.FormatFloat(float64(v.Float()), 'g', 15, 64)
	case parquet.Double:
		return strconv.FormatFloat(v.Double(), 'g', 15, 64)
	case parquet.ByteArray, parquet.FixedLenByteArray:
		b := v.ByteArray()
		if utf8.Valid(b) {
			return string(b)
		}
		return hex.EncodeToString(b)
	default:
		return v.String()
	}
}

func parquetIntToFloat(v parquet.Value, bitWidth int8, signed bool) float64 {
	if signed {
		if bitWidth == 64 {
			return float64(v.Int64())
		}
		return float64(v.Int32())
	}
	switch bitWidth {
	case 8:
		return float64(uint8(v.Int32()))
	case 16:
		return float64(uint16(v.Int32()))
	case 32:
		return float64(v.Uint32())
	case 64:
		return float64(v.Uint64())
	default:
		return float64(v.Int64())
	}
}

func parquetDecimalToFloat(v parquet.Value, kind parquet.Kind, scale int) float64 {
	var unscaled *big.Int
	switch kind {
	case parquet.Int32:
		unscaled = big.NewInt(int64(v.Int32()))
	case parquet.Int64:
		unscaled = big.NewInt(v.Int64())
	case parquet.ByteArray, parquet.FixedLenByteArray:
		b := v.ByteArray()
		if len(b) == 0 {
			return 0
		}
		unscaled = new(big.Int).SetBytes(b)
		if b[0]&0x80 != 0 {
			mod := new(big.Int).Lsh(big.NewInt(1), uint(len(b)*8))
			unscaled.Sub(unscaled, mod)
		}
	default:
		return 0
	}
	if scale == 0 {
		f, _ := new(big.Float).SetInt(unscaled).Float64()
		return f
	}
	if scale > 0 {
		pow10 := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
		f, _ := new(big.Rat).SetFrac(unscaled, pow10).Float64()
		return f
	}
	pow10 := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil)
	scaled := new(big.Int).Mul(unscaled, pow10)
	f, _ := new(big.Float).SetInt(scaled).Float64()
	return f
}

func parquetTimestamp(raw int64, unit format.TimeUnit) time.Time {
	switch unit.Value.(type) {
	case *format.MilliSeconds:
		return time.UnixMilli(raw)
	case *format.MicroSeconds:
		return time.UnixMicro(raw)
	case *format.NanoSeconds:
		return time.Unix(0, raw)
	default:
		return time.Unix(0, raw)
	}
}

func formatParquetTime(v parquet.Value, kind parquet.Kind, unit format.TimeUnit) string {
	var d time.Duration
	if kind == parquet.Int32 {
		d = time.Duration(v.Int32()) * time.Millisecond
	} else {
		raw := v.Int64()
		switch unit.Value.(type) {
		case *format.MilliSeconds:
			d = time.Duration(raw) * time.Millisecond
		case *format.MicroSeconds:
			d = time.Duration(raw) * time.Microsecond
		case *format.NanoSeconds:
			d = time.Duration(raw) * time.Nanosecond
		default:
			d = time.Duration(raw) * time.Microsecond
		}
	}
	return time.Unix(0, 0).UTC().Add(d).Format("15:04:05.999999999")
}

func parquetInt96ToString(v parquet.Value) string {
	i96 := v.Int96()
	julianDay := int64(i96[2])
	nanos := int64(uint64(i96[0]) | (uint64(i96[1]) << 32))
	if julianDay >= 2415021 && julianDay <= 2524594 && nanos >= 0 && nanos < int64(24*time.Hour) {
		return time.Unix((julianDay-2440588)*86400, nanos).UTC().Format(time.RFC3339Nano)
	}
	return i96.String()
}

func float16ToFloat64(h uint16) float64 {
	sign := uint32(h>>15) << 31
	exp := uint32(h>>10) & 0x1f
	mant := uint32(h) & 0x3ff
	switch exp {
	case 0:
		if mant == 0 {
			return float64(math.Float32frombits(sign))
		}
		f := float64(mant) / float64(1<<10) * math.Exp2(-14)
		if sign != 0 {
			return -f
		}
		return f
	case 0x1f:
		if mant == 0 {
			if sign != 0 {
				return math.Inf(-1)
			}
			return math.Inf(1)
		}
		return math.NaN()
	default:
		bits := sign | ((exp + 112) << 23) | (mant << 13)
		return float64(math.Float32frombits(bits))
	}
}

// Filter applies a columnar filter to tbl and returns the visible row count.
func Filter(tbl *workbook.BigDataTable, colIdx int, op, val string) int64 {
	if tbl == nil {
		return 0
	}
	return tbl.ApplyFilter(colIdx, op, val)
}

// Pivot computes a grouped summary table across visible rows of tbl.
func Pivot(tbl *workbook.BigDataTable, groupCol, valCol int, agg string) ([]string, [][]value.Value, error) {
	if tbl == nil {
		return nil, nil, errors.New("bigdata: nil table")
	}
	return tbl.Aggregate(groupCol, valCol, agg)
}
