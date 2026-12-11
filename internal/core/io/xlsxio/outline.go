package xlsxio

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

const maxOutlineLevel = 7

type outlinePatch struct {
	collapsedRows map[int32]bool // 0-based summary row index
	collapsedCols map[int32]bool // 0-based summary col index
}

func (p outlinePatch) empty() bool {
	return len(p.collapsedRows) == 0 && len(p.collapsedCols) == 0
}

// exportOutlineGroups writes sheet row/column outline levels (1..7) and hidden visibility for
// collapsed groups into excelize. Summary-row/column collapsed="1" attributes are patched into XML
// by patchOutlineCollapsed so Excel and OpenGrid preserve exact collapsed states on nested groups.
func exportOutlineGroups(f *excelize.File, sh *workbook.Sheet) {
	if len(sh.RowGroups) > 0 {
		levels := make(map[int32]uint8)
		for _, g := range sh.RowGroups {
			lo, hi := g.Start, g.End
			if lo > hi {
				lo, hi = hi, lo
			}
			for r := lo; r <= hi; r++ {
				if levels[r] < maxOutlineLevel {
					levels[r]++
				}
			}
		}
		for r, lvl := range levels {
			if lvl > 0 {
				_ = f.SetRowOutlineLevel(sh.Name, int(r+1), lvl)
			}
		}
		for _, g := range sh.RowGroups {
			if !g.Collapsed {
				continue
			}
			lo, hi := g.Start, g.End
			if lo > hi {
				lo, hi = hi, lo
			}
			for r := lo; r <= hi; r++ {
				_ = f.SetRowVisible(sh.Name, int(r+1), false)
			}
		}
	}

	if len(sh.ColGroups) > 0 {
		levels := make(map[int32]uint8)
		for _, g := range sh.ColGroups {
			lo, hi := g.Start, g.End
			if lo > hi {
				lo, hi = hi, lo
			}
			for c := lo; c <= hi; c++ {
				if levels[c] < maxOutlineLevel {
					levels[c]++
				}
			}
		}
		for c, lvl := range levels {
			if lvl > 0 {
				_ = f.SetColOutlineLevel(sh.Name, coord.ColToName(c), lvl)
			}
		}
		for _, g := range sh.ColGroups {
			if !g.Collapsed {
				continue
			}
			lo, hi := g.Start, g.End
			if lo > hi {
				lo, hi = hi, lo
			}
			for c := lo; c <= hi; c++ {
				_ = f.SetColVisible(sh.Name, coord.ColToName(c), false)
			}
		}
	}
}

// outlineCollapsedPatches collects 1-based sheet indices needing collapsed="1" summary markers.
func outlineCollapsedPatches(wb *workbook.Workbook) map[int]outlinePatch {
	out := make(map[int]outlinePatch)
	for i, sh := range wb.Sheets {
		var p outlinePatch
		for _, g := range sh.RowGroups {
			if !g.Collapsed {
				continue
			}
			hi := max(g.Start, g.End)
			if hi+1 < coord.MaxRows {
				if p.collapsedRows == nil {
					p.collapsedRows = make(map[int32]bool)
				}
				p.collapsedRows[hi+1] = true
			}
		}
		for _, g := range sh.ColGroups {
			if !g.Collapsed {
				continue
			}
			hi := max(g.Start, g.End)
			if hi+1 < coord.MaxCols {
				if p.collapsedCols == nil {
					p.collapsedCols = make(map[int32]bool)
				}
				p.collapsedCols[hi+1] = true
			}
		}
		if !p.empty() {
			out[i+1] = p
		}
	}
	return out
}

// importOutlineGroups reconstructs Sheet.RowGroups and Sheet.ColGroups from outline levels and
// collapsed flags extracted from worksheet XML (falling back to excelize APIs when XML was absent).
func importOutlineGroups(f *excelize.File, sh *workbook.Sheet, meta worksheetXMLMeta, rowsSeen int32) {
	rowLevels := make(map[int32]uint8)
	collapsedRows := make(map[int32]bool)
	colLevels := make(map[int32]uint8)
	collapsedCols := make(map[int32]bool)

	if meta.scanned {
		for r, p := range meta.rows {
			if p.outlineLevel > 0 {
				rowLevels[r] = min(p.outlineLevel, maxOutlineLevel)
			}
			if p.collapsed {
				collapsedRows[r] = true
			}
		}
		for c, p := range meta.cols {
			if p.outlineLevel > 0 {
				colLevels[c] = min(p.outlineLevel, maxOutlineLevel)
			}
			if p.collapsed {
				collapsedCols[c] = true
			}
			if p.hidden {
				cp := sh.ColMeta[c]
				cp.Hidden = true
				sh.ColMeta[c] = cp
			}
		}
	} else {
		lastRow := rowsSeen - 1
		var maxCol int32 = -1
		if b, ok := sh.Grid.UsedBounds(); ok {
			lastRow = max(lastRow, b.End.Row)
			maxCol = min(b.End.Col, 256)
		}
		for r := int32(0); r <= min(lastRow, maxGeometryRows-1); r++ {
			if lvl, err := f.GetRowOutlineLevel(sh.Name, int(r+1)); err == nil && lvl > 0 {
				rowLevels[r] = min(lvl, maxOutlineLevel)
			}
		}
		for c := int32(0); c <= maxCol; c++ {
			if lvl, err := f.GetColOutlineLevel(sh.Name, coord.ColToName(c)); err == nil && lvl > 0 {
				colLevels[c] = min(lvl, maxOutlineLevel)
			}
		}
	}

	sh.RowGroups = reconstructOutlineGroups(rowLevels, collapsedRows, func(r int32) bool {
		return sh.RowMeta[r].Hidden
	}, "rg")
	sh.ColGroups = reconstructOutlineGroups(colLevels, collapsedCols, func(c int32) bool {
		return sh.ColMeta[c].Hidden
	}, "cg")
}

func reconstructOutlineGroups(
	levels map[int32]uint8,
	collapsedSummary map[int32]bool,
	isHidden func(int32) bool,
	idPrefix string,
) []workbook.OutlineGroup {
	if len(levels) == 0 {
		return nil
	}
	var maxLvl uint8
	for _, lvl := range levels {
		if lvl > maxLvl {
			maxLvl = lvl
		}
	}
	var out []workbook.OutlineGroup
	seq := 0
	hasExplicitCollapsed := len(collapsedSummary) > 0
	for lvl := uint8(1); lvl <= maxLvl; lvl++ {
		var indices []int32
		for idx, l := range levels {
			if l >= lvl {
				indices = append(indices, idx)
			}
		}
		if len(indices) == 0 {
			continue
		}
		slices.Sort(indices)
		start := indices[0]
		prev := indices[0]
		flush := func(lo, hi int32) {
			seq++
			allHidden := true
			anyHidden := false
			for i := lo; i <= hi; i++ {
				if isHidden(i) {
					anyHidden = true
				} else {
					allHidden = false
				}
			}
			collapsed := false
			if hasExplicitCollapsed {
				if (collapsedSummary[hi+1] || collapsedSummary[lo-1]) && anyHidden {
					collapsed = true
				}
			} else if allHidden {
				collapsed = true
			}
			out = append(out, workbook.OutlineGroup{
				ID:        fmt.Sprintf("%s-%d", idPrefix, seq),
				Start:     lo,
				End:       hi,
				Collapsed: collapsed,
			})
		}
		for _, idx := range indices[1:] {
			if idx == prev+1 {
				prev = idx
				continue
			}
			flush(start, prev)
			start, prev = idx, idx
		}
		flush(start, prev)
	}
	return out
}

var (
	reRowOpenTag = regexp.MustCompile(`<row\b([^>]*?)(/?)>`)
	reRowAttrR   = regexp.MustCompile(`\br="([0-9]+)"`)
	reAttrColpsd = regexp.MustCompile(`\s+collapsed="[^"]*"`)
	reColTag     = regexp.MustCompile(`<col\b([^>]*?)/>`)
	reAttrMin    = regexp.MustCompile(`\bmin="([0-9]+)"`)
	reAttrMax    = regexp.MustCompile(`\bmax="([0-9]+)"`)
)

// patchOutlineCollapsed injects collapsed="1" on summary <row> and <col> elements in worksheet XML.
func patchOutlineCollapsed(xmlBytes []byte, p outlinePatch) []byte {
	if p.empty() {
		return xmlBytes
	}
	if len(p.collapsedRows) > 0 {
		remaining := make(map[int]bool, len(p.collapsedRows))
		for r := range p.collapsedRows {
			remaining[int(r+1)] = true // 1-based OOXML row number
		}
		xmlBytes = reRowOpenTag.ReplaceAllFunc(xmlBytes, func(match []byte) []byte {
			sub := reRowOpenTag.FindSubmatch(match)
			if len(sub) != 3 {
				return match
			}
			rm := reRowAttrR.FindSubmatch(sub[1])
			if len(rm) != 2 {
				return match
			}
			rowNum, err := strconv.Atoi(string(rm[1]))
			if err != nil || !remaining[rowNum] {
				return match
			}
			delete(remaining, rowNum)
			clean := reAttrColpsd.ReplaceAll(sub[1], nil)
			return append(append(append([]byte("<row"), clean...), []byte(` collapsed="1"`)...), append(sub[2], '>')...)
		})
		if len(remaining) > 0 {
			xmlBytes = insertMissingCollapsedRows(xmlBytes, remaining)
		}
	}
	if len(p.collapsedCols) > 0 {
		remaining := make(map[int]bool, len(p.collapsedCols))
		for c := range p.collapsedCols {
			remaining[int(c+1)] = true // 1-based OOXML column index
		}
		xmlBytes = reColTag.ReplaceAllFunc(xmlBytes, func(match []byte) []byte {
			sub := reColTag.FindSubmatch(match)
			if len(sub) != 2 {
				return match
			}
			minM := reAttrMin.FindSubmatch(sub[1])
			maxM := reAttrMax.FindSubmatch(sub[1])
			if len(minM) != 2 || len(maxM) != 2 {
				return match
			}
			cMin, err1 := strconv.Atoi(string(minM[1]))
			cMax, err2 := strconv.Atoi(string(maxM[1]))
			if err1 != nil || err2 != nil {
				return match
			}
			// Only tag an exact single-column <col> directly; multi-column spans are split if needed.
			if cMin == cMax && remaining[cMin] {
				delete(remaining, cMin)
				clean := reAttrColpsd.ReplaceAll(sub[1], nil)
				return append(append([]byte("<col"), clean...), []byte(` collapsed="1"/>`)...)
			}
			return match
		})
		if len(remaining) > 0 {
			xmlBytes = insertMissingCollapsedCols(xmlBytes, remaining)
		}
	}
	return xmlBytes
}

func insertMissingCollapsedRows(xmlBytes []byte, missing map[int]bool) []byte {
	nums := make([]int, 0, len(missing))
	for n := range missing {
		nums = append(nums, n)
	}
	slices.Sort(nums)

	for _, n := range nums {
		elem := []byte(fmt.Sprintf(`<row r="%d" collapsed="1"/>`, n))
		inserted := false
		// Insert before the first existing <row r="M"> where M > n to preserve ascending row order.
		for _, loc := range reRowOpenTag.FindAllSubmatchIndex(xmlBytes, -1) {
			attrs := xmlBytes[loc[2]:loc[3]]
			rm := reRowAttrR.FindSubmatch(attrs)
			if len(rm) == 2 {
				if existing, err := strconv.Atoi(string(rm[1])); err == nil && existing > n {
					xmlBytes = append(append(append([]byte{}, xmlBytes[:loc[0]]...), elem...), xmlBytes[loc[0]:]...)
					inserted = true
					break
				}
			}
		}
		if !inserted {
			if idx := bytes.Index(xmlBytes, []byte("</sheetData>")); idx >= 0 {
				xmlBytes = append(append(append([]byte{}, xmlBytes[:idx]...), elem...), xmlBytes[idx:]...)
			}
		}
	}
	return xmlBytes
}

func insertMissingCollapsedCols(xmlBytes []byte, missing map[int]bool) []byte {
	nums := make([]int, 0, len(missing))
	for n := range missing {
		nums = append(nums, n)
	}
	slices.Sort(nums)

	var extra bytes.Buffer
	for _, n := range nums {
		fmt.Fprintf(&extra, `<col min="%d" max="%d" width="9.140625" collapsed="1"/>`, n, n)
	}
	if idx := bytes.Index(xmlBytes, []byte("</cols>")); idx >= 0 {
		return append(append(append([]byte{}, xmlBytes[:idx]...), extra.Bytes()...), xmlBytes[idx:]...)
	}
	if idx := bytes.Index(xmlBytes, []byte("<sheetData")); idx >= 0 {
		block := append(append([]byte("<cols>"), extra.Bytes()...), []byte("</cols>")...)
		return append(append(append([]byte{}, xmlBytes[:idx]...), block...), xmlBytes[idx:]...)
	}
	return xmlBytes
}
