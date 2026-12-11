// Package xlsxio provides native .xlsx import and atomic export powered by excelize.
package xlsxio

import (
	"bytes"
	"encoding/base64"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ProgressFunc reports import/export progress (stage label and 0..100 percent).
type ProgressFunc func(stage string, percent int)

// ReadFile opens and parses an .xlsx file into a Workbook.
func ReadFile(path string) (*workbook.Workbook, error) {
	return ReadFileWithProgress(path, "", nil)
}

// ReadFileWithPassword opens an .xlsx file (optionally encrypted with password) into a Workbook.
func ReadFileWithPassword(path, password string) (*workbook.Workbook, error) {
	return ReadFileWithProgress(path, password, nil)
}

// ReadFileWithProgress opens an .xlsx file and reports live progress via onProgress.
func ReadFileWithProgress(path, password string, onProgress ProgressFunc) (*workbook.Workbook, error) {
	if onProgress != nil {
		onProgress("Распаковка архива .xlsx...", 10)
	}
	var xmlMeta map[int]worksheetXMLMeta
	if rawBytes, rErr := os.ReadFile(path); rErr == nil {
		if password == "" {
			xmlMeta = extractWorksheetXMLMeta(rawBytes)
		} else if decrypted, dErr := excelize.Decrypt(rawBytes, &excelize.Options{Password: password}); dErr == nil {
			xmlMeta = extractWorksheetXMLMeta(decrypted)
		}
	}
	var opts []excelize.Options
	if password != "" {
		opts = append(opts, excelize.Options{Password: password})
	}
	f, err := excelize.OpenFile(path, opts...)
	if err != nil {
		return nil, fmt.Errorf("xlsxio: open %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	wb, err := fromExcelize(f, xmlMeta, onProgress)
	if err != nil {
		return nil, err
	}
	wb.FilePath = path
	return wb, nil
}

// Read parses an .xlsx stream from r into a Workbook.
func Read(r io.Reader) (*workbook.Workbook, error) {
	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read stream: %w", err)
	}
	xmlMeta := extractWorksheetXMLMeta(rawBytes)
	f, err := excelize.OpenReader(bytes.NewReader(rawBytes))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: open reader: %w", err)
	}
	defer func() { _ = f.Close() }()
	return fromExcelize(f, xmlMeta, nil)
}

// WriteFileAtomic writes wb to path atomically (write temp file -> sync -> rename).
func WriteFileAtomic(path string, wb *workbook.Workbook) error {
	return WriteFileAtomicWithPassword(path, wb, "")
}

// WriteFileAtomicWithPassword writes wb atomically, optionally encrypting the .xlsx with password.
func WriteFileAtomicWithPassword(path string, wb *workbook.Workbook, password string) error {
	f, formulaCaches, err := toExcelize(wb)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	// Serialize unencrypted first so XML patches (formula caches, printOptions, outline collapsed)
	// apply identically to password-protected and plain .xlsx files, then encrypt if requested.
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return fmt.Errorf("xlsxio: serialize xlsx: %w", err)
	}
	outBytes := buf.Bytes()
	printFlags := printOptionsPatch(wb)
	outlines := outlineCollapsedPatches(wb)
	if len(formulaCaches) > 0 || len(printFlags) > 0 || len(outlines) > 0 {
		patched, pErr := patchXLSXFormulaCaches(outBytes, formulaCaches, printFlags, outlines)
		if pErr != nil {
			return pErr
		}
		outBytes = patched
	}
	if outBytes, err = patchSheetExtras(outBytes, wb); err != nil {
		return err
	}
	isXLSM := strings.EqualFold(filepath.Ext(path), ".xlsm")
	if outBytes, err = patchPreservedParts(outBytes, wb, isXLSM); err != nil {
		return err
	}
	if password != "" {
		enc, encErr := excelize.Encrypt(outBytes, &excelize.Options{Password: password})
		if encErr != nil {
			return fmt.Errorf("xlsxio: encrypt xlsx: %w", encErr)
		}
		outBytes = enc
	}

	// Preserve existing file permissions or default to 0644 instead of 0600 from os.CreateTemp.
	targetPerm := os.FileMode(0o644)
	if info, statErr := os.Stat(path); statErr == nil {
		targetPerm = info.Mode().Perm()
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".opengrid-*.xlsx.tmp")
	if err != nil {
		return fmt.Errorf("xlsxio: create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(outBytes); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("xlsxio: write temp xlsx: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("xlsxio: sync temp xlsx: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("xlsxio: close temp xlsx: %w", err)
	}
	_ = os.Chmod(tmpPath, targetPerm)
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("xlsxio: rename temp to %q: %w", path, err)
	}
	cleanup = false
	return nil
}

// Write serializes wb into w as an .xlsx archive.
func Write(w io.Writer, wb *workbook.Workbook) error {
	f, formulaCaches, err := toExcelize(wb)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	buf, err := f.WriteToBuffer()
	if err != nil {
		return fmt.Errorf("xlsxio: serialize stream: %w", err)
	}
	outBytes := buf.Bytes()
	printFlags := printOptionsPatch(wb)
	outlines := outlineCollapsedPatches(wb)
	if len(formulaCaches) > 0 || len(printFlags) > 0 || len(outlines) > 0 {
		patched, pErr := patchXLSXFormulaCaches(outBytes, formulaCaches, printFlags, outlines)
		if pErr != nil {
			return pErr
		}
		outBytes = patched
	}
	if outBytes, err = patchSheetExtras(outBytes, wb); err != nil {
		return err
	}
	if outBytes, err = patchPreservedParts(outBytes, wb, wb.IsMacroEnabled); err != nil {
		return err
	}
	if _, err := w.Write(outBytes); err != nil {
		return fmt.Errorf("xlsxio: write stream: %w", err)
	}
	return nil
}

func fromExcelize(f *excelize.File, xmlMeta map[int]worksheetXMLMeta, onProgress ProgressFunc) (*workbook.Workbook, error) {
	sheetNames := f.GetSheetList()
	if len(sheetNames) == 0 {
		return workbook.New(), nil
	}

	wb := &workbook.Workbook{
		Styles:                style.NewTable(),
		ProtectStructure:      xmlMeta[0].workbookProtected,
		Theme:                 xmlMeta[0].theme,
		IsMacroEnabled:        xmlMeta[0].preserved.isMacroEnabled,
		PreservedParts:        xmlMeta[0].preserved.parts,
		PreservedContentTypes: xmlMeta[0].preserved.contentTypes,
		PreservedWorkbookRels: xmlMeta[0].preserved.workbookRels,
	}
	if props, err := f.GetDocProps(); err == nil && props != nil {
		wb.Creator = props.Creator
		wb.LastModifiedBy = props.LastModifiedBy
	}
	// Style 0 carries the workbook's default ("Normal") font.
	if st, err := f.GetStyle(0); err == nil && st != nil && st.Font != nil {
		wb.DefaultFont = style.Font{Family: st.Font.Family, Size: float32(st.Font.Size)}
	}
	styleCache := make(map[int]uint32)
	totalSheets := len(sheetNames)
	objSeq := 0

	for idx, sName := range sheetNames {
		basePct := 15 + (idx*65)/totalSheets
		nextPct := 15 + ((idx+1)*65)/totalSheets
		if onProgress != nil {
			onProgress(fmt.Sprintf("Чтение листа «%s» (%d/%d)...", sName, idx+1, totalSheets), basePct)
		}
		sh, err := wb.AddSheet(sName)
		if err != nil {
			// Fallback if external file has unusual sheet name
			sh = workbook.NewSheet(fmt.Sprintf("sheet-%d", idx+1), sName)
			wb.Sheets = append(wb.Sheets, sh)
		}

		sheetMeta := xmlMeta[idx+1]
		rowsSeen, err := readSheetCells(f, wb, sh, sheetMeta, styleCache, onProgress, basePct, nextPct)
		if err != nil {
			return nil, fmt.Errorf("xlsxio: sheet %q: %w", sName, err)
		}
		readSheetGeometry(f, sh, sheetMeta, rowsSeen)
		importOutlineGroups(f, sh, sheetMeta, rowsSeen)
		importDataTables(sh, sheetMeta)
		importScenarios(sh, sheetMeta)
		importXMLObjects(sh, sheetMeta, &objSeq)
		importShapes(f, sh, &objSeq)
		importSlicers(f, sh, &objSeq)
		importHeaderFooter(f, sh)
		importPageSetup(f, sh, sheetMeta)
		if sheetMeta.background != "" {
			sh.Background = sheetMeta.background
			sh.BackgroundExt = sheetMeta.backgroundExt
		}
		sh.EnsureObjectAnchors()
	}
	importTimelines(f, wb)
	importWatches(f, wb)
	importShapeGroups(f, wb)
	importChartExtras(f, wb)

	activeIdx := f.GetActiveSheetIndex()
	if activeIdx >= 0 && activeIdx < len(wb.Sheets) {
		wb.ActiveSheetID = wb.Sheets[activeIdx].ID
	} else if len(wb.Sheets) > 0 {
		wb.ActiveSheetID = wb.Sheets[0].ID
	}

	// Import workbook-level defined names (Named Ranges).
	for _, dn := range f.GetDefinedName() {
		if dn.Name != "" && dn.RefersTo != "" && !strings.HasPrefix(dn.Name, "_xlnm.") {
			_ = wb.DefineName(dn.Name, dn.RefersTo)
		}
	}

	return wb, nil
}

func readSheetCells(
	f *excelize.File,
	wb *workbook.Workbook,
	sh *workbook.Sheet,
	sheetMeta worksheetXMLMeta,
	styleCache map[int]uint32,
	onProgress ProgressFunc,
	basePct, nextPct int,
) (int32, error) {
	// Pre-populate dynamic array spill ranges from worksheet XML so secondary cached
	// spill values are marked Spilled=true and do not cause #SPILL! on RecalcAll.
	for anchor, rg := range sheetMeta.arraySpills {
		sh.Spills[anchor] = rg
	}
	isSecondarySpillCell := func(ref coord.CellRef) bool {
		for anchor, rg := range sheetMeta.arraySpills {
			if ref != anchor && rg.Contains(ref) {
				return true
			}
		}
		return false
	}
	rows, err := f.Rows(sh.Name)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	// Estimate total rows from sheet dimension for smooth intra-sheet progress.
	var estRows int32
	if dim, dimErr := f.GetSheetDimension(sh.Name); dimErr == nil {
		if rg, pErr := coord.ParseRangeA1(dim); pErr == nil {
			estRows = rg.End.Row + 1
		}
	}

	var r int32
	for rows.Next() {
		if onProgress != nil && r > 0 && r%500 == 0 {
			pct := basePct
			if estRows > 0 && nextPct > basePct {
				frac := min(int(r), int(estRows))
				pct = basePct + (frac*(nextPct-basePct))/int(estRows)
			}
			onProgress(fmt.Sprintf("Лист «%s»: строка %d...", sh.Name, r+1), pct)
		}
		cols, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return r, err
		}
		for c, rawVal := range cols {
			if int32(c) >= coord.MaxCols {
				break
			}
			ref := coord.CellRef{Row: r, Col: int32(c)}
			cellAddr := ref.String()

			formulaStr, _ := f.GetCellFormula(sh.Name, cellAddr)
			excelStyleID, _ := f.GetCellStyle(sh.Name, cellAddr)

			if rawVal == "" && formulaStr == "" && excelStyleID == 0 {
				continue
			}

			var rec storage.CellRecord
			if excelStyleID > 0 {
				rec.StyleID = importStyle(f, wb, excelStyleID, styleCache, sheetMeta.styleUnderlines)
			}

			if formulaStr != "" {
				if !strings.HasPrefix(formulaStr, "=") {
					formulaStr = "=" + formulaStr
				}
				formulaStr = normalizeImportedFormula(formulaStr)
				rec.FormulaID = sh.InternFormula(formulaStr)
			}

			if rawVal != "" {
				ct, _ := f.GetCellType(sh.Name, cellAddr)
				v := parseExcelCellValue(rawVal, ct)
				sh.Grid.ApplyValue(&rec, v)
				if formulaStr == "" && isSecondarySpillCell(ref) {
					rec.Spilled = true
				}
			}

			sh.Grid.SetRecord(ref, rec)
		}
		r++
		if r >= coord.MaxRows {
			break
		}
	}
	if err := rows.Error(); err != nil {
		return r, err
	}
	// Cells with only a style (blank form borders, fills) that the row iterator skipped.
	for ref, excelStyleID := range sheetMeta.styledBlanks {
		if !ref.Valid() || sh.Grid.GetRecord(ref).StyleID != style.DefaultStyleID {
			continue
		}
		if sid := importStyle(f, wb, excelStyleID, styleCache, sheetMeta.styleUnderlines); sid != style.DefaultStyleID {
			rec := sh.Grid.GetRecord(ref)
			rec.StyleID = sid
			sh.Grid.SetRecord(ref, rec)
		}
	}
	// Whole-column and whole-row styles (<col style>, <row s customFormat>).
	for c, p := range sheetMeta.cols {
		if p.style > 0 {
			if sid := importStyle(f, wb, p.style, styleCache, sheetMeta.styleUnderlines); sid != style.DefaultStyleID {
				cp := sh.ColMeta[c]
				cp.StyleID = sid
				sh.ColMeta[c] = cp
			}
		}
	}
	for row, p := range sheetMeta.rows {
		if p.style > 0 {
			if sid := importStyle(f, wb, p.style, styleCache, sheetMeta.styleUnderlines); sid != style.DefaultStyleID {
				rp := sh.RowMeta[row]
				rp.StyleID = sid
				sh.RowMeta[row] = rp
			}
		}
	}
	return r, nil
}

// maxGeometryRows caps per-row height/visibility lookups when the worksheet XML could not be scanned.
const maxGeometryRows = 4000

func parseExcelCellValue(raw string, ct excelize.CellType) value.Value {
	switch ct {
	case excelize.CellTypeBool:
		return value.Bool(raw == "1" || strings.EqualFold(raw, "TRUE"))
	case excelize.CellTypeError:
		if code, ok := value.ParseErrorCode(raw); ok {
			return value.Error(code)
		}
		return value.Error(value.ErrValue)
	case excelize.CellTypeInlineString, excelize.CellTypeSharedString:
		return value.String(raw)
	default:
		parsed := value.ParseUserInput(raw)
		if parsed.IsFormula {
			return value.String(raw)
		}
		return parsed.Value
	}
}

func importStyle(f *excelize.File, wb *workbook.Workbook, excelID int, cache map[int]uint32, xmlUnderlines map[int]string) uint32 {
	if sid, ok := cache[excelID]; ok {
		return sid
	}
	es, err := f.GetStyle(excelID)
	if err != nil || es == nil {
		cache[excelID] = style.DefaultStyleID
		return style.DefaultStyleID
	}

	var st style.Style
	if es.Font != nil {
		uStyle := normalizeExcelUnderline(es.Font.Underline)
		if uXML, ok := xmlUnderlines[excelID]; ok && uXML != "" {
			uStyle = normalizeExcelUnderline(uXML)
		}
		st.Font = style.Font{
			Family:         es.Font.Family,
			Size:           float32(es.Font.Size),
			Bold:           es.Font.Bold,
			Italic:         es.Font.Italic,
			Underline:      uStyle != style.UnderlineNone,
			UnderlineStyle: uStyle,
			Strikethrough:  es.Font.Strike,
			Color:          resolveFontColor(es.Font),
		}
	} else if uXML, ok := xmlUnderlines[excelID]; ok && uXML != "" {
		uStyle := normalizeExcelUnderline(uXML)
		st.Font.Underline = uStyle != style.UnderlineNone
		st.Font.UnderlineStyle = uStyle
	}
	if es.Fill.Type == "pattern" && len(es.Fill.Color) > 0 {
		st.FillColor = resolveFillColor(es.Fill)
	}
	if es.Alignment != nil {
		switch es.Alignment.Horizontal {
		case "left":
			st.Align.Horizontal = style.HAlignLeft
		case "center":
			st.Align.Horizontal = style.HAlignCenter
		case "right":
			st.Align.Horizontal = style.HAlignRight
		}
		switch es.Alignment.Vertical {
		case "top":
			st.Align.Vertical = style.VAlignTop
		case "bottom":
			st.Align.Vertical = style.VAlignBottom
		default:
			st.Align.Vertical = style.VAlignMiddle
		}
		st.Align.WrapText = es.Alignment.WrapText
		if rot := es.Alignment.TextRotation; rot != 0 {
			if rot > 90 && rot <= 180 {
				// OOXML encodes clockwise -1..-90 degrees as 91..180.
				st.Align.Rotation = int16(-(rot - 90))
			} else if rot >= -90 && rot <= 90 {
				st.Align.Rotation = int16(rot)
			}
		}
	}
	if es.CustomNumFmt != nil && *es.CustomNumFmt != "" {
		st.NumFmt = *es.CustomNumFmt
	} else if builtin := builtinNumFmt(es.NumFmt); builtin != "" {
		st.NumFmt = builtin
	}
	for _, b := range es.Border {
		side := style.BorderSide{Line: mapExcelBorderLine(b.Style), Color: normalizeHexColor(b.Color)}
		switch b.Type {
		case "top":
			st.Borders.Top = side
		case "right":
			st.Borders.Right = side
		case "bottom":
			st.Borders.Bottom = side
		case "left":
			st.Borders.Left = side
		}
	}

	sid := wb.Styles.Intern(st)
	cache[excelID] = sid
	return sid
}

// readSheetGeometry imports column widths, row heights and hidden rows/columns. rowsSeen is the
// number of <row> elements the cell reader walked, so hidden or resized rows below the last
// value (an empty, hidden block at the end of a report) are not lost.
func readSheetGeometry(f *excelize.File, sh *workbook.Sheet, sheetMeta worksheetXMLMeta, rowsSeen int32) {
	if sheetMeta.protected {
		sh.Protected = true
	} else if prot, err := f.GetSheetProtection(sh.Name); err == nil && prot != (excelize.SheetProtectionOptions{}) {
		sh.Protected = true
	}
	if merges, err := f.GetMergeCells(sh.Name); err == nil {
		for _, m := range merges {
			if rg, err := coord.ParseRangeA1(m.GetStartAxis() + ":" + m.GetEndAxis()); err == nil {
				_ = sh.AddMerge(rg)
			}
		}
	}
	if comments, err := f.GetComments(sh.Name); err == nil {
		for _, cm := range comments {
			if ref, err := coord.ParseA1(cm.Cell); err == nil && cm.Text != "" {
				sh.Comments[ref] = cm.Text
			}
		}
	}
	if linkCells, err := f.GetHyperLinkCells(sh.Name, ""); err == nil {
		for _, cellAddr := range linkCells {
			if hasLink, target, hErr := f.GetCellHyperLink(sh.Name, cellAddr); hErr == nil && hasLink && target != "" {
				if ref, pErr := coord.ParseA1(cellAddr); pErr == nil {
					sh.Hyperlinks[ref] = target
				}
			}
		}
	}
	if vis, err := f.GetSheetVisible(sh.Name); err == nil && !vis {
		sh.Hidden = true
	}
	if props, err := f.GetSheetProps(sh.Name); err == nil && props.TabColorRGB != nil && *props.TabColorRGB != "" {
		sh.TabColor = normalizeHexColor(*props.TabColorRGB)
	}
	if bounds, ok := sh.Grid.UsedBounds(); ok {
		maxCol := min(bounds.End.Col, 256)
		for c := int32(0); c <= maxCol; c++ {
			colName := coord.ColToName(c)
			if w, err := f.GetColWidth(sh.Name, colName); err == nil && w > 0 && math.Abs(w-9.140625) > 0.5 {
				sh.SetColWidth(c, excelWidthToPixels(w))
			}
			if vis, err := f.GetColVisible(sh.Name, colName); err == nil && !vis {
				props := sh.ColMeta[c]
				props.Hidden = true
				sh.ColMeta[c] = props
			}
		}
	}
	if sheetMeta.scanned {
		// Fast path: row heights and hidden flags were collected from the worksheet XML, including
		// rows below the last value (an empty hidden block at the end of a report).
		for r, p := range sheetMeta.rows {
			if p.height > 0 && math.Abs(p.height-15.0) > 1.0 {
				sh.SetRowHeight(r, math.Max(16, math.Round(p.height/0.75)))
			}
			if p.hidden {
				props := sh.RowMeta[r]
				props.Hidden = true
				sh.RowMeta[r] = props
			}
		}
	} else {
		lastRow := rowsSeen - 1
		if bounds, ok := sh.Grid.UsedBounds(); ok {
			lastRow = max(lastRow, bounds.End.Row)
		}
		maxRow := min(lastRow, maxGeometryRows-1)
		for r := int32(0); r <= maxRow; r++ {
			if h, err := f.GetRowHeight(sh.Name, int(r+1)); err == nil && h > 0 && math.Abs(h-15.0) > 1.0 {
				sh.SetRowHeight(r, math.Max(16, math.Round(h/0.75)))
			}
			if vis, err := f.GetRowVisible(sh.Name, int(r+1)); err == nil && !vis {
				props := sh.RowMeta[r]
				props.Hidden = true
				sh.RowMeta[r] = props
			}
		}
	}
	if panes, err := f.GetPanes(sh.Name); err == nil && panes.Freeze {
		sh.Freeze = workbook.FreezePanes{
			Rows: int32(panes.YSplit),
			Cols: int32(panes.XSplit),
		}
	}
	if dvs, err := f.GetDataValidations(sh.Name); err == nil {
		for idx, dv := range dvs {
			rg, err := coord.ParseRangeA1(dv.Sqref)
			if err != nil {
				continue
			}
			if dv.Type == "list" && dv.Formula1 != "" {
				raw := strings.Trim(dv.Formula1, `"`)
				parts := strings.Split(raw, ",")
				opts := make([]string, 0, len(parts))
				for _, p := range parts {
					if trimmed := strings.TrimSpace(p); trimmed != "" {
						opts = append(opts, trimmed)
					}
				}
				sh.Validations = append(sh.Validations, workbook.ValidationRule{
					ID:         fmt.Sprintf("val-imp-%d", idx+1),
					Range:      rg,
					Kind:       workbook.ValList,
					Options:    opts,
					AllowBlank: dv.AllowBlank,
					Strict:     true,
				})
			}
		}
	}
	// Reverse-import Conditional Formatting rules from .xlsx.
	if cfs, err := f.GetConditionalFormats(sh.Name); err == nil {
		cfSeq := 0
		for sqref, rules := range cfs {
			rg, err := coord.ParseRangeA1(sqref)
			if err != nil {
				continue
			}
			for _, r := range rules {
				cfSeq++
				switch r.Type {
				case "3_color_scale", "2_color_scale":
					sh.CFRules = append(sh.CFRules, workbook.CFRule{
						ID:       fmt.Sprintf("cf-imp-%d", cfSeq),
						Range:    rg,
						Kind:     workbook.CFColorScale,
						MinColor: normalizeHexColor(r.MinColor),
						MidColor: normalizeHexColor(r.MidColor),
						MaxColor: normalizeHexColor(r.MaxColor),
					})
				case "data_bar":
					sh.CFRules = append(sh.CFRules, workbook.CFRule{
						ID:       fmt.Sprintf("cf-imp-%d", cfSeq),
						Range:    rg,
						Kind:     workbook.CFDataBar,
						BarColor: normalizeHexColor(r.BarColor),
					})
				case "duplicate":
					sh.CFRules = append(sh.CFRules, workbook.CFRule{
						ID:    fmt.Sprintf("cf-imp-%d", cfSeq),
						Range: rg,
						Kind:  workbook.CFDuplicates,
					})
				}
			}
		}
	}
	// Import Structured Tables.
	if tables, err := f.GetTables(sh.Name); err == nil {
		for _, t := range tables {
			rg, err := coord.ParseRangeA1(t.Range)
			if err != nil {
				continue
			}
			hasHdr := true
			if t.ShowHeaderRow != nil {
				hasHdr = *t.ShowHeaderRow
			}
			stripes := true
			if t.ShowRowStripes != nil {
				stripes = *t.ShowRowStripes
			}
			sh.Tables = append(sh.Tables, workbook.TableSpec{
				Name:           t.Name,
				Range:          rg,
				HasHeaderRow:   hasHdr,
				ShowRowStripes: stripes,
				AccentColor:    "#2563EB",
			})
		}
	}
	// Import embedded Pictures.
	if picCells, err := f.GetPictureCells(sh.Name); err == nil {
		picSeq := 0
		for _, cell := range picCells {
			anchor, err := coord.ParseA1(cell)
			if err != nil {
				continue
			}
			pics, err := f.GetPictures(sh.Name, cell)
			if err != nil {
				continue
			}
			for _, pic := range pics {
				if len(pic.File) == 0 {
					continue
				}
				picSeq++
				ext := pic.Extension
				if ext == "" {
					ext = ".png"
				}
				dataURL := "data:" + mimeForExt(ext) + ";base64," + base64.StdEncoding.EncodeToString(pic.File)
				sh.Images = append(sh.Images, workbook.ImageSpec{
					ID:      fmt.Sprintf("img-imp-%d", picSeq),
					Anchor:  anchor,
					X:       float64(anchor.Col)*100 + 20,
					Y:       float64(anchor.Row)*24 + 20,
					Width:   220,
					Height:  140,
					DataURL: dataURL,
					Ext:     ext,
				})
			}
		}
	}
}

// defaultAuthor is used when the user has not set a name in Settings.
const defaultAuthor = "OpenGrid"

func authorOf(wb *workbook.Workbook) string {
	if a := strings.TrimSpace(wb.Author); a != "" {
		return a
	}
	return defaultAuthor
}

func toExcelize(wb *workbook.Workbook) (*excelize.File, map[int]map[string]value.Value, error) {
	f := excelize.NewFile()
	creator := wb.Creator
	if creator == "" {
		creator = authorOf(wb)
	}
	if err := f.SetDocProps(&excelize.DocProperties{
		Creator:        creator,
		LastModifiedBy: authorOf(wb),
		Modified:       time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		return nil, nil, fmt.Errorf("xlsxio: document properties: %w", err)
	}
	if fam := strings.TrimSpace(wb.DefaultFont.Family); fam != "" {
		if err := f.SetDefaultFont(fam); err != nil {
			return nil, nil, fmt.Errorf("xlsxio: default font: %w", err)
		}
	}
	styleExportCache := make(map[uint32]int)
	formulaCaches := make(map[int]map[string]value.Value)

	for i, sh := range wb.Sheets {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", sh.Name); err != nil {
				return nil, nil, fmt.Errorf("xlsxio: rename default sheet: %w", err)
			}
		} else {
			if _, err := f.NewSheet(sh.Name); err != nil {
				return nil, nil, fmt.Errorf("xlsxio: create sheet %q: %w", sh.Name, err)
			}
		}

		// Whole-column/row styles go first: excelize's SetColStyle/SetRowStyle restyle existing cells.
		hasLineStyles := exportLineStyles(f, wb, sh, styleExportCache)

		// Fast StreamWriter export path for giant data sheets (>50,000 cells) without complex overlays.
		if !hasLineStyles && sh.Grid.Count() > 50_000 && len(sh.Merges) == 0 && len(sh.Charts) == 0 &&
			len(sh.Comments) == 0 && len(sh.Tables) == 0 && len(sh.Images) == 0 && len(sh.Spills) == 0 &&
			len(sh.Shapes) == 0 && len(sh.Slicers) == 0 && len(sh.Sparklines) == 0 {
			if err := writeSheetStreaming(f, wb, sh, styleExportCache); err != nil {
				return nil, nil, fmt.Errorf("xlsxio: stream write %q: %w", sh.Name, err)
			}
		} else {
			sheetCache := make(map[string]value.Value)
			var writeErr error
			sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
				addr := ref.String()
				v := sh.Grid.RecordToValue(rec)
				if rec.FormulaID != 0 {
					// Write formula without pre-calling SetCellStr (which would leave an SST index in <v>).
					// Exact cached values (<v> and type attr t) are patched into worksheet XML below.
					raw := normalizeExportedFormula(sh.FormulaByID(rec.FormulaID))
					if spillRg, isSpill := sh.Spills[ref]; isSpill && spillRg.Start != spillRg.End {
						fType := excelize.STCellFormulaTypeArray
						refStr := spillRg.Normalize().String()
						writeErr = f.SetCellFormula(sh.Name, addr, raw, excelize.FormulaOpts{
							Type: &fType,
							Ref:  &refStr,
						})
					} else {
						writeErr = f.SetCellFormula(sh.Name, addr, raw)
					}
					if writeErr != nil {
						return false
					}
					if v.Kind != value.KindEmpty {
						sheetCache[addr] = v
					}
				} else {
					switch v.Kind {
					case value.KindNumber:
						writeErr = f.SetCellFloat(sh.Name, addr, v.Num, -1, 64)
					case value.KindString:
						writeErr = f.SetCellStr(sh.Name, addr, v.Str)
					case value.KindBool:
						writeErr = f.SetCellBool(sh.Name, addr, v.Bool)
					case value.KindError:
						writeErr = f.SetCellStr(sh.Name, addr, v.Err.String())
					}
					if writeErr != nil {
						return false
					}
				}
				if sid := sh.EffectiveStyleID(ref, rec.StyleID); sid != style.DefaultStyleID {
					eid, err := exportStyle(f, wb, sid, styleExportCache)
					if err == nil && eid > 0 {
						_ = f.SetCellStyle(sh.Name, addr, addr, eid)
					}
				}
				return true
			})
			if writeErr != nil {
				return nil, nil, fmt.Errorf("xlsxio: write cells on %q: %w", sh.Name, writeErr)
			}
			if len(sheetCache) > 0 {
				formulaCaches[i+1] = sheetCache
			}
		}

		// Export merges.
		for _, m := range sh.Merges {
			n := m.Normalize()
			_ = f.MergeCell(sh.Name, n.Start.String(), n.End.String())
		}

		// Export comments and hyperlinks.
		for ref, text := range sh.Comments {
			_ = f.AddComment(sh.Name, excelize.Comment{
				Cell:   ref.String(),
				Author: authorOf(wb),
				Text:   text,
			})
		}
		for ref, link := range sh.Hyperlinks {
			_ = f.SetCellHyperLink(sh.Name, ref.String(), link, "External")
		}

		// Export AutoFilter range if active.
		if sh.AutoFilterRange != nil {
			n := sh.AutoFilterRange.Normalize()
			_ = f.AutoFilter(sh.Name, n.Start.String()+":"+n.End.String(), nil)
		}

		// Export Data Validations.
		for _, vr := range sh.Validations {
			n := vr.Range.Normalize()
			dv := excelize.NewDataValidation(vr.AllowBlank)
			dv.Sqref = n.String()
			switch vr.Kind {
			case workbook.ValList:
				if err := dv.SetDropList(vr.Options); err == nil {
					_ = f.AddDataValidation(sh.Name, dv)
				}
			case workbook.ValNumberBetween:
				if err := dv.SetRange(vr.Min, vr.Max, excelize.DataValidationTypeDecimal, excelize.DataValidationOperatorBetween); err == nil {
					_ = f.AddDataValidation(sh.Name, dv)
				}
			}
		}

		// Export Conditional Formatting rules.
		for _, cf := range sh.CFRules {
			n := cf.Range.Normalize()
			sqref := n.String()
			switch cf.Kind {
			case workbook.CFColorScale:
				_ = f.SetConditionalFormat(sh.Name, sqref, []excelize.ConditionalFormatOptions{{
					Type:     "3_color_scale",
					Criteria: "=",
					MinType:  "min",
					MidType:  "percentile",
					MidValue: "50",
					MaxType:  "max",
					MinColor: strings.TrimPrefix(nonEmpty(cf.MinColor, "#FCA5A5"), "#"),
					MidColor: strings.TrimPrefix(nonEmpty(cf.MidColor, "#FEF08A"), "#"),
					MaxColor: strings.TrimPrefix(nonEmpty(cf.MaxColor, "#86EFAC"), "#"),
				}})
			case workbook.CFDataBar:
				_ = f.SetConditionalFormat(sh.Name, sqref, []excelize.ConditionalFormatOptions{{
					Type:     "data_bar",
					Criteria: "=",
					MinType:  "min",
					MaxType:  "max",
					BarColor: strings.TrimPrefix(nonEmpty(cf.BarColor, "#3B82F6"), "#"),
				}})
			case workbook.CFDuplicates:
				if fmtID, err := f.NewConditionalStyle(&excelize.Style{
					Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FEE2E2"}},
					Font: &excelize.Font{Color: "991B1B"},
				}); err == nil {
					_ = f.SetConditionalFormat(sh.Name, sqref, []excelize.ConditionalFormatOptions{{
						Type:   "duplicate",
						Format: &fmtID,
					}})
				}
			}
		}

		// Export Structured Tables.
		for _, tbl := range sh.Tables {
			n := tbl.Range.Normalize()
			showHdr := tbl.HasHeaderRow
			showStripes := tbl.ShowRowStripes
			_ = f.AddTable(sh.Name, &excelize.Table{
				Range:          n.String(),
				Name:           tbl.Name,
				StyleName:      "TableStyleMedium9",
				ShowHeaderRow:  &showHdr,
				ShowRowStripes: &showStripes,
			})
		}

		// Export embedded Pictures.
		for _, img := range sh.Images {
			rawBytes, ext := decodeDataURL(img.DataURL, img.Ext)
			if len(rawBytes) == 0 {
				continue
			}
			anchor := img.Anchor
			if !anchor.Valid() {
				anchor = coord.CellRef{Row: 0, Col: 0}
			}
			_ = f.AddPictureFromBytes(sh.Name, anchor.String(), &excelize.Picture{
				Extension: ext,
				File:      rawBytes,
				Format:    &excelize.GraphicOptions{AltText: img.ID},
			})
		}

		// Export charts, shapes, slicers, sparklines and header/footer (after tables: slicers bind to them).
		exportSheetObjects(f, sh)

		// Export custom column widths and row heights.
		for c, props := range sh.ColMeta {
			colName := coord.ColToName(c)
			if props.Width > 0 {
				_ = f.SetColWidth(sh.Name, colName, colName, pixelsToExcelWidth(props.Width))
			}
			if props.Hidden {
				_ = f.SetColVisible(sh.Name, colName, false)
			}
		}
		for r, props := range sh.RowMeta {
			if props.Height > 0 {
				_ = f.SetRowHeight(sh.Name, int(r+1), props.Height*0.75)
			}
			if props.EffectiveHidden() {
				_ = f.SetRowVisible(sh.Name, int(r+1), false)
			}
		}

		// Export row & column outline groups (levels 1..7 + collapsed visibility).
		exportOutlineGroups(f, sh)

		// Export Freeze Panes.
		if sh.Freeze.Rows > 0 || sh.Freeze.Cols > 0 {
			topLeft := coord.CellRef{Row: sh.Freeze.Rows, Col: sh.Freeze.Cols}.String()
			_ = f.SetPanes(sh.Name, &excelize.Panes{
				Freeze:      true,
				Split:       false,
				XSplit:      int(sh.Freeze.Cols),
				YSplit:      int(sh.Freeze.Rows),
				TopLeftCell: topLeft,
				ActivePane:  "bottomRight",
			})
		}

		if sh.TabColor != "" {
			rgb := strings.TrimPrefix(sh.TabColor, "#")
			if len(rgb) == 6 {
				full := "FF" + strings.ToUpper(rgb)
				_ = f.SetSheetProps(sh.Name, &excelize.SheetPropsOptions{TabColorRGB: &full})
			}
		}
		if sh.Protected {
			_ = f.ProtectSheet(sh.Name, &excelize.SheetProtectionOptions{
				SelectLockedCells:   true,
				SelectUnlockedCells: true,
			})
		}
		if sh.Hidden {
			_ = f.SetSheetVisible(sh.Name, false)
		}
		if sh.ID == wb.ActiveSheetID {
			if idx, err := f.GetSheetIndex(sh.Name); err == nil {
				f.SetActiveSheet(idx)
			}
		}
	}

	exportTimelines(f, wb)
	exportWatches(f, wb)
	exportShapeGroups(f, wb)
	exportChartExtras(f, wb)
	for _, sh := range wb.Sheets {
		exportPageSetup(f, sh)
		exportSheetBackground(f, sh)
	}

	// Export workbook-level defined names (Named Ranges).
	for name, refersTo := range wb.Names {
		_ = f.SetDefinedName(&excelize.DefinedName{
			Name:     name,
			RefersTo: refersTo,
		})
	}

	if wb.ProtectStructure {
		_ = f.ProtectWorkbook(&excelize.WorkbookProtectionOptions{
			LockStructure: true,
		})
	}
	return f, formulaCaches, nil
}

func normalizeExcelUnderline(raw string) string {
	switch strings.TrimSpace(raw) {
	case "", "none":
		return style.UnderlineNone
	case "double":
		return style.UnderlineDouble
	case "singleAccounting":
		return style.UnderlineSingleAccounting
	case "doubleAccounting":
		return style.UnderlineDoubleAccounting
	default:
		return style.UnderlineSingle
	}
}

func exportStyle(f *excelize.File, wb *workbook.Workbook, sid uint32, cache map[uint32]int) (int, error) {
	if eid, ok := cache[sid]; ok {
		return eid, nil
	}
	st := wb.Styles.Get(sid)
	es := &excelize.Style{}
	if st.Font != (style.Font{}) {
		es.Font = &excelize.Font{
			Family:    st.Font.Family,
			Size:      float64(st.Font.Size),
			Bold:      st.Font.Bold,
			Italic:    st.Font.Italic,
			Underline: st.Font.EffectiveUnderline(),
			Strike:    st.Font.Strikethrough,
			Color:     strings.TrimPrefix(st.Font.Color, "#"),
		}
	}
	if st.FillColor != "" {
		es.Fill = excelize.Fill{
			Type:    "pattern",
			Pattern: 1,
			Color:   []string{strings.TrimPrefix(st.FillColor, "#")},
		}
	}
	if st.Align != (style.Alignment{}) {
		al := &excelize.Alignment{WrapText: st.Align.WrapText}
		switch st.Align.Horizontal {
		case style.HAlignLeft:
			al.Horizontal = "left"
		case style.HAlignCenter:
			al.Horizontal = "center"
		case style.HAlignRight:
			al.Horizontal = "right"
		}
		switch st.Align.Vertical {
		case style.VAlignTop:
			al.Vertical = "top"
		case style.VAlignBottom:
			al.Vertical = "bottom"
		default:
			al.Vertical = "center"
		}
		if st.Align.Rotation != 0 {
			if st.Align.Rotation < 0 {
				al.TextRotation = 90 + int(-st.Align.Rotation)
			} else {
				al.TextRotation = int(st.Align.Rotation)
			}
		}
		es.Alignment = al
	}
	if st.NumFmt != "" {
		nf := st.NumFmt
		es.CustomNumFmt = &nf
	}
	addBorder := func(side string, b style.BorderSide) {
		if b.Line == style.BorderNone {
			return
		}
		col := strings.TrimPrefix(b.Color, "#")
		if col == "" {
			col = "000000"
		}
		es.Border = append(es.Border, excelize.Border{
			Type:  side,
			Color: col,
			Style: mapStyleBorderLine(b.Line),
		})
	}
	addBorder("top", st.Borders.Top)
	addBorder("right", st.Borders.Right)
	addBorder("bottom", st.Borders.Bottom)
	addBorder("left", st.Borders.Left)

	eid, err := f.NewStyle(es)
	if err != nil {
		return 0, err
	}
	cache[sid] = eid
	return eid, nil
}

func normalizeHexColor(c string) string {
	c = strings.TrimSpace(strings.TrimPrefix(c, "#"))
	if len(c) == 8 {
		c = c[2:] // strip ARGB alpha prefix
	}
	if len(c) != 6 {
		return ""
	}
	return "#" + strings.ToUpper(c)
}

func excelWidthToPixels(w float64) float64 {
	return math.Max(24, math.Round(w*7.5+5))
}

func pixelsToExcelWidth(px float64) float64 {
	return math.Max(2, (px-5)/7.5)
}

func mapExcelBorderLine(s int) style.BorderLine {
	switch s {
	case 1:
		return style.BorderThin
	case 2:
		return style.BorderMedium
	case 3:
		return style.BorderDashed
	case 4:
		return style.BorderDotted
	case 5:
		return style.BorderThick
	case 6:
		return style.BorderDouble
	default:
		return style.BorderNone
	}
}

func mapStyleBorderLine(l style.BorderLine) int {
	switch l {
	case style.BorderThin:
		return 1
	case style.BorderMedium:
		return 2
	case style.BorderDashed:
		return 3
	case style.BorderDotted:
		return 4
	case style.BorderThick:
		return 5
	case style.BorderDouble:
		return 6
	default:
		return 0
	}
}

func nonEmpty(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func builtinNumFmt(id int) string {
	switch id {
	case 1:
		return "0"
	case 2:
		return "0.00"
	case 3:
		return "#,##0"
	case 4:
		return "#,##0.00"
	case 9:
		return "0%"
	case 10:
		return "0.00%"
	case 14:
		return "dd.mm.yyyy"
	case 22:
		return "dd.mm.yyyy hh:mm"
	default:
		return ""
	}
}

func decodeDataURL(dataURL, fallbackExt string) ([]byte, string) {
	ext := fallbackExt
	if ext == "" {
		ext = ".png"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	idx := strings.Index(dataURL, ",")
	if idx < 0 {
		return nil, ext
	}
	header := strings.ToLower(dataURL[:idx])
	switch {
	case strings.Contains(header, "image/jpeg") || strings.Contains(header, "image/jpg"):
		ext = ".jpg"
	case strings.Contains(header, "image/gif"):
		ext = ".gif"
	case strings.Contains(header, "image/png"):
		ext = ".png"
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[idx+1:])
	if err != nil {
		return nil, ext
	}
	return raw, ext
}

func writeSheetStreaming(f *excelize.File, wb *workbook.Workbook, sh *workbook.Sheet, styleExportCache map[uint32]int) error {
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return nil
	}
	sw, err := f.NewStreamWriter(sh.Name)
	if err != nil {
		return err
	}
	numCols := int(bounds.End.Col - bounds.Start.Col + 1)
	rowBuf := make([]any, numCols)

	for r := bounds.Start.Row; r <= bounds.End.Row; r++ {
		hasAny := false
		for c := 0; c < numCols; c++ {
			ref := coord.CellRef{Row: r, Col: bounds.Start.Col + int32(c)}
			rec := sh.Grid.GetRecord(ref)
			if rec.FormulaID == 0 && rec.Kind == value.KindEmpty && rec.StyleID == style.DefaultStyleID {
				rowBuf[c] = nil
				continue
			}
			hasAny = true
			var val any
			v := sh.Grid.RecordToValue(rec)
			switch v.Kind {
			case value.KindNumber:
				val = v.Num
			case value.KindString:
				val = v.Str
			case value.KindBool:
				val = v.Bool
			case value.KindError:
				val = v.Err.String()
			}
			var formulaStr string
			if rec.FormulaID != 0 {
				formulaStr = normalizeExportedFormula(sh.FormulaByID(rec.FormulaID))
			}
			var eid int
			if rec.StyleID != style.DefaultStyleID {
				if id, sErr := exportStyle(f, wb, rec.StyleID, styleExportCache); sErr == nil && id > 0 {
					eid = id
				}
			}
			if formulaStr != "" || eid > 0 {
				rowBuf[c] = excelize.Cell{StyleID: eid, Formula: formulaStr, Value: val}
			} else {
				rowBuf[c] = val
			}
		}
		if hasAny {
			anchor := coord.CellRef{Row: r, Col: bounds.Start.Col}.String()
			if err := sw.SetRow(anchor, rowBuf); err != nil {
				return err
			}
		}
	}
	return sw.Flush()
}

func normalizeImportedFormula(raw string) string {
	if !strings.Contains(strings.ToLower(raw), "_xlfn.") && !strings.Contains(strings.ToLower(raw), "_xlws.") {
		return raw
	}
	parsed, err := parser.Parse(raw)
	if err != nil {
		return raw
	}
	cleaned := ast.RewriteFuncNames(parsed, funcs.StripXLFNPrefix)
	return "=" + cleaned.Format()
}

func normalizeExportedFormula(raw string) string {
	parsed, err := parser.Parse(raw)
	if err != nil {
		return strings.TrimPrefix(raw, "=")
	}
	exported := ast.RewriteFuncNames(parsed, funcs.ToXLSXFuncName)
	return exported.Format()
}

// exportLineStyles writes whole-column and whole-row styles and reports whether there were any.
func exportLineStyles(f *excelize.File, wb *workbook.Workbook, sh *workbook.Sheet, cache map[uint32]int) bool {
	found := false
	cols := make([]int32, 0)
	for c, p := range sh.ColMeta {
		if p.StyleID != 0 {
			cols = append(cols, c)
		}
	}
	slices.Sort(cols)
	for _, c := range cols {
		if xid, err := exportStyle(f, wb, sh.ColMeta[c].StyleID, cache); err == nil {
			name := coord.ColToName(c)
			_ = f.SetColStyle(sh.Name, name, xid)
			found = true
		}
	}
	rows := make([]int32, 0)
	for r, p := range sh.RowMeta {
		if p.StyleID != 0 {
			rows = append(rows, r)
		}
	}
	slices.Sort(rows)
	for _, r := range rows {
		if xid, err := exportStyle(f, wb, sh.RowMeta[r].StyleID, cache); err == nil {
			_ = f.SetRowStyle(sh.Name, int(r+1), int(r+1), xid)
			found = true
		}
	}
	return found
}
