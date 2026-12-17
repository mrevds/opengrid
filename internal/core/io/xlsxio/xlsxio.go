// Package xlsxio provides native .xlsx import and atomic export powered by excelize.
package xlsxio

import (
	"archive/zip"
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
		onProgress("Unpacking .xlsx archive...", 10)
	}
	if password == "" {
		zrc, err := zip.OpenReader(path)
		if err != nil {
			// Might be an encrypted .xlsx or malformed file; fall back to excelize for accurate error/decryption.
			f, eErr := excelize.OpenFile(path)
			if eErr != nil {
				return nil, fmt.Errorf("xlsxio: open %q: %w", path, eErr)
			}
			_ = f.Close()
			return nil, fmt.Errorf("xlsxio: open %q: %w", path, err)
		}
		defer func() { _ = zrc.Close() }()
		wb, err := readFromZip(&zrc.Reader, func() (*excelize.File, error) {
			return excelize.OpenFile(path)
		}, onProgress)
		if err != nil {
			return nil, err
		}
		wb.FilePath = path
		return wb, nil
	}

	decrypted, err := decryptFileBytes(path, password)
	if err != nil {
		return nil, fmt.Errorf("xlsxio: open %q: %w", path, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(decrypted), int64(len(decrypted)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: open %q: %w", path, err)
	}
	wb, err := readFromZip(zr, func() (*excelize.File, error) {
		return excelize.OpenReader(bytes.NewReader(decrypted))
	}, onProgress)
	if err != nil {
		return nil, err
	}
	wb.FilePath = path
	return wb, nil
}

func decryptFileBytes(path, password string) ([]byte, error) {
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return excelize.Decrypt(rawBytes, &excelize.Options{Password: password})
}

// Read parses an .xlsx stream from r into a Workbook.
func Read(r io.Reader) (*workbook.Workbook, error) {
	switch src := r.(type) {
	case *bytes.Reader:
		zr, err := zip.NewReader(src, src.Size())
		if err != nil {
			return nil, fmt.Errorf("xlsxio: open reader: %w", err)
		}
		return readFromZip(zr, func() (*excelize.File, error) {
			if _, sErr := src.Seek(0, io.SeekStart); sErr != nil {
				return nil, sErr
			}
			return excelize.OpenReader(src)
		}, nil)
	case *bytes.Buffer:
		rawBytes := src.Bytes()
		zr, err := zip.NewReader(bytes.NewReader(rawBytes), int64(len(rawBytes)))
		if err != nil {
			return nil, fmt.Errorf("xlsxio: open reader: %w", err)
		}
		return readFromZip(zr, func() (*excelize.File, error) {
			return excelize.OpenReader(bytes.NewReader(rawBytes))
		}, nil)
	case *os.File:
		if fi, sErr := src.Stat(); sErr == nil && fi.Mode().IsRegular() && fi.Size() >= 0 {
			zr, err := zip.NewReader(src, fi.Size())
			if err != nil {
				return nil, fmt.Errorf("xlsxio: open reader: %w", err)
			}
			return readFromZip(zr, func() (*excelize.File, error) {
				if _, seekErr := src.Seek(0, io.SeekStart); seekErr != nil {
					return nil, seekErr
				}
				return excelize.OpenReader(src)
			}, nil)
		}
	}

	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read stream: %w", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(rawBytes), int64(len(rawBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: open reader: %w", err)
	}
	return readFromZip(zr, func() (*excelize.File, error) {
		return excelize.OpenReader(bytes.NewReader(rawBytes))
	}, nil)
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
	if outBytes, err = patchDynamicArrays(outBytes, wb); err != nil {
		return err
	}
	if outBytes, err = patchSheetProtection(outBytes, wb); err != nil {
		return err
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
	if outBytes, err = patchDynamicArrays(outBytes, wb); err != nil {
		return err
	}
	if outBytes, err = patchSheetProtection(outBytes, wb); err != nil {
		return err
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

// authorOf returns the user-configured author name or OpenGrid.
const defaultAuthor = "OpenGrid"

func authorOf(wb *workbook.Workbook) string {
	if a := strings.TrimSpace(wb.Author); a != "" {
		return a
	}
	return defaultAuthor
}

// toExcelize converts wb into an excelize.File plus a map of cached formula values.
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

		// Fast StreamWriter export path for giant data sheets (>50,000 cells) without complex overlays.
		useStream := sh.Grid.Count() > 50_000 && len(sh.Charts) == 0 &&
			len(sh.Comments) == 0 && len(sh.Threads) == 0 && sh.Pivot == nil && len(sh.EmbeddedPivots) == 0 && len(sh.Images) == 0 && len(sh.Spills) == 0 &&
			len(sh.DynamicArrays) == 0 && len(sh.Shapes) == 0 && len(sh.Slicers) == 0 && len(sh.Sparklines) == 0 &&
			len(sh.RichTexts) == 0
		// Whole-column/row styles go first: excelize's SetColStyle/SetRowStyle restyle existing cells.
		if !useStream {
			exportLineStyles(f, wb, sh, styleExportCache)
		}
		streamed := false // merges, tables and layout of a streamed sheet are written by writeSheetStreaming
		if useStream {
			if err := writeSheetStreaming(f, wb, sh, styleExportCache); err != nil {
				return nil, nil, fmt.Errorf("xlsxio: stream write %q: %w", sh.Name, err)
			}
			streamed = true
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
					if isDynamicArrayAnchor(sh, ref, rec, raw) {
						fType := excelize.STCellFormulaTypeArray
						refStr := addr
						if spillRg, ok := sh.Spills[ref]; ok && spillRg.Start != spillRg.End {
							refStr = spillRg.Normalize().String()
						}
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
						if writeErr == nil {
							writeErr = exportRichText(f, sh, ref, v.Str)
						}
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
			if streamed {
				break
			}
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
		if !streamed { // a streamed sheet gets these before its first row, see writeSheetStreaming
			exportHyperlinksFilterValidations(f, wb, sh)
		}

		// Conditional formatting rules are written by condfmt_xml.go in patchSheetExtras
		// so all rule kinds, dxfs colors, priority, and stopIfTrue roundtrip faithfully.

		// Export Structured Tables.
		for _, tbl := range sh.Tables {
			if streamed {
				break
			}
			_ = f.AddTable(sh.Name, exportTableSpec(tbl))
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
			if streamed {
				break
			}
			colName := coord.ColToName(c)
			if props.Width > 0 {
				_ = f.SetColWidth(sh.Name, colName, colName, pixelsToExcelWidth(props.Width))
			}
			if props.Hidden {
				_ = f.SetColVisible(sh.Name, colName, false)
			}
		}
		for r, props := range sh.RowMeta {
			if streamed {
				break
			}
			if props.Height > 0 {
				_ = f.SetRowHeight(sh.Name, int(r+1), props.Height*0.75)
			}
			if props.EffectiveHidden() {
				_ = f.SetRowVisible(sh.Name, int(r+1), false)
			}
		}

		// Export row & column outline groups (levels 1..7 + collapsed visibility).
		if !streamed {
			exportOutlineGroups(f, sh)
		}

		// Export Freeze Panes.
		if !streamed && (sh.Freeze.Rows > 0 || sh.Freeze.Cols > 0) {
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

		if sh.TabColor != "" && !streamed {
			rgb := strings.TrimPrefix(sh.TabColor, "#")
			if len(rgb) == 6 {
				full := "FF" + strings.ToUpper(rgb)
				_ = f.SetSheetProps(sh.Name, &excelize.SheetPropsOptions{TabColorRGB: &full})
			}
		}
		if sh.Protected && !streamed {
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
			Name:     wb.DisplayName(name),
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
		if st.Font.Theme.Set() && themeRefStillMatches(wb.Theme, st.Font.Theme, st.Font.Color) {
			idx := int(st.Font.Theme.Slot - 1)
			es.Font.ColorTheme = &idx
			es.Font.ColorTint = st.Font.Theme.Tint
			es.Font.Color = ""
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
	case 5:
		return `"$"#,##0_);("$"#,##0)`
	case 6:
		return `"$"#,##0_);[Red]("$"#,##0)`
	case 7:
		return `"$"#,##0.00_);("$"#,##0.00)`
	case 8:
		return `"$"#,##0.00_);[Red]("$"#,##0.00)`
	case 9:
		return "0%"
	case 10:
		return "0.00%"
	case 11:
		return "0.00E+00"
	case 12:
		return "# ?/?"
	case 13:
		return "# ??/??"
	case 14:
		return "dd.mm.yyyy"
	case 15:
		return "d-mmm-yy"
	case 16:
		return "d-mmm"
	case 17:
		return "mmm-yy"
	case 18:
		return "h:mm AM/PM"
	case 19:
		return "h:mm:ss AM/PM"
	case 20:
		return "h:mm"
	case 21:
		return "h:mm:ss"
	case 22:
		return "dd.mm.yyyy hh:mm"
	case 37:
		return "#,##0 ;(#,##0)"
	case 38:
		return "#,##0 ;[Red](#,##0)"
	case 39:
		return "#,##0.00;(#,##0.00)"
	case 40:
		return "#,##0.00;[Red](#,##0.00)"
	case 41:
		return `_(* #,##0_);_(* (#,##0);_(* "-"_);_(@_)`
	case 42:
		return `_("$"* #,##0_);_("$"* (#,##0);_("$"* "-"_);_(@_)`
	case 43:
		return `_(* #,##0.00_);_(* (#,##0.00);_(* "-"??_);_(@_)`
	case 44:
		return `_("$"* #,##0.00_);_("$"* (#,##0.00);_("$"* "-"??_);_(@_)`
	case 45:
		return "mm:ss"
	case 46:
		return "[h]:mm:ss"
	case 47:
		return "mm:ss.0"
	case 48:
		return "##0.0E+0"
	case 49:
		return "@"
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

// exportHyperlinksFilterValidations writes hyperlinks, the AutoFilter range and Data Validation.
func exportHyperlinksFilterValidations(f *excelize.File, wb *workbook.Workbook, sh *workbook.Sheet) {
	for ref, link := range sh.Hyperlinks {
		_ = f.SetCellHyperLink(sh.Name, ref.String(), link, "External")
	}
	if sh.AutoFilterRange != nil {
		n := sh.AutoFilterRange.Normalize()
		_ = f.AutoFilter(sh.Name, n.Start.String()+":"+n.End.String(), nil)
	}
	exportValidations(f, wb, sh)
}

func writeSheetStreaming(f *excelize.File, wb *workbook.Workbook, sh *workbook.Sheet, styleExportCache map[uint32]int) error {
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return nil
	}
	// Sheet-level properties live in the worksheet header that the stream writer emits on its own,
	// so they must be set before the first row (calling the File methods afterwards is a no-op).
	exportHyperlinksFilterValidations(f, wb, sh)
	if sh.TabColor != "" {
		if rgb := strings.TrimPrefix(sh.TabColor, "#"); len(rgb) == 6 {
			full := "FF" + strings.ToUpper(rgb)
			_ = f.SetSheetProps(sh.Name, &excelize.SheetPropsOptions{TabColorRGB: &full})
		}
	}
	if sh.Protected {
		_ = f.ProtectSheet(sh.Name, &excelize.SheetProtectionOptions{SelectLockedCells: true, SelectUnlockedCells: true})
	}
	sw, err := f.NewStreamWriter(sh.Name)
	if err != nil {
		return err
	}
	rowOpts, extraRows := streamSheetLayout(f, sw, wb, sh, styleExportCache)
	numCols := int(bounds.End.Col - bounds.Start.Col + 1)
	rowBuf := make([]any, numCols)
	emptyRow := make([]any, numCols)
	firstRow := bounds.Start.Row
	if len(extraRows) > 0 && extraRows[0] < firstRow {
		firstRow = extraRows[0]
	}
	lastRow := bounds.End.Row
	if len(extraRows) > 0 && extraRows[len(extraRows)-1] > lastRow {
		lastRow = extraRows[len(extraRows)-1]
	}
	for r := firstRow; r <= lastRow; r++ {
		hasAny := false
		inBounds := r >= bounds.Start.Row && r <= bounds.End.Row
		for c := 0; c < numCols; c++ {
			rowBuf[c] = nil
			if !inBounds {
				continue
			}
			ref := coord.CellRef{Row: r, Col: bounds.Start.Col + int32(c)}
			rec := sh.Grid.GetRecord(ref)
			if rec.FormulaID == 0 && rec.Kind == value.KindEmpty && rec.StyleID == style.DefaultStyleID {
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
		opt, hasOpt := rowOpts[r]
		if !hasAny && !hasOpt {
			continue
		}
		anchor := coord.CellRef{Row: r, Col: bounds.Start.Col}.String()
		vals := rowBuf
		if !hasAny {
			vals = emptyRow
		}
		var err error
		if hasOpt {
			err = sw.SetRow(anchor, vals, opt)
		} else {
			err = sw.SetRow(anchor, vals)
		}
		if err != nil {
			return err
		}
	}
	for _, m := range sh.Merges {
		n := m.Normalize()
		if err := sw.MergeCell(n.Start.String(), n.End.String()); err != nil {
			return err
		}
	}
	for _, tbl := range sh.Tables {
		if err := sw.AddTable(exportTableSpec(tbl)); err != nil {
			return err
		}
	}
	return sw.Flush()
}

// streamSheetLayout applies column widths/visibility/styles/outline levels and freeze panes to the
// stream writer, and returns the per-row options (height, hidden, style, outline level) plus the
// sorted list of rows that only carry such options.
func streamSheetLayout(f *excelize.File, sw *excelize.StreamWriter, wb *workbook.Workbook, sh *workbook.Sheet, cache map[uint32]int) (map[int32]excelize.RowOpts, []int32) {
	if sh.Freeze.Rows > 0 || sh.Freeze.Cols > 0 {
		_ = sw.SetPanes(&excelize.Panes{
			Freeze:      true,
			XSplit:      int(sh.Freeze.Cols),
			YSplit:      int(sh.Freeze.Rows),
			TopLeftCell: coord.CellRef{Row: sh.Freeze.Rows, Col: sh.Freeze.Cols}.String(),
			ActivePane:  "bottomRight",
		})
	}
	colLevels, colCollapsed := outlineLevels(sh.ColGroups)
	cols := make(map[int32]struct{})
	for c, p := range sh.ColMeta {
		if p.Width > 0 || p.Hidden || p.StyleID != 0 {
			cols[c] = struct{}{}
		}
	}
	for c := range colLevels {
		cols[c] = struct{}{}
	}
	for c := range cols {
		p := sh.ColMeta[c]
		n := int(c) + 1
		if p.Width > 0 {
			_ = sw.SetColWidth(n, n, pixelsToExcelWidth(p.Width))
		}
		if p.Hidden || colCollapsed[c] {
			_ = sw.SetColVisible(n, n, false)
		}
		if p.StyleID != 0 {
			if xid, err := exportStyle(f, wb, p.StyleID, cache); err == nil {
				_ = sw.SetColStyle(n, n, xid)
			}
		}
		if lvl := colLevels[c]; lvl > 0 {
			_ = sw.SetColOutlineLevel(n, lvl)
		}
	}
	rowLevels, rowCollapsed := outlineLevels(sh.RowGroups)
	opts := make(map[int32]excelize.RowOpts)
	for r, p := range sh.RowMeta {
		o := excelize.RowOpts{Hidden: p.EffectiveHidden() || rowCollapsed[r]}
		if p.Height > 0 {
			o.Height = p.Height * 0.75
		}
		if p.StyleID != 0 {
			if xid, err := exportStyle(f, wb, p.StyleID, cache); err == nil {
				o.StyleID = xid
			}
		}
		o.OutlineLevel = int(rowLevels[r])
		if o != (excelize.RowOpts{}) {
			opts[r] = o
		}
	}
	for r, lvl := range rowLevels {
		o := opts[r]
		o.OutlineLevel = int(lvl)
		o.Hidden = o.Hidden || rowCollapsed[r]
		opts[r] = o
	}
	for r := range rowCollapsed {
		o := opts[r]
		o.Hidden = true
		opts[r] = o
	}
	extra := make([]int32, 0, len(opts))
	for r := range opts {
		extra = append(extra, r)
	}
	slices.Sort(extra)
	return opts, extra
}

// outlineLevels returns the nesting level (1..7) of every row/column inside the groups and the
// set of lines hidden by collapsed groups.
func outlineLevels(groups []workbook.OutlineGroup) (map[int32]uint8, map[int32]bool) {
	levels := make(map[int32]uint8)
	collapsed := make(map[int32]bool)
	for _, g := range groups {
		lo, hi := g.Start, g.End
		if lo > hi {
			lo, hi = hi, lo
		}
		for i := lo; i <= hi; i++ {
			if levels[i] < maxOutlineLevel {
				levels[i]++
			}
			if g.Collapsed {
				collapsed[i] = true
			}
		}
	}
	return levels, collapsed
}

// exportTableSpec maps a structured table to excelize's table definition.
func exportTableSpec(tbl workbook.TableSpec) *excelize.Table {
	n := tbl.Range.Normalize()
	showHdr := tbl.HasHeaderRow
	showStripes := tbl.ShowRowStripes
	return &excelize.Table{
		Range:          n.String(),
		Name:           tbl.Name,
		StyleName:      "TableStyleMedium9",
		ShowHeaderRow:  &showHdr,
		ShowRowStripes: &showStripes,
	}
}

func normalizeExportedFormula(raw string) string {
	parsed, err := parser.Parse(raw)
	if err != nil {
		return strings.TrimPrefix(raw, "=")
	}
	exported := ast.RewriteFuncNames(parsed, funcs.ToXLSXFuncName)
	exported = prefixLambdaParams(exported)
	return exported.Format()
}

// prefixLambdaParams adds the _xlpm. prefix Excel requires on LET variables and LAMBDA
// parameters in the file format (Excel itself writes _xlfn.LET(_xlpm.x,5,_xlpm.x+1)).
func prefixLambdaParams(root ast.Expr) ast.Expr {
	params := map[string]bool{}
	var collect func(e ast.Expr)
	collect = func(e ast.Expr) {
		switch n := e.(type) {
		case *ast.UnaryExpr:
			collect(n.Operand)
		case *ast.BinaryExpr:
			collect(n.Left)
			collect(n.Right)
		case *ast.ParenExpr:
			collect(n.Inner)
		case *ast.CallExpr:
			switch funcs.StripXLFNPrefix(n.Name) {
			case "LAMBDA":
				for i := 0; i < len(n.Args)-1; i++ {
					if nr, ok := n.Args[i].(*ast.NameRefExpr); ok {
						params[strings.ToUpper(nr.Name)] = true
					}
				}
			case "LET":
				for i := 0; i+1 < len(n.Args); i += 2 {
					if nr, ok := n.Args[i].(*ast.NameRefExpr); ok {
						params[strings.ToUpper(nr.Name)] = true
					}
				}
			}
			for _, a := range n.Args {
				collect(a)
			}
		case *ast.InvokeExpr:
			collect(n.Callee)
			for _, a := range n.Args {
				collect(a)
			}
		case *ast.UnionExpr:
			for _, a := range n.Parts {
				collect(a)
			}
		case *ast.ArrayLitExpr:
			for _, row := range n.Rows {
				for _, a := range row {
					collect(a)
				}
			}
		}
	}
	collect(root)
	if len(params) == 0 {
		return root
	}
	var rw func(e ast.Expr) ast.Expr
	rewriteAll := func(in []ast.Expr) []ast.Expr {
		out := make([]ast.Expr, len(in))
		for i, a := range in {
			out[i] = rw(a)
		}
		return out
	}
	rw = func(e ast.Expr) ast.Expr {
		switch n := e.(type) {
		case *ast.NameRefExpr:
			if params[strings.ToUpper(n.Name)] && !strings.HasPrefix(n.Name, "_xlpm.") {
				return &ast.NameRefExpr{Name: "_xlpm." + n.Name}
			}
			return n
		case *ast.UnaryExpr:
			return &ast.UnaryExpr{Op: n.Op, Postfix: n.Postfix, Operand: rw(n.Operand)}
		case *ast.BinaryExpr:
			return &ast.BinaryExpr{Op: n.Op, Left: rw(n.Left), Right: rw(n.Right)}
		case *ast.ParenExpr:
			return &ast.ParenExpr{Inner: rw(n.Inner)}
		case *ast.CallExpr:
			return &ast.CallExpr{Name: n.Name, Args: rewriteAll(n.Args)}
		case *ast.InvokeExpr:
			return &ast.InvokeExpr{Callee: rw(n.Callee), Args: rewriteAll(n.Args)}
		case *ast.UnionExpr:
			return &ast.UnionExpr{Parts: rewriteAll(n.Parts)}
		case *ast.ArrayLitExpr:
			rows := make([][]ast.Expr, len(n.Rows))
			for r, row := range n.Rows {
				rows[r] = rewriteAll(row)
			}
			return &ast.ArrayLitExpr{Rows: rows}
		}
		return e
	}
	return rw(root)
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
