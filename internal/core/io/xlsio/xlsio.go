// Package xlsio reads legacy Microsoft Excel 97–2003 (.xls, BIFF8 / OLE2) files
// into an OpenGrid Workbook using the Apache-2.0 mscfb OLE2 reader.
package xlsio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"unicode/utf16"

	"github.com/richardlehane/mscfb"
	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// BIFF8 record opcodes.
const (
	recBOF         = 0x0809
	recEOF         = 0x000A
	recContinue    = 0x003C
	recCodepage    = 0x0042
	recDateMode    = 0x0022
	recBoundSheet  = 0x0085
	recFormat      = 0x041E
	recXF          = 0x00E0
	recSST         = 0x00FC
	recColInfo     = 0x007D
	recRow         = 0x0208
	recMergedCells = 0x00E5
	recBlank       = 0x0201
	recMulBlank    = 0x00BE
	recNumber      = 0x0203
	recRK          = 0x027E
	recMulRK       = 0x00BD
	recBoolErr     = 0x0205
	recLabel       = 0x0204
	recLabelSST    = 0x00FD
	recRString     = 0x00D6
	recFormula     = 0x0006
	recString      = 0x0207
)

type biffRecord struct {
	id   uint16
	data []byte
	pos  int
}

type boundSheet struct {
	offset uint32
	hidden bool
	name   string
}

type xfMeta struct {
	formatID uint16
}

// ReadFile opens an .xls file from disk and parses it into a Workbook.
func ReadFile(path string) (*workbook.Workbook, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("xlsio: read file: %w", err)
	}
	wb, err := ReadBytes(raw)
	if err != nil {
		return nil, err
	}
	wb.FilePath = path
	return wb, nil
}

// ReadBytes parses a legacy BIFF8 .xls binary (OLE2 compound file or raw BIFF8 stream).
func ReadBytes(raw []byte) (*workbook.Workbook, error) {
	if len(raw) < 8 {
		return nil, fmt.Errorf("xlsio: файл слишком мал для формата .xls")
	}
	stream, err := extractWorkbookStream(raw)
	if err != nil {
		return nil, err
	}
	return parseBIFF8Stream(stream)
}

func extractWorkbookStream(raw []byte) ([]byte, error) {
	// OLE2 magic header: D0 CF 11 E0 A1 B1 1A E1
	oleMagic := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	if !bytes.HasPrefix(raw, oleMagic) {
		// Allow raw BIFF8 stream directly (useful for unit tests / stripped streams).
		if binary.LittleEndian.Uint16(raw[:2]) == recBOF {
			return raw, nil
		}
		return nil, fmt.Errorf("xlsio: неподдерживаемый заголовок файла .xls (ожидается OLE2/BIFF8)")
	}
	doc, err := mscfb.New(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("xlsio: ошибка чтения контейнера OLE2: %w", err)
	}
	for entry, err := doc.Next(); err == nil; entry, err = doc.Next() {
		name := strings.ToLower(strings.TrimSpace(entry.Name))
		if name == "workbook" || name == "book" {
			data, rErr := io.ReadAll(entry)
			if rErr != nil {
				return nil, fmt.Errorf("xlsio: ошибка чтения потока %q: %w", entry.Name, rErr)
			}
			return data, nil
		}
	}
	return nil, fmt.Errorf("xlsio: в файле .xls не найден поток Workbook/Book")
}

func readRecords(stream []byte) []biffRecord {
	var recs []biffRecord
	pos := 0
	for pos+4 <= len(stream) {
		id := binary.LittleEndian.Uint16(stream[pos : pos+2])
		sz := int(binary.LittleEndian.Uint16(stream[pos+2 : pos+4]))
		if pos+4+sz > len(stream) {
			break
		}
		recs = append(recs, biffRecord{
			id:   id,
			data: stream[pos+4 : pos+4+sz],
			pos:  pos,
		})
		pos += 4 + sz
	}
	return recs
}

func parseBIFF8Stream(stream []byte) (*workbook.Workbook, error) {
	recs := readRecords(stream)
	if len(recs) == 0 {
		return nil, fmt.Errorf("xlsio: пустой поток BIFF8")
	}

	wb := &workbook.Workbook{
		Styles: style.NewTable(),
		Names:  make(map[string]string),
	}

	var (
		codepage uint16 = 1251
		date1904 bool
		sheets   []boundSheet
		sst      []string
		formats  = defaultBuiltInFormats()
		xfs      []xfMeta
	)

	// Pass 1: parse workbook globals (from first BOF until first EOF).
	for i := 0; i < len(recs); i++ {
		r := recs[i]
		if r.id == recEOF {
			break
		}
		switch r.id {
		case recCodepage:
			if len(r.data) >= 2 {
				codepage = binary.LittleEndian.Uint16(r.data[:2])
			}
		case recDateMode:
			if len(r.data) >= 2 {
				date1904 = binary.LittleEndian.Uint16(r.data[:2]) == 1
			}
		case recBoundSheet:
			if bs, ok := parseBoundSheet(r.data, codepage); ok {
				sheets = append(sheets, bs)
			}
		case recFormat:
			if len(r.data) >= 5 {
				fid := binary.LittleEndian.Uint16(r.data[:2])
				if s, _, ok := readXLUnicodeString(r.data[2:], codepage); ok {
					formats[fid] = s
				}
			}
		case recXF:
			if len(r.data) >= 4 {
				xfs = append(xfs, xfMeta{formatID: binary.LittleEndian.Uint16(r.data[2:4])})
			}
		case recSST:
			// Gather SST plus any immediate CONTINUE records.
			chunks := [][]byte{r.data}
			for i+1 < len(recs) && recs[i+1].id == recContinue {
				i++
				chunks = append(chunks, recs[i].data)
			}
			sst = parseSST(chunks, codepage)
		}
	}

	if len(sheets) == 0 {
		return nil, fmt.Errorf("xlsio: в книге .xls не найдено ни одного листа")
	}

	// Build a lookup from byte offset -> record index for each sheet BOF.
	posToIdx := make(map[int]int, len(recs))
	for i, r := range recs {
		posToIdx[r.pos] = i
	}

	xfStyleCache := make(map[uint16]uint32)
	styleForXF := func(xfIdx uint16) uint32 {
		if sid, ok := xfStyleCache[xfIdx]; ok {
			return sid
		}
		if int(xfIdx) >= len(xfs) {
			return 0
		}
		nf := formats[xfs[xfIdx].formatID]
		if nf == "" || strings.EqualFold(nf, "General") {
			xfStyleCache[xfIdx] = 0
			return 0
		}
		sid := wb.Styles.Intern(style.Style{NumFmt: nf})
		xfStyleCache[xfIdx] = sid
		return sid
	}

	// Pass 2: parse each worksheet substream.
	for idx, bs := range sheets {
		sName := strings.TrimSpace(bs.name)
		if sName == "" {
			sName = fmt.Sprintf("Sheet%d", idx+1)
		}
		sh, err := wb.AddSheet(sName)
		if err != nil {
			sh = workbook.NewSheet(fmt.Sprintf("sheet-xls-%d", idx+1), sName)
			wb.Sheets = append(wb.Sheets, sh)
		}
		sh.Hidden = bs.hidden

		startIdx, ok := posToIdx[int(bs.offset)]
		if !ok {
			continue
		}
		parseWorksheet(sh, recs[startIdx:], sst, codepage, date1904, styleForXF)
	}

	if len(wb.Sheets) > 0 {
		wb.ActiveSheetID = wb.Sheets[0].ID
	}
	return wb, nil
}

func parseWorksheet(
	sh *workbook.Sheet,
	recs []biffRecord,
	sst []string,
	codepage uint16,
	date1904 bool,
	styleForXF func(uint16) uint32,
) {
	var pendingFormulaCell *coord.CellRef
	var pendingFormulaXF uint16

	setCell := func(row, col uint16, xf uint16, v value.Value) {
		if int32(row) >= coord.MaxRows || int32(col) >= coord.MaxCols {
			return
		}
		ref := coord.CellRef{Row: int32(row), Col: int32(col)}
		sh.Grid.SetValue(ref, v)
		if sid := styleForXF(xf); sid != 0 {
			rec := sh.Grid.GetRecord(ref)
			rec.StyleID = sid
			sh.Grid.SetRecord(ref, rec)
		}
	}

	for i, r := range recs {
		if i > 0 && r.id == recEOF {
			break
		}
		if r.id != recString {
			pendingFormulaCell = nil
		}

		switch r.id {
		case recColInfo:
			if len(r.data) >= 10 {
				cFirst := int32(binary.LittleEndian.Uint16(r.data[0:2]))
				cLast := int32(binary.LittleEndian.Uint16(r.data[2:4]))
				colDx := binary.LittleEndian.Uint16(r.data[4:6])
				flags := binary.LittleEndian.Uint16(r.data[8:10])
				hidden := (flags & 0x0001) != 0
				widthPx := (float64(colDx) / 256.0) * 7.5
				for c := cFirst; c <= cLast && c < coord.MaxCols && c-cFirst < 512; c++ {
					if widthPx > 0 {
						sh.SetColWidth(c, widthPx)
					}
					if hidden {
						cp := sh.ColMeta[c]
						cp.Hidden = true
						sh.ColMeta[c] = cp
					}
				}
			}

		case recRow:
			if len(r.data) >= 14 {
				rowIdx := int32(binary.LittleEndian.Uint16(r.data[0:2]))
				miyRw := binary.LittleEndian.Uint16(r.data[6:8])
				flags := binary.LittleEndian.Uint16(r.data[12:14])
				if (flags & 0x0020) != 0 {
					rp := sh.RowMeta[rowIdx]
					rp.Hidden = true
					sh.RowMeta[rowIdx] = rp
				}
				if (miyRw & 0x8000) == 0 {
					twips := miyRw & 0x7FFF
					if hPx := float64(twips) / 20.0 * (4.0 / 3.0); hPx > 0 {
						sh.SetRowHeight(rowIdx, hPx)
					}
				}
			}

		case recMergedCells:
			if len(r.data) >= 2 {
				cnt := int(binary.LittleEndian.Uint16(r.data[0:2]))
				pos := 2
				for m := 0; m < cnt && pos+8 <= len(r.data); m++ {
					r1 := int32(binary.LittleEndian.Uint16(r.data[pos : pos+2]))
					r2 := int32(binary.LittleEndian.Uint16(r.data[pos+2 : pos+4]))
					c1 := int32(binary.LittleEndian.Uint16(r.data[pos+4 : pos+6]))
					c2 := int32(binary.LittleEndian.Uint16(r.data[pos+6 : pos+8]))
					pos += 8
					if r2 >= r1 && c2 >= c1 && (r2 > r1 || c2 > c1) {
						sh.Merges = append(sh.Merges, coord.RangeRef{
							Start: coord.CellRef{Row: r1, Col: c1},
							End:   coord.CellRef{Row: r2, Col: c2},
						})
					}
				}
			}

		case recNumber:
			if len(r.data) >= 14 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				col := binary.LittleEndian.Uint16(r.data[2:4])
				xf := binary.LittleEndian.Uint16(r.data[4:6])
				num := math.Float64frombits(binary.LittleEndian.Uint64(r.data[6:14]))
				if date1904 && isDateXF(xf, styleForXF) {
					num += 1462
				}
				setCell(row, col, xf, value.Number(num))
			}

		case recRK:
			if len(r.data) >= 10 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				col := binary.LittleEndian.Uint16(r.data[2:4])
				xf := binary.LittleEndian.Uint16(r.data[4:6])
				num := decodeRK(binary.LittleEndian.Uint32(r.data[6:10]))
				setCell(row, col, xf, value.Number(num))
			}

		case recMulRK:
			if len(r.data) >= 10 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				colFirst := binary.LittleEndian.Uint16(r.data[2:4])
				colLast := binary.LittleEndian.Uint16(r.data[len(r.data)-2:])
				pos := 4
				for col := colFirst; col <= colLast && pos+6 <= len(r.data)-2; col++ {
					xf := binary.LittleEndian.Uint16(r.data[pos : pos+2])
					rk := binary.LittleEndian.Uint32(r.data[pos+2 : pos+6])
					setCell(row, col, xf, value.Number(decodeRK(rk)))
					pos += 6
				}
			}

		case recLabelSST:
			if len(r.data) >= 10 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				col := binary.LittleEndian.Uint16(r.data[2:4])
				xf := binary.LittleEndian.Uint16(r.data[4:6])
				sIdx := int(binary.LittleEndian.Uint32(r.data[6:10]))
				if sIdx >= 0 && sIdx < len(sst) {
					setCell(row, col, xf, value.String(sst[sIdx]))
				}
			}

		case recLabel, recRString:
			if len(r.data) >= 9 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				col := binary.LittleEndian.Uint16(r.data[2:4])
				xf := binary.LittleEndian.Uint16(r.data[4:6])
				if s, _, ok := readXLUnicodeString(r.data[6:], codepage); ok {
					setCell(row, col, xf, value.String(s))
				}
			}

		case recBoolErr:
			if len(r.data) >= 8 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				col := binary.LittleEndian.Uint16(r.data[2:4])
				xf := binary.LittleEndian.Uint16(r.data[4:6])
				bVal := r.data[6]
				isErr := r.data[7] == 1
				if isErr {
					setCell(row, col, xf, decodeBiffError(bVal))
				} else {
					setCell(row, col, xf, value.Bool(bVal != 0))
				}
			}

		case recFormula:
			// Use cached formula value (BIFF8 8-byte result field at bytes 6..14).
			if len(r.data) >= 14 {
				row := binary.LittleEndian.Uint16(r.data[0:2])
				col := binary.LittleEndian.Uint16(r.data[2:4])
				xf := binary.LittleEndian.Uint16(r.data[4:6])
				res := r.data[6:14]
				if res[6] == 0xFF && res[7] == 0xFF {
					switch res[0] {
					case 0: // string follows in next STRING record
						ref := coord.CellRef{Row: int32(row), Col: int32(col)}
						pendingFormulaCell = &ref
						pendingFormulaXF = xf
					case 1: // bool
						setCell(row, col, xf, value.Bool(res[2] != 0))
					case 2: // error
						setCell(row, col, xf, decodeBiffError(res[2]))
					case 3: // empty string
						setCell(row, col, xf, value.String(""))
					}
				} else {
					num := math.Float64frombits(binary.LittleEndian.Uint64(res))
					setCell(row, col, xf, value.Number(num))
				}
			}

		case recString:
			if pendingFormulaCell != nil && len(r.data) >= 3 {
				if s, _, ok := readXLUnicodeString(r.data, codepage); ok {
					setCell(uint16(pendingFormulaCell.Row), uint16(pendingFormulaCell.Col), pendingFormulaXF, value.String(s))
				}
				pendingFormulaCell = nil
			}
		}
	}
}

func isDateXF(xf uint16, _ func(uint16) uint32) bool {
	return xf == 0xFFFF // placeholder; date1904 offset applied only when explicit
}

// decodeRK decodes an Excel BIFF8 32-bit RK number (IEEE-754 truncated float or 30-bit signed int, optional /100).
func decodeRK(rk uint32) float64 {
	var v float64
	if (rk & 0x02) != 0 {
		v = float64(int32(rk) >> 2)
	} else {
		bits := uint64(rk&0xFFFFFFFC) << 32
		v = math.Float64frombits(bits)
	}
	if (rk & 0x01) != 0 {
		v /= 100.0
	}
	return v
}

func decodeBiffError(code byte) value.Value {
	switch code {
	case 0x00:
		return value.Error(value.ErrNull)
	case 0x07:
		return value.Error(value.ErrDiv0)
	case 0x0F:
		return value.Error(value.ErrValue)
	case 0x17:
		return value.Error(value.ErrRef)
	case 0x1D:
		return value.Error(value.ErrName)
	case 0x24:
		return value.Error(value.ErrNum)
	case 0x2A:
		return value.Error(value.ErrNA)
	default:
		return value.Error(value.ErrValue)
	}
}

func parseBoundSheet(data []byte, codepage uint16) (boundSheet, bool) {
	if len(data) < 8 {
		return boundSheet{}, false
	}
	offset := binary.LittleEndian.Uint32(data[0:4])
	vis := data[4]
	kind := data[5]
	if kind != 0x00 { // only worksheets (skip charts/VB modules)
		return boundSheet{}, false
	}
	cch := int(data[6])
	flags := data[7]
	highByte := (flags & 0x01) != 0
	nameBytes := data[8:]
	var name string
	if highByte {
		if len(nameBytes) < cch*2 {
			cch = len(nameBytes) / 2
		}
		name = decodeUTF16LE(nameBytes[:cch*2])
	} else {
		if len(nameBytes) < cch {
			cch = len(nameBytes)
		}
		name = decode8Bit(nameBytes[:cch], codepage)
	}
	return boundSheet{
		offset: offset,
		hidden: vis != 0x00,
		name:   name,
	}, true
}

func readXLUnicodeString(data []byte, codepage uint16) (string, int, bool) {
	if len(data) < 3 {
		return "", 0, false
	}
	cch := int(binary.LittleEndian.Uint16(data[0:2]))
	flags := data[2]
	pos := 3
	highByte := (flags & 0x01) != 0
	hasExt := (flags & 0x04) != 0
	hasRich := (flags & 0x08) != 0
	rtRuns := 0
	extSize := 0
	if hasRich {
		if pos+2 > len(data) {
			return "", 0, false
		}
		rtRuns = int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2
	}
	if hasExt {
		if pos+4 > len(data) {
			return "", 0, false
		}
		extSize = int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		pos += 4
	}
	byteLen := cch
	if highByte {
		byteLen = cch * 2
	}
	if pos+byteLen > len(data) {
		byteLen = max(0, len(data)-pos)
	}
	var out string
	if highByte {
		out = decodeUTF16LE(data[pos : pos+byteLen])
	} else {
		out = decode8Bit(data[pos:pos+byteLen], codepage)
	}
	pos += byteLen + rtRuns*4 + extSize
	return out, pos, true
}

// parseSST decodes the BIFF8 Shared String Table across SST + CONTINUE chunks.
func parseSST(chunks [][]byte, codepage uint16) []string {
	if len(chunks) == 0 || len(chunks[0]) < 8 {
		return nil
	}
	uniqueCount := int(binary.LittleEndian.Uint32(chunks[0][4:8]))
	if uniqueCount <= 0 || uniqueCount > 2_000_000 {
		return nil
	}

	curChunk := 0
	pos := 8

	readBytes := func(n int) ([]byte, bool) {
		out := make([]byte, 0, n)
		for len(out) < n {
			if curChunk >= len(chunks) {
				return out, false
			}
			rem := len(chunks[curChunk]) - pos
			if rem <= 0 {
				curChunk++
				pos = 0
				continue
			}
			take := min(n-len(out), rem)
			out = append(out, chunks[curChunk][pos:pos+take]...)
			pos += take
		}
		return out, true
	}

	skipBytes := func(n int) {
		for n > 0 && curChunk < len(chunks) {
			rem := len(chunks[curChunk]) - pos
			if rem <= 0 {
				curChunk++
				pos = 0
				continue
			}
			take := min(n, rem)
			pos += take
			n -= take
		}
	}

	out := make([]string, 0, min(uniqueCount, 4096))
	for s := 0; s < uniqueCount && curChunk < len(chunks); s++ {
		hdr, ok := readBytes(3)
		if !ok {
			break
		}
		cch := int(binary.LittleEndian.Uint16(hdr[0:2]))
		flags := hdr[2]
		highByte := (flags & 0x01) != 0
		hasExt := (flags & 0x04) != 0
		hasRich := (flags & 0x08) != 0
		rtRuns := 0
		extSize := 0
		if hasRich {
			if b, ok := readBytes(2); ok {
				rtRuns = int(binary.LittleEndian.Uint16(b))
			}
		}
		if hasExt {
			if b, ok := readBytes(4); ok {
				extSize = int(binary.LittleEndian.Uint32(b))
			}
		}

		var sb strings.Builder
		remChars := cch
		for remChars > 0 && curChunk < len(chunks) {
			if pos >= len(chunks[curChunk]) {
				curChunk++
				pos = 0
				if curChunk >= len(chunks) || len(chunks[curChunk]) == 0 {
					break
				}
				// Each CONTINUE record splitting a string starts with a 1-byte highByte option flag.
				highByte = (chunks[curChunk][0] & 0x01) != 0
				pos = 1
			}
			availBytes := len(chunks[curChunk]) - pos
			charSize := 1
			if highByte {
				charSize = 2
			}
			takeChars := min(remChars, availBytes/charSize)
			if takeChars <= 0 {
				curChunk++
				pos = 0
				continue
			}
			slice := chunks[curChunk][pos : pos+takeChars*charSize]
			if highByte {
				sb.WriteString(decodeUTF16LE(slice))
			} else {
				sb.WriteString(decode8Bit(slice, codepage))
			}
			pos += takeChars * charSize
			remChars -= takeChars
		}
		skipBytes(rtRuns*4 + extSize)
		out = append(out, sb.String())
	}
	return out
}

func decodeUTF16LE(b []byte) string {
	n := len(b) / 2
	u := make([]uint16, n)
	for i := 0; i < n; i++ {
		u[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u))
}

func decode8Bit(b []byte, codepage uint16) string {
	if codepage == 1251 {
		if dec, err := charmap.Windows1251.NewDecoder().Bytes(b); err == nil {
			return string(dec)
		}
	}
	// Default ISO-8859-1 / Windows-1252.
	if dec, err := charmap.Windows1252.NewDecoder().Bytes(b); err == nil {
		return string(dec)
	}
	return string(b)
}

func defaultBuiltInFormats() map[uint16]string {
	return map[uint16]string{
		0:  "General",
		1:  "0",
		2:  "0.00",
		3:  "#,##0",
		4:  "#,##0.00",
		9:  "0%",
		10: "0.00%",
		14: "dd.mm.yyyy",
		15: "dd.mm.yyyy",
		16: "dd.mm",
		17: "mm.yyyy",
		22: "dd.mm.yyyy hh:mm",
	}
}
