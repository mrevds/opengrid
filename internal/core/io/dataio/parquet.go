package dataio

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"

	"opengrid/internal/core/value"
)

// ParseParquet reads an Apache Parquet payload from data and returns its leaf column
// headers and typed cell rows.
func ParseParquet(data []byte) (headers []string, rows [][]value.Value, err error) {
	if len(data) == 0 {
		return nil, nil, errors.New("empty parquet data")
	}
	f, err := parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("not valid parquet: %w", err)
	}
	schema := f.Schema()
	if schema == nil {
		return nil, nil, errors.New("parquet file has no schema")
	}
	colPaths := schema.Columns()
	if len(colPaths) == 0 {
		return nil, nil, errors.New("parquet schema has no columns")
	}

	numCols := len(colPaths)
	headers = make([]string, numCols)
	colTypes := make([]parquet.Type, numCols)
	for i, path := range colPaths {
		headers[i] = strings.Join(path, ".")
		if lc, ok := schema.Lookup(path...); ok && lc.Node != nil {
			idx := lc.ColumnIndex
			if idx >= 0 && idx < numCols {
				colTypes[idx] = lc.Node.Type()
			}
		}
	}

	if numRows := f.NumRows(); numRows > 0 {
		if numRows > int64(MaxCells/numCols) {
			return nil, nil, fmt.Errorf("too much data: more than %d cells", MaxCells)
		}
		rows = make([][]value.Value, 0, int(numRows))
	}

	totalCells := 0
	buf := make([]parquet.Row, 256)
	for _, rg := range f.RowGroups() {
		rr := rg.Rows()
		for {
			n, readErr := rr.ReadRows(buf)
			for i := 0; i < n; i++ {
				row := make([]value.Value, numCols)
				for c := range row {
					row[c] = value.Empty()
				}
				buf[i].Range(func(colIdx int, colVals []parquet.Value) bool {
					if colIdx < 0 || colIdx >= numCols {
						return false
					}
					row[colIdx] = parquetColumnValuesToCell(colVals, colTypes[colIdx])
					return true
				})
				totalCells += numCols
				if totalCells > MaxCells {
					_ = rr.Close()
					return nil, nil, fmt.Errorf("too much data: more than %d cells", MaxCells)
				}
				rows = append(rows, row)
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					break
				}
				_ = rr.Close()
				return nil, nil, fmt.Errorf("read parquet rows: %w", readErr)
			}
			if n == 0 {
				break
			}
		}
		if err := rr.Close(); err != nil {
			return nil, nil, fmt.Errorf("close parquet row reader: %w", err)
		}
	}
	return headers, rows, nil
}

func parquetColumnValuesToCell(vals []parquet.Value, colType parquet.Type) value.Value {
	if len(vals) == 0 {
		return value.Empty()
	}
	if len(vals) == 1 {
		return parquetValueToCell(vals[0], colType)
	}
	parts := make([]string, 0, len(vals))
	hasNonNull := false
	for _, v := range vals {
		if v.IsNull() {
			continue
		}
		hasNonNull = true
		parts = append(parts, parquetValueToCell(v, colType).DisplayString())
	}
	if !hasNonNull {
		return value.Empty()
	}
	return value.String(strings.Join(parts, "; "))
}

func parquetValueToCell(v parquet.Value, colType parquet.Type) value.Value {
	if v.IsNull() {
		return value.Empty()
	}

	if colType != nil {
		if lt := colType.LogicalType(); lt != nil && lt.Value != nil {
			switch t := lt.Value.(type) {
			case *format.NullType:
				return value.Empty()
			case *format.StringType, *format.EnumType, *format.JsonType:
				return value.String(string(v.ByteArray()))
			case *format.DecimalType:
				return parquetDecimalToValue(v, colType.Kind(), int(t.Scale))
			case *format.DateType:
				d := time.Unix(int64(v.Int32())*86400, 0).UTC()
				return value.String(d.Format("2006-01-02"))
			case *format.TimeType:
				return value.String(formatParquetTime(v, colType.Kind(), t.Unit))
			case *format.TimestampType:
				return value.String(parquetTimestamp(v.Int64(), t.Unit).UTC().Format(time.RFC3339Nano))
			case *format.IntType:
				return parquetIntToValue(v, t.BitWidth, t.IsSigned)
			case *format.UUIDType:
				b := v.ByteArray()
				if len(b) == 16 {
					return value.String(fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
				}
			case *format.Float16Type:
				b := v.ByteArray()
				if len(b) == 2 {
					return value.Number(float16ToFloat64(binary.LittleEndian.Uint16(b)))
				}
			}
		}
	}

	switch v.Kind() {
	case parquet.Boolean:
		return value.Bool(v.Boolean())
	case parquet.Int32:
		return value.Number(float64(v.Int32()))
	case parquet.Int64:
		return value.Number(float64(v.Int64()))
	case parquet.Int96:
		return parquetInt96ToValue(v)
	case parquet.Float:
		return value.Number(float64(v.Float()))
	case parquet.Double:
		return value.Number(v.Double())
	case parquet.ByteArray, parquet.FixedLenByteArray:
		b := v.ByteArray()
		if utf8.Valid(b) {
			return value.String(string(b))
		}
		return value.String(hex.EncodeToString(b))
	default:
		return value.String(v.String())
	}
}

func parquetIntToValue(v parquet.Value, bitWidth int8, signed bool) value.Value {
	if signed {
		if bitWidth == 64 {
			return value.Number(float64(v.Int64()))
		}
		return value.Number(float64(v.Int32()))
	}
	switch bitWidth {
	case 8:
		return value.Number(float64(uint8(v.Int32())))
	case 16:
		return value.Number(float64(uint16(v.Int32())))
	case 32:
		return value.Number(float64(v.Uint32()))
	case 64:
		return value.Number(float64(v.Uint64()))
	default:
		return value.Number(float64(v.Int64()))
	}
}

func parquetDecimalToValue(v parquet.Value, kind parquet.Kind, scale int) value.Value {
	var unscaled *big.Int
	switch kind {
	case parquet.Int32:
		unscaled = big.NewInt(int64(v.Int32()))
	case parquet.Int64:
		unscaled = big.NewInt(v.Int64())
	case parquet.ByteArray, parquet.FixedLenByteArray:
		b := v.ByteArray()
		if len(b) == 0 {
			return value.Number(0)
		}
		unscaled = new(big.Int).SetBytes(b)
		if b[0]&0x80 != 0 {
			mod := new(big.Int).Lsh(big.NewInt(1), uint(len(b)*8))
			unscaled.Sub(unscaled, mod)
		}
	default:
		return value.Number(0)
	}

	if scale == 0 {
		f, _ := new(big.Float).SetInt(unscaled).Float64()
		return value.Number(f)
	}
	if scale > 0 {
		pow10 := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
		f, _ := new(big.Rat).SetFrac(unscaled, pow10).Float64()
		return value.Number(f)
	}
	pow10 := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil)
	scaled := new(big.Int).Mul(unscaled, pow10)
	f, _ := new(big.Float).SetInt(scaled).Float64()
	return value.Number(f)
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

func parquetInt96ToValue(v parquet.Value) value.Value {
	i96 := v.Int96()
	julianDay := int64(i96[2])
	nanos := int64(uint64(i96[0]) | (uint64(i96[1]) << 32))
	// Julian day 2440588 is 1970-01-01; accept plausible dates ~1900..2200.
	if julianDay >= 2415021 && julianDay <= 2524594 && nanos >= 0 && nanos < int64(24*time.Hour) {
		t := time.Unix((julianDay-2440588)*86400, nanos).UTC()
		return value.String(t.Format(time.RFC3339Nano))
	}
	return value.String(i96.String())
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
		// Subnormal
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
