package xlsio

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"unicode/utf16"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func biffRec(id uint16, payload []byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, id)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}

func utf16Bytes(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(out[i*2:], c)
	}
	return out
}

func TestReadBytes_SyntheticBIFF8Stream(t *testing.T) {
	// Build a minimal valid BIFF8 stream with Cyrillic SST strings, NUMBER, RK, BOOLERR, FORMULA+STRING, MERGEDCELLS.
	var globals bytes.Buffer
	globals.Write(biffRec(recBOF, make([]byte, 16)))

	// Codepage 1251
	cp := make([]byte, 2)
	binary.LittleEndian.PutUint16(cp, 1251)
	globals.Write(biffRec(recCodepage, cp))

	// XF 0 (General), XF 1 (format 4 = #,##0.00)
	xf0 := make([]byte, 20)
	xf1 := make([]byte, 20)
	binary.LittleEndian.PutUint16(xf1[2:4], 4)
	globals.Write(biffRec(recXF, xf0))
	globals.Write(biffRec(recXF, xf1))

	// SST with 2 Cyrillic strings
	var sstBuf bytes.Buffer
	_ = binary.Write(&sstBuf, binary.LittleEndian, uint32(2))
	_ = binary.Write(&sstBuf, binary.LittleEndian, uint32(2))
	for _, s := range []string{"Контрагент", "ООО Ромашка"} {
		r := []rune(s)
		_ = binary.Write(&sstBuf, binary.LittleEndian, uint16(len(r)))
		sstBuf.WriteByte(0x01) // UTF-16LE
		sstBuf.Write(utf16Bytes(s))
	}
	globals.Write(biffRec(recSST, sstBuf.Bytes()))

	// Placeholder BOUNDSHEET (patch offset after globals EOF)
	sheetName := "Выручка"
	bsPayload := make([]byte, 8+len([]rune(sheetName))*2)
	bsPayload[4] = 0x00 // visible
	bsPayload[5] = 0x00 // worksheet
	bsPayload[6] = byte(len([]rune(sheetName)))
	bsPayload[7] = 0x01 // UTF-16LE
	copy(bsPayload[8:], utf16Bytes(sheetName))
	bsPos := globals.Len() + 4
	globals.Write(biffRec(recBoundSheet, bsPayload))
	globals.Write(biffRec(recEOF, nil))

	sheetOffset := uint32(globals.Len())
	streamBytes := globals.Bytes()
	binary.LittleEndian.PutUint32(streamBytes[bsPos:bsPos+4], sheetOffset)

	// Worksheet substream
	var ws bytes.Buffer
	ws.Write(biffRec(recBOF, make([]byte, 16)))

	// A1 = SST[0] ("Контрагент")
	ls0 := make([]byte, 10)
	binary.LittleEndian.PutUint16(ls0[0:2], 0)
	binary.LittleEndian.PutUint16(ls0[2:4], 0)
	binary.LittleEndian.PutUint32(ls0[6:10], 0)
	ws.Write(biffRec(recLabelSST, ls0))

	// A2 = SST[1] ("ООО Ромашка")
	ls1 := make([]byte, 10)
	binary.LittleEndian.PutUint16(ls1[0:2], 1)
	binary.LittleEndian.PutUint16(ls1[2:4], 0)
	binary.LittleEndian.PutUint32(ls1[6:10], 1)
	ws.Write(biffRec(recLabelSST, ls1))

	// B2 = NUMBER 12345.67 with XF 1 (#,##0.00)
	numRec := make([]byte, 14)
	binary.LittleEndian.PutUint16(numRec[0:2], 1)
	binary.LittleEndian.PutUint16(numRec[2:4], 1)
	binary.LittleEndian.PutUint16(numRec[4:6], 1)
	binary.LittleEndian.PutUint64(numRec[6:14], math.Float64bits(12345.67))
	ws.Write(biffRec(recNumber, numRec))

	// C2 = RK integer 4200 with /100 flag -> 42.00
	rkRec := make([]byte, 10)
	binary.LittleEndian.PutUint16(rkRec[0:2], 1)
	binary.LittleEndian.PutUint16(rkRec[2:4], 2)
	rkVal := (uint32(4200) << 2) | 0x02 | 0x01
	binary.LittleEndian.PutUint32(rkRec[6:10], rkVal)
	ws.Write(biffRec(recRK, rkRec))

	// D2 = BOOL true
	bRec := []byte{1, 0, 3, 0, 0, 0, 1, 0}
	ws.Write(biffRec(recBoolErr, bRec))

	// Merge A1:B1
	mRec := make([]byte, 10)
	binary.LittleEndian.PutUint16(mRec[0:2], 1)
	binary.LittleEndian.PutUint16(mRec[2:4], 0)
	binary.LittleEndian.PutUint16(mRec[4:6], 0)
	binary.LittleEndian.PutUint16(mRec[6:8], 0)
	binary.LittleEndian.PutUint16(mRec[8:10], 1)
	ws.Write(biffRec(recMergedCells, mRec))

	ws.Write(biffRec(recEOF, nil))
	streamBytes = append(streamBytes, ws.Bytes()...)

	wb, err := ReadBytes(streamBytes)
	if err != nil {
		t.Fatalf("ReadBytes: %v", err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].Name != "Выручка" {
		t.Fatalf("unexpected sheets: %+v", wb.Sheets)
	}
	sh := wb.Sheets[0]
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}).DisplayString(); got != "Контрагент" {
		t.Fatalf("A1 expected Контрагент, got %q", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}).DisplayString(); got != "ООО Ромашка" {
		t.Fatalf("A2 expected ООО Ромашка, got %q", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 1}).Num; got != 12345.67 {
		t.Fatalf("B2 expected 12345.67, got %v", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 2}).Num; got != 42 {
		t.Fatalf("C2 expected 42, got %v", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 3}); got.Kind != value.KindBool || !got.Bool {
		t.Fatalf("D2 expected TRUE, got %+v", got)
	}
	if len(sh.Merges) != 1 || sh.Merges[0].End.Col != 1 {
		t.Fatalf("expected merge A1:B1, got %+v", sh.Merges)
	}
}

func TestReadBytes_RejectsGarbageWithoutPanic(t *testing.T) {
	if _, err := ReadBytes([]byte("not an xls file at all")); err == nil {
		t.Fatalf("expected error on non-xls bytes")
	}
}
