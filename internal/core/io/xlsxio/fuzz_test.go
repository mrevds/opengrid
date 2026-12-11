package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// FuzzReadXLSXBytes verifies that reading arbitrary or malformed bytes as .xlsx never panics.
func FuzzReadXLSXBytes(f *testing.F) {
	// Seed 1: empty & garbage
	f.Add([]byte{})
	f.Add([]byte("PK\x03\x04corrupt-zip-data"))
	f.Add([]byte("<xml><not-a-zip/></xml>"))

	// Seed 2: valid minimal workbook archive
	wb := workbook.New()
	wb.Sheets[0].Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Тест"))
	wb.Sheets[0].Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(42))
	var validBuf bytes.Buffer
	if err := Write(&validBuf, wb); err == nil {
		f.Add(validBuf.Bytes())
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2*1024*1024 {
			return
		}
		_, _ = Read(bytes.NewReader(data))
	})
}
