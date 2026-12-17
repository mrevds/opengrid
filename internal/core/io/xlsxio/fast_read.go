package xlsxio

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"path"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unique"
	"unsafe"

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

type zipSheetInfo struct {
	name   string
	path   string
	hidden bool
	sheet  *workbook.Sheet
	meta   worksheetXMLMeta
}

type zipDefinedName struct {
	name         string
	refersTo     string
	localSheetID int
	hasScope     bool
}

type sharedFormulaMaster struct {
	row  int32
	col  int32
	body string
}

// readFromZip streams an .xlsx zip archive directly into a Workbook, avoiding excelize
// sheet DOM materialization. When the workbook contains floating shapes, images, slicers,
// timelines, or custom document properties, a targeted excelize pass imports only those objects.
func readFromZip(
	zr *zip.Reader,
	openExcelize func() (*excelize.File, error),
	onProgress ProgressFunc,
) (*workbook.Workbook, error) {
	if onProgress != nil {
		onProgress("Reading workbook metadata...", 12)
	}

	zipIndex := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		zipIndex[zf.Name] = zf
	}

	theme := extractThemeXML(zr)
	xldaprCM := parseMetadataXLDAPR(zr)
	preserved := extractPreservedParts(zr)
	creator, lastModifiedBy := readDocPropsCore(zipIndex["docProps/core.xml"])
	sheetInfos, activeTab, protectStruct, definedNames, err := readWorkbookManifest(zipIndex)
	if err != nil {
		return nil, err
	}

	if len(sheetInfos) == 0 {
		return workbook.New(), nil
	}

	stylesTbl := style.NewTable()
	defFont, cellStyles, dxfs, resolvedStyles := loadStylesAndDXFs(zipIndex["xl/styles.xml"], theme, stylesTbl)
	persons := parsePersonsXML(zipIndex["xl/persons/person.xml"])
	sst, richSST := readSharedStringsStreamXML(zipIndex["xl/sharedStrings.xml"], theme)

	wb := &workbook.Workbook{
		Styles:                stylesTbl,
		CellStyles:            cellStyles,
		Names:                 make(map[string]string),
		DefaultFont:           defFont,
		Creator:               creator,
		LastModifiedBy:        lastModifiedBy,
		ProtectStructure:      protectStruct,
		Theme:                 theme,
		IsMacroEnabled:        preserved.isMacroEnabled,
		PreservedParts:        preserved.parts,
		PreservedContentTypes: preserved.contentTypes,
		PreservedWorkbookRels: preserved.workbookRels,
	}

	for i := range sheetInfos {
		sh, addErr := wb.AddSheet(sheetInfos[i].name)
		if addErr != nil {
			sh = workbook.NewSheet(fmt.Sprintf("sheet-%d", i+1), sheetInfos[i].name)
			wb.Sheets = append(wb.Sheets, sh)
		}
		sh.Hidden = sheetInfos[i].hidden
		sheetInfos[i].sheet = sh
	}

	if activeTab >= 0 && activeTab < len(wb.Sheets) {
		wb.ActiveSheetID = wb.Sheets[activeTab].ID
	} else {
		wb.ActiveSheetID = wb.Sheets[0].ID
	}

	if onProgress != nil {
		onProgress("Reading worksheets...", 20)
	}

	// Read worksheets concurrently when there are multiple sheets, capped to avoid
	// holding too many uncompressed sheet buffers in memory simultaneously.
	// Note: archive/zip Reader supports concurrent Open/Read on distinct *zip.File entries.
	workers := min(len(sheetInfos), min(runtime.GOMAXPROCS(0), 4))
	if workers <= 1 {
		for i := range sheetInfos {
			basePct := 20 + (i*60)/len(sheetInfos)
			nextPct := 20 + ((i+1)*60)/len(sheetInfos)
			if err := readFastSheet(zr, zipIndex, &sheetInfos[i], sst, richSST, resolvedStyles, xldaprCM, theme, dxfs, persons, onProgress, basePct, nextPct); err != nil {
				return nil, fmt.Errorf("xlsxio: sheet %q: %w", sheetInfos[i].name, err)
			}
		}
	} else {
		var wg sync.WaitGroup
		var firstErr error
		var errOnce sync.Once
		ch := make(chan int, len(sheetInfos))
		for i := range sheetInfos {
			ch <- i
		}
		close(ch)

		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range ch {
					var sheetProg ProgressFunc
					if idx == 0 {
						sheetProg = onProgress
					}
					if sErr := readFastSheet(zr, zipIndex, &sheetInfos[idx], sst, richSST, resolvedStyles, xldaprCM, theme, dxfs, persons, sheetProg, 20, 80); sErr != nil {
						errOnce.Do(func() {
							firstErr = fmt.Errorf("xlsxio: sheet %q: %w", sheetInfos[idx].name, sErr)
						})
						return
					}
				}
			}()
		}
		wg.Wait()
		if firstErr != nil {
			return nil, firstErr
		}
	}

	// Release temporary parsing tables immediately after worksheet parsing completes.
	sst = nil
	richSST = nil
	resolvedStyles = nil
	dxfs = nil
	persons = nil
	xldaprCM = nil

	// Apply named ranges & print area/titles defined names.
	resolveValidationSources(wb)
	for _, dn := range definedNames {
		if dn.name == "" || dn.refersTo == "" {
			continue
		}
		lowerName := strings.ToLower(dn.name)
		if strings.HasPrefix(lowerName, "_xlnm.") {
			if dn.hasScope && dn.localSheetID >= 0 && dn.localSheetID < len(wb.Sheets) {
				applyPrintDefinedName(wb.Sheets[dn.localSheetID], lowerName, dn.refersTo)
			}
			continue
		}
		_ = wb.DefineName(dn.name, dn.refersTo)
	}

	objSeq := 0
	for i := range sheetInfos {
		sh := sheetInfos[i].sheet
		importXMLObjects(sh, sheetInfos[i].meta, &objSeq)
		sheetInfos[i].meta = worksheetXMLMeta{}
		readSheetPivotTables(zr, zipIndex, sheetInfos[i].path, wb, sh)
		sh.EnsureObjectAnchors()
	}
	readQueriesFromZip(zipIndex, wb)
	if dBytes, _ := readZipFileBytes(zipIndex["customXml/opengrid_dashboard.xml"]); len(dBytes) > 0 {
		_ = applyDashboardCustomXML(dBytes, wb)
	}
	if dbBytes, _ := readZipFileBytes(zipIndex[dbConnsXMLPath]); len(dbBytes) > 0 {
		_ = applyDBConnsCustomXML(dbBytes, wb)
	}
	readRichObjectsFromZip(zr, wb)

	// Exotic objects (shapes, images, slicers, timelines, custom properties) are handled by excelize
	// ONLY when those parts actually exist in the archive, keeping common spreadsheets 100% DOM-free.
	if archiveNeedsExoticExcelize(zr, zipIndex) && openExcelize != nil {
		if f, eErr := openExcelize(); eErr == nil && f != nil {
			defer func() { _ = f.Close() }()
			for i := range sheetInfos {
				sh := sheetInfos[i].sheet
				// GetShapes & co. make excelize parse the whole worksheet XML; skip sheets that have no drawing.
				if !sheetHasDrawing(zipIndex, sheetInfos[i].path) {
					continue
				}
				importShapes(f, sh, &objSeq)
				importSlicers(f, sh, &objSeq)
				importPictures(f, sh)
				sh.EnsureObjectAnchors()
			}
			importTimelines(f, wb)
			importWatches(f, wb)
			importShapeGroups(f, wb)
			importChartExtras(f, wb)
		}
	}

	return wb, nil
}

// sheetHasDrawing reports whether the worksheet part has a relationship to a drawing or slicer
// (so shapes, pictures or slicers can exist on it). Unknown layouts answer true to stay safe.
func sheetHasDrawing(zipIndex map[string]*zip.File, sheetPath string) bool {
	p := strings.TrimPrefix(sheetPath, "/")
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return true
	}
	relsPath := p[:i] + "/_rels/" + p[i+1:] + ".rels"
	zf := zipIndex[relsPath]
	if zf == nil {
		return false
	}
	data, err := readZipFileBytes(zf)
	if err != nil {
		return true
	}
	s := string(data)
	return strings.Contains(s, "/drawing") || strings.Contains(s, "slicer") || strings.Contains(s, "/image")
}

func archiveNeedsExoticExcelize(zr *zip.Reader, zipIndex map[string]*zip.File) bool {
	if zipIndex["docProps/custom.xml"] != nil {
		return true
	}
	for _, zf := range zr.File {
		name := zf.Name
		if strings.HasPrefix(name, "xl/slicers/") ||
			strings.HasPrefix(name, "xl/timelines/") ||
			strings.HasPrefix(name, "xl/media/") {
			return true
		}
		if strings.HasPrefix(name, "xl/drawings/drawing") && strings.HasSuffix(name, ".xml") {
			if drawingNeedsExcelize(zf) {
				return true
			}
		}
	}
	return false
}

func drawingNeedsExcelize(zf *zip.File) bool {
	rc, err := zf.Open()
	if err != nil {
		return false
	}
	defer func() { _ = rc.Close() }()

	buf := make([]byte, 32*1024)
	overlap := 0
	for {
		n, rErr := rc.Read(buf[overlap:])
		end := overlap + n
		if end > 0 {
			chunk := buf[:end]
			if bytes.Contains(chunk, []byte(":sp>")) ||
				bytes.Contains(chunk, []byte(":sp ")) ||
				bytes.Contains(chunk, []byte("<sp>")) ||
				bytes.Contains(chunk, []byte("<sp ")) ||
				bytes.Contains(chunk, []byte(":pic>")) ||
				bytes.Contains(chunk, []byte(":pic ")) ||
				bytes.Contains(chunk, []byte("<pic>")) ||
				bytes.Contains(chunk, []byte("<pic ")) ||
				bytes.Contains(chunk, []byte("AlternateContent")) {
				return true
			}
		}
		if rErr != nil {
			break
		}
		const keep = 32
		if end > keep {
			copy(buf[:keep], buf[end-keep:end])
			overlap = keep
		} else {
			overlap = end
		}
	}
	return false
}

func importPictures(f *excelize.File, sh *workbook.Sheet) {
	picCells, err := f.GetPictureCells(sh.Name)
	if err != nil || len(picCells) == 0 {
		return
	}
	picSeq := 0
	for _, cell := range picCells {
		anchor, pErr := coord.ParseA1(cell)
		if pErr != nil {
			continue
		}
		pics, pErr := f.GetPictures(sh.Name, cell)
		if pErr != nil {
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
			dataURL := "data:" + mimeForExt(ext) + ";base64," + base64Encode(pic.File)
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

func base64Encode(data []byte) string {
	// Small helper using encoding/base64 via standard library without extra import clutter.
	const table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	out := make([]byte, ((len(data)+2)/3)*4)
	j := 0
	for i := 0; i < len(data); i += 3 {
		rem := len(data) - i
		var b0, b1, b2 uint32
		b0 = uint32(data[i])
		if rem > 1 {
			b1 = uint32(data[i+1])
		}
		if rem > 2 {
			b2 = uint32(data[i+2])
		}
		v := (b0 << 16) | (b1 << 8) | b2
		out[j] = table[(v>>18)&0x3F]
		out[j+1] = table[(v>>12)&0x3F]
		if rem > 1 {
			out[j+2] = table[(v>>6)&0x3F]
		} else {
			out[j+2] = '='
		}
		if rem > 2 {
			out[j+3] = table[v&0x3F]
		} else {
			out[j+3] = '='
		}
		j += 4
	}
	return string(out)
}

var (
	fastBufioReaderPool = sync.Pool{
		New: func() any {
			return bufio.NewReaderSize(nil, 256*1024)
		},
	}
	fastScannerBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 512*1024)
			return &b
		},
	}
)

func acquireBufioReader(r io.Reader) *bufio.Reader {
	br := fastBufioReaderPool.Get().(*bufio.Reader)
	br.Reset(r)
	return br
}

func releaseBufioReader(br *bufio.Reader) {
	br.Reset(nil)
	fastBufioReaderPool.Put(br)
}

func acquireScannerBuf() *[]byte {
	return fastScannerBufPool.Get().(*[]byte)
}

func releaseScannerBuf(bp *[]byte) {
	if bp != nil && cap(*bp) <= 4<<20 {
		fastScannerBufPool.Put(bp)
	}
}

func readZipFileBytes(zf *zip.File) ([]byte, error) {
	if zf == nil {
		return nil, nil
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	if zf.UncompressedSize64 > 0 && zf.UncompressedSize64 <= 16<<20 {
		buf := make([]byte, 0, int(zf.UncompressedSize64)+1)
		for {
			if len(buf) == cap(buf) {
				nb := make([]byte, len(buf), max(cap(buf)*2, 512))
				copy(nb, buf)
				buf = nb
			}
			n, rErr := rc.Read(buf[len(buf):cap(buf)])
			buf = buf[:len(buf)+n]
			if rErr != nil {
				if rErr == io.EOF {
					return buf, nil
				}
				return buf, rErr
			}
		}
	}
	return io.ReadAll(rc)
}

func readDocPropsCore(zf *zip.File) (creator, lastModifiedBy string) {
	data, err := readZipFileBytes(zf)
	if err != nil || len(data) == 0 {
		return "", ""
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var tag string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			tag = el.Name.Local
		case xml.CharData:
			switch tag {
			case "creator":
				creator += string(el)
			case "lastModifiedBy":
				lastModifiedBy += string(el)
			}
		case xml.EndElement:
			tag = ""
		}
	}
	return strings.TrimSpace(creator), strings.TrimSpace(lastModifiedBy)
}

func readWorkbookManifest(zipIndex map[string]*zip.File) (sheets []zipSheetInfo, activeTab int, protectStruct bool, definedNames []zipDefinedName, err error) {
	wbData, err := readZipFileBytes(zipIndex["xl/workbook.xml"])
	if err != nil || len(wbData) == 0 {
		return nil, 0, false, nil, fmt.Errorf("xlsxio: missing xl/workbook.xml")
	}
	relsData, _ := readZipFileBytes(zipIndex["xl/_rels/workbook.xml.rels"])
	targets := make(map[string]string)
	if len(relsData) > 0 {
		var rels xmlRels
		if xml.Unmarshal(relsData, &rels) == nil {
			for _, r := range rels.Rel {
				t := strings.TrimPrefix(r.Target, "/")
				if !strings.HasPrefix(t, "xl/") {
					t = path.Clean(path.Join("xl", t))
				}
				targets[r.ID] = t
			}
		}
	}

	var wbDoc struct {
		BookViews struct {
			Views []struct {
				ActiveTab int `xml:"activeTab,attr"`
			} `xml:"workbookView"`
		} `xml:"bookViews"`
		Protection *struct {
			LockStructure string `xml:"lockStructure,attr"`
		} `xml:"workbookProtection"`
		Sheets []struct {
			Name  string `xml:"name,attr"`
			State string `xml:"state,attr"`
			RID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
		DefinedNames []struct {
			Name         string `xml:"name,attr"`
			LocalSheetID *int   `xml:"localSheetId,attr"`
			Value        string `xml:",chardata"`
		} `xml:"definedNames>definedName"`
	}
	if err := xml.Unmarshal(wbData, &wbDoc); err != nil {
		return nil, 0, false, nil, fmt.Errorf("xlsxio: parse xl/workbook.xml: %w", err)
	}

	if len(wbDoc.BookViews.Views) > 0 {
		activeTab = wbDoc.BookViews.Views[0].ActiveTab
	}
	if wbDoc.Protection != nil {
		v := wbDoc.Protection.LockStructure
		protectStruct = v == "1" || strings.EqualFold(v, "true")
	}

	for i, s := range wbDoc.Sheets {
		p := targets[s.RID]
		if p == "" {
			p = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
		hidden := s.State == "hidden" || s.State == "veryHidden"
		sheets = append(sheets, zipSheetInfo{
			name:   s.Name,
			path:   p,
			hidden: hidden,
		})
	}
	for _, dn := range wbDoc.DefinedNames {
		item := zipDefinedName{
			name:     dn.Name,
			refersTo: strings.TrimSpace(dn.Value),
		}
		if dn.LocalSheetID != nil {
			item.hasScope = true
			item.localSheetID = *dn.LocalSheetID
		}
		definedNames = append(definedNames, item)
	}
	return sheets, activeTab, protectStruct, definedNames, nil
}

// --- Fast Styles Reader ---

type xmlColor struct {
	RGB     string  `xml:"rgb,attr"`
	Theme   *int    `xml:"theme,attr"`
	Tint    float64 `xml:"tint,attr"`
	Indexed *int    `xml:"indexed,attr"`
	Auto    bool    `xml:"auto,attr"`
}

// themeOfXMLColor returns the OOXML theme palette reference of c (Slot = theme index + 1).
// Literal RGB and indexed colours carry no theme reference.
func themeOfXMLColor(c *xmlColor) style.ThemeColor {
	if c == nil || c.Theme == nil || normalizeHexColor(c.RGB) != "" || c.Indexed != nil {
		return style.ThemeColor{}
	}
	idx := *c.Theme
	if idx < 0 || idx > 11 {
		return style.ThemeColor{}
	}
	return style.ThemeColor{Slot: int8(idx + 1), Tint: c.Tint}
}

func resolveXMLColor(c *xmlColor, th workbook.Theme, isFont bool) string {
	if c == nil {
		return ""
	}
	if hex := normalizeHexColor(c.RGB); hex != "" {
		return hex
	}
	if c.Theme != nil {
		idx := *c.Theme
		base := ""
		if idx >= 4 && idx-4 < len(th.Accents) && th.Accents[idx-4] != "" {
			base = strings.TrimPrefix(th.Accents[idx-4], "#")
		} else if idx >= 0 && idx < len(officeThemePalette) {
			base = officeThemePalette[idx]
		}
		if base != "" {
			tinted := excelize.ThemeColor(base, c.Tint)
			return normalizeHexColor(tinted)
		}
	}
	if c.Indexed != nil {
		idx := *c.Indexed
		// Indexed 64 is System Foreground; matches excelize font default when auto/64.
		if idx == 64 && isFont {
			return ""
		}
		if idx >= 0 && idx < len(legacyIndexedPalette) {
			return "#" + legacyIndexedPalette[idx]
		}
	}
	return ""
}

func mapXMLBorderStyleName(name string) style.BorderLine {
	switch name {
	case "":
		return style.BorderNone
	case "thin", "hair", "dashDot", "dashDotDot":
		return style.BorderThin
	case "medium", "mediumDashed", "mediumDashDot", "mediumDashDotDot", "slantDashDot":
		return style.BorderMedium
	case "dashed":
		return style.BorderDashed
	case "dotted":
		return style.BorderDotted
	case "thick":
		return style.BorderThick
	case "double":
		return style.BorderDouble
	default:
		return style.BorderThin
	}
}

func loadStylesAndDXFs(
	zf *zip.File,
	th workbook.Theme,
	stylesTbl *style.Table,
) (defFont style.Font, cellStyles []workbook.NamedCellStyle, dxfs []parsedDxf, resolved []uint32) {
	stylesBytes, _ := readZipFileBytes(zf)
	parsedStyles, defFont := readStylesXMLBytes(stylesBytes, th)
	dxfs = parseDxfsFromStylesXML(stylesBytes, th)
	cellStyles = parseCustomCellStylesXML(stylesBytes, th)
	resolved = make([]uint32, len(parsedStyles))
	for i := 1; i < len(parsedStyles); i++ {
		if parsedStyles[i] != (style.Style{}) {
			resolved[i] = stylesTbl.Intern(parsedStyles[i])
		}
	}
	return defFont, cellStyles, dxfs, resolved
}

func readStylesXMLBytes(data []byte, th workbook.Theme) ([]style.Style, style.Font) {
	if len(data) == 0 {
		return nil, style.Font{}
	}

	type xmlBorderSide struct {
		Style string    `xml:"style,attr"`
		Color *xmlColor `xml:"color"`
	}
	var ss struct {
		NumFmts struct {
			Items []struct {
				ID   int    `xml:"numFmtId,attr"`
				Code string `xml:"formatCode,attr"`
			} `xml:"numFmt"`
		} `xml:"numFmts"`
		Fonts struct {
			Items []struct {
				Name *struct {
					Val string `xml:"val,attr"`
				} `xml:"name"`
				Sz *struct {
					Val float64 `xml:"val,attr"`
				} `xml:"sz"`
				B *struct {
					Val *bool `xml:"val,attr"`
				} `xml:"b"`
				I *struct {
					Val *bool `xml:"val,attr"`
				} `xml:"i"`
				Strike *struct {
					Val *bool `xml:"val,attr"`
				} `xml:"strike"`
				U *struct {
					Val string `xml:"val,attr"`
				} `xml:"u"`
				Color *xmlColor `xml:"color"`
			} `xml:"font"`
		} `xml:"fonts"`
		Fills struct {
			Items []struct {
				PatternFill *struct {
					PatternType string    `xml:"patternType,attr"`
					FgColor     *xmlColor `xml:"fgColor"`
				} `xml:"patternFill"`
			} `xml:"fill"`
		} `xml:"fills"`
		Borders struct {
			Items []struct {
				Left   *xmlBorderSide `xml:"left"`
				Right  *xmlBorderSide `xml:"right"`
				Top    *xmlBorderSide `xml:"top"`
				Bottom *xmlBorderSide `xml:"bottom"`
			} `xml:"border"`
		} `xml:"borders"`
		CellXfs struct {
			Items []struct {
				NumFmtID int `xml:"numFmtId,attr"`
				FontID   int `xml:"fontId,attr"`
				FillID   int `xml:"fillId,attr"`
				BorderID int `xml:"borderId,attr"`
				Align    *struct {
					Horizontal   string `xml:"horizontal,attr"`
					Vertical     string `xml:"vertical,attr"`
					WrapText     bool   `xml:"wrapText,attr"`
					TextRotation int    `xml:"textRotation,attr"`
				} `xml:"alignment"`
			} `xml:"xf"`
		} `xml:"cellXfs"`
	}

	if xml.Unmarshal(data, &ss) != nil {
		return nil, style.Font{}
	}

	customFmts := make(map[int]string, len(ss.NumFmts.Items))
	for _, nf := range ss.NumFmts.Items {
		customFmts[nf.ID] = nf.Code
	}

	fonts := make([]style.Font, len(ss.Fonts.Items))
	for i, fn := range ss.Fonts.Items {
		var f style.Font
		if fn.Name != nil {
			f.Family = fn.Name.Val
		}
		if fn.Sz != nil {
			f.Size = float32(fn.Sz.Val)
		}
		if fn.B != nil {
			f.Bold = fn.B.Val == nil || *fn.B.Val
		}
		if fn.I != nil {
			f.Italic = fn.I.Val == nil || *fn.I.Val
		}
		if fn.Strike != nil {
			f.Strikethrough = fn.Strike.Val == nil || *fn.Strike.Val
		}
		if fn.U != nil {
			uVal := fn.U.Val
			if uVal == "" {
				uVal = style.UnderlineSingle
			}
			uNorm := normalizeExcelUnderline(uVal)
			f.Underline = uNorm != style.UnderlineNone
			f.UnderlineStyle = uNorm
		}
		f.Color = resolveXMLColor(fn.Color, th, true)
		f.Theme = themeOfXMLColor(fn.Color)
		fonts[i] = f
	}

	fills := make([]string, len(ss.Fills.Items))
	fillThemes := make([]style.ThemeColor, len(ss.Fills.Items))
	for i, fl := range ss.Fills.Items {
		if fl.PatternFill == nil {
			continue
		}
		pt := fl.PatternFill.PatternType
		if pt == "" || pt == "none" || pt == "gray125" || pt == "gray0625" {
			continue
		}
		fills[i] = resolveXMLColor(fl.PatternFill.FgColor, th, false)
		fillThemes[i] = themeOfXMLColor(fl.PatternFill.FgColor)
	}

	convertSide := func(bs *xmlBorderSide) style.BorderSide {
		if bs == nil || bs.Style == "" || bs.Style == "none" {
			return style.BorderSide{}
		}
		return style.BorderSide{
			Line:  mapXMLBorderStyleName(bs.Style),
			Color: resolveXMLColor(bs.Color, th, false),
			Theme: themeOfXMLColor(bs.Color),
		}
	}
	borders := make([]style.Borders, len(ss.Borders.Items))
	for i, b := range ss.Borders.Items {
		borders[i] = style.Borders{
			Left:   convertSide(b.Left),
			Right:  convertSide(b.Right),
			Top:    convertSide(b.Top),
			Bottom: convertSide(b.Bottom),
		}
	}

	out := make([]style.Style, len(ss.CellXfs.Items))
	for i, xf := range ss.CellXfs.Items {
		var st style.Style
		if xf.FontID >= 0 && xf.FontID < len(fonts) {
			st.Font = fonts[xf.FontID]
		}
		if xf.FillID >= 0 && xf.FillID < len(fills) {
			st.FillColor = fills[xf.FillID]
			st.FillTheme = fillThemes[xf.FillID]
		}
		if xf.BorderID >= 0 && xf.BorderID < len(borders) {
			st.Borders = borders[xf.BorderID]
		}
		if xf.Align != nil {
			switch xf.Align.Horizontal {
			case "left":
				st.Align.Horizontal = style.HAlignLeft
			case "center":
				st.Align.Horizontal = style.HAlignCenter
			case "right":
				st.Align.Horizontal = style.HAlignRight
			}
			switch xf.Align.Vertical {
			case "top":
				st.Align.Vertical = style.VAlignTop
			case "bottom":
				st.Align.Vertical = style.VAlignBottom
			default:
				st.Align.Vertical = style.VAlignMiddle
			}
			st.Align.WrapText = xf.Align.WrapText
			if rot := xf.Align.TextRotation; rot != 0 {
				if rot > 90 && rot <= 180 {
					st.Align.Rotation = int16(-(rot - 90))
				} else if rot >= -90 && rot <= 90 {
					st.Align.Rotation = int16(rot)
				}
			}
		}
		if code, ok := customFmts[xf.NumFmtID]; ok && code != "" {
			st.NumFmt = code
		} else if builtin := builtinNumFmt(xf.NumFmtID); builtin != "" {
			st.NumFmt = builtin
		}
		out[i] = st
	}

	var defFont style.Font
	if len(out) > 0 && (out[0].Font.Family != "" || out[0].Font.Size > 0) {
		defFont = style.Font{Family: out[0].Font.Family, Size: out[0].Font.Size}
	} else if len(fonts) > 0 {
		defFont = style.Font{Family: fonts[0].Family, Size: fonts[0].Size}
	}
	return out, defFont
}

// --- Fast Streaming SharedStrings Reader ---

// Retain reference to readSharedStringsRichXML in richtext.go so static analysis sees it used
// while the single-pass streaming reader below handles both plain and rich shared strings.
var _ = readSharedStringsRichXML

func readSharedStringsStreamXML(zf *zip.File, th workbook.Theme) ([]string, map[int]workbook.RichText) {
	if zf == nil {
		return nil, nil
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, nil
	}
	defer func() { _ = rc.Close() }()

	br := acquireBufioReader(rc)
	defer releaseBufioReader(br)

	bp := acquireScannerBuf()
	buf := *bp
	defer func() {
		*bp = buf
		releaseScannerBuf(bp)
	}()

	pos := 0
	end := 0
	eof := false
	refill := func() error {
		if pos > 0 {
			copy(buf, buf[pos:end])
			end -= pos
			pos = 0
		}
		if end == len(buf) {
			nb := make([]byte, len(buf)*2)
			copy(nb, buf[:end])
			buf = nb
		}
		n, rErr := br.Read(buf[end:])
		end += n
		if rErr == io.EOF {
			eof = true
			return nil
		}
		return rErr
	}

	if rErr := refill(); rErr != nil || end == 0 {
		return nil, nil
	}

	// Pre-allocate slice from uniqueCount / count attribute when present.
	capHint := 0
	hdr := buf[:min(1024, end)]
	if idx := bytes.Index(hdr, []byte(`uniqueCount="`)); idx >= 0 {
		rest := hdr[idx+len(`uniqueCount="`):]
		if q := bytes.IndexByte(rest, '"'); q > 0 {
			capHint, _ = strconv.Atoi(string(rest[:q]))
		}
	} else if idx := bytes.Index(hdr, []byte(`count="`)); idx >= 0 {
		rest := hdr[idx+len(`count="`):]
		if q := bytes.IndexByte(rest, '"'); q > 0 {
			capHint, _ = strconv.Atoi(string(rest[:q]))
		}
	}
	if capHint < 0 {
		capHint = 0
	} else if capHint > 2_000_000 {
		capHint = 2_000_000
	}

	out := make([]string, 0, capHint)
	var richSST map[int]workbook.RichText
	var richBuf strings.Builder
	var rphScratch []byte

	for {
		rel := bytes.Index(buf[pos:end], []byte("<si"))
		if rel < 0 {
			if eof {
				break
			}
			keep := min(2, end-pos)
			pos = end - keep
			if rErr := refill(); rErr != nil {
				break
			}
			continue
		}
		siStart := pos + rel
		for siStart+4 > end {
			if eof {
				break
			}
			pos = siStart
			if rErr := refill(); rErr != nil {
				break
			}
			siStart = pos
		}
		if siStart+4 > end {
			break
		}
		next := buf[siStart+3]
		if next != '>' && next != ' ' && next != '\t' && next != '\r' && next != '\n' && next != '/' {
			pos = siStart + 3
			continue
		}

		// Anchor <si at index 0 so buffer growth preserves siStart and openEnd.
		if siStart > 0 {
			copy(buf, buf[siStart:end])
			end -= siStart
			pos = 0
		}

		openEnd := -1
		searchFrom := 3
		for {
			if idx := bytes.IndexByte(buf[searchFrom:end], '>'); idx >= 0 {
				openEnd = searchFrom + idx
				break
			}
			if eof {
				break
			}
			prevEnd := end
			if rErr := refill(); rErr != nil {
				break
			}
			searchFrom = prevEnd
		}
		if openEnd < 0 {
			break
		}
		if buf[openEnd-1] == '/' {
			out = append(out, "")
			pos = openEnd + 1
			continue
		}

		closeIdx := -1
		searchFrom = openEnd + 1
		for {
			if idx := bytes.Index(buf[searchFrom:end], []byte("</si>")); idx >= 0 {
				closeIdx = searchFrom + idx
				break
			}
			if eof {
				break
			}
			nextSearch := max(openEnd+1, end-4)
			if rErr := refill(); rErr != nil {
				break
			}
			searchFrom = nextSearch
		}
		if closeIdx < 0 {
			break
		}

		siFull := buf[0 : closeIdx+5]
		siBody := buf[openEnd+1 : closeIdx]
		pos = closeIdx + 5

		// Only unmarshal rich runs for <si> entries that actually contain <r> runs.
		if hasOpenTagR(siBody) {
			var si richSI
			if xml.Unmarshal(siFull, &si) == nil && len(si.Runs) >= 2 {
				runs := make(workbook.RichText, 0, len(si.Runs))
				for _, r := range si.Runs {
					runs = append(runs, workbook.RichTextRun{Text: r.Text, Font: richRunFont(r.RPr, th)})
				}
				if richSST == nil {
					richSST = make(map[int]workbook.RichText)
				}
				richSST[len(out)] = runs
			}
		}

		// Strip phonetic guide <rPh>...</rPh> if present before scanning <t>.
		if bytes.Contains(siBody, []byte("<rPh")) {
			siBody = stripRPhBytes(siBody, &rphScratch)
		}

		// Fast path: single plain <t>...</t> with no rich runs.
		firstT := findOpenTagT(siBody, 0)
		if firstT >= 0 {
			tOpenEnd := bytes.IndexByte(siBody[firstT:], '>')
			if tOpenEnd >= 0 {
				if siBody[firstT+tOpenEnd-1] == '/' {
					// Self-closing <t/>
					out = append(out, "")
					continue
				}
				contentStart := firstT + tOpenEnd + 1
				closeT := bytes.Index(siBody[contentStart:], []byte("</t>"))
				if closeT >= 0 {
					secondT := findOpenTagT(siBody, contentStart+closeT+4)
					if secondT < 0 {
						out = append(out, decodeXMLBytes(siBody[contentStart:contentStart+closeT]))
						continue
					}
					// Rich text: concatenate all <t>...</t> runs.
					richBuf.Reset()
					cur := firstT
					for cur >= 0 {
						oe := bytes.IndexByte(siBody[cur:], '>')
						if oe < 0 {
							break
						}
						if siBody[cur+oe-1] != '/' {
							cs := cur + oe + 1
							ct := bytes.Index(siBody[cs:], []byte("</t>"))
							if ct < 0 {
								break
							}
							richBuf.WriteString(decodeXMLBytes(siBody[cs : cs+ct]))
							cur = findOpenTagT(siBody, cs+ct+4)
						} else {
							cur = findOpenTagT(siBody, cur+oe+1)
						}
					}
					out = append(out, richBuf.String())
					continue
				}
			}
		}
		out = append(out, "")
	}
	return out, richSST
}

func hasOpenTagR(b []byte) bool {
	from := 0
	for from < len(b) {
		rel := bytes.Index(b[from:], []byte("<r"))
		if rel < 0 {
			return false
		}
		p := from + rel
		if p+2 < len(b) {
			ch := b[p+2]
			if ch == '>' || ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				return true
			}
		}
		from = p + 2
	}
	return false
}

func stripRPhBytes(b []byte, scratch *[]byte) []byte {
	dst := (*scratch)[:0]
	pos := 0
	for pos < len(b) {
		rel := bytes.Index(b[pos:], []byte("<rPh"))
		if rel < 0 {
			if pos == 0 {
				return b
			}
			dst = append(dst, b[pos:]...)
			break
		}
		start := pos + rel
		if start+4 < len(b) {
			ch := b[start+4]
			if ch != '>' && ch != ' ' && ch != '\t' && ch != '\r' && ch != '\n' && ch != '/' {
				dst = append(dst, b[pos:start+4]...)
				pos = start + 4
				continue
			}
		}
		dst = append(dst, b[pos:start]...)
		if closeRel := bytes.Index(b[start:], []byte("</rPh>")); closeRel >= 0 {
			pos = start + closeRel + 6
		} else {
			pos = len(b)
		}
	}
	*scratch = dst
	return dst
}

func findOpenTagT(b []byte, from int) int {
	for from < len(b) {
		rel := bytes.Index(b[from:], []byte("<t"))
		if rel < 0 {
			return -1
		}
		p := from + rel
		if p+2 < len(b) {
			ch := b[p+2]
			if ch == '>' || ch == ' ' || ch == '/' {
				return p
			}
		}
		from = p + 2
	}
	return -1
}

func decodeXMLBytes(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if bytes.IndexByte(b, '&') < 0 {
		return string(b)
	}
	return html.UnescapeString(unsafeBytesString(b))
}

func unsafeBytesString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// --- Fast Streaming Worksheet Reader ---

func readFastSheet(
	zr *zip.Reader,
	zipIndex map[string]*zip.File,
	info *zipSheetInfo,
	sst []string,
	richSST map[int]workbook.RichText,
	resolvedStyles []uint32,
	xldaprCM map[int]bool,
	th workbook.Theme,
	dxfs []parsedDxf,
	persons map[string]string,
	onProgress ProgressFunc,
	basePct, nextPct int,
) error {
	zf := zipIndex[info.path]
	if zf == nil {
		return nil
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	sh := info.sheet
	meta := worksheetXMLMeta{
		arraySpills: make(map[coord.CellRef]coord.RangeRef),
		rows:        make(map[int32]xmlRowProps),
		cols:        make(map[int32]xmlColProps),
		scanned:     true,
	}

	br := acquireBufioReader(rc)
	defer releaseBufioReader(br)
	hdrBytes, hasSheetData, estRows, err := readUntilSheetData(br)
	if err != nil {
		return err
	}

	if len(hdrBytes) > 0 {
		parseSheetHeaderXML(hdrBytes, sh, &meta, resolvedStyles, th)
	}

	var ftrBytes []byte
	if hasSheetData {
		bw := sh.Grid.NewBulkWriter()
		// Sheet-local SST ID cache: maps sst index -> StringPool ID+1 (0 means not yet interned).
		sstPoolIDs := make([]uint32, len(sst))
		sharedMasters := make(map[int]sharedFormulaMaster)
		var rowsSeen int32

		ftrBytes, rowsSeen, err = parseSheetDataFast(
			br,
			sh,
			bw,
			sst,
			richSST,
			sstPoolIDs,
			resolvedStyles,
			xldaprCM,
			sharedMasters,
			&meta,
			onProgress,
			basePct,
			nextPct,
			estRows,
		)
		if err != nil {
			return err
		}
		_ = rowsSeen
	} else {
		rest, rErr := io.ReadAll(br)
		if rErr != nil {
			return rErr
		}
		ftrBytes = rest
	}

	if len(ftrBytes) > 0 {
		parseSheetFooterXML(hdrBytes, ftrBytes, zr, zipIndex, info.path, sh, &meta, dxfs)
	}

	// Mark secondary cells of dynamic array spills as Spilled=true so RecalcAll will not emit #SPILL!.
	for anchor, rg := range sh.Spills {
		for r := rg.Start.Row; r <= rg.End.Row; r++ {
			for c := rg.Start.Col; c <= rg.End.Col; c++ {
				ref := coord.CellRef{Row: r, Col: c}
				if ref == anchor {
					continue
				}
				rec := sh.Grid.GetRecord(ref)
				if rec.FormulaID == 0 && !rec.IsBlank() && !rec.Spilled {
					rec.Spilled = true
					sh.Grid.SetRecord(ref, rec)
				}
			}
		}
	}

	// Comments, Threaded Comments, Tables, Charts, OutlineGroups, DataTables, Scenarios.
	readSheetComments(zr, zipIndex, info.path, sh)
	readSheetThreadedComments(zr, zipIndex, info.path, sh, persons)
	meta.charts = readSheetCharts(zr, info.path)
	importOutlineGroups(sh, meta)
	importDataTables(sh, meta)
	importScenarios(sh, meta)
	info.meta = meta
	return nil
}

// readUntilSheetData reads header XML before <sheetData> (returning everything up to the '>' of <sheetData>
// or up to EOF if no <sheetData> is present). Returns (header, hasSheetDataBody, estRows, err).
func readUntilSheetData(br *bufio.Reader) ([]byte, bool, int32, error) {
	var hdr []byte
	for {
		chunk, err := br.ReadSlice('>')
		hdr = append(hdr, chunk...)
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			if err == io.EOF {
				return hdr, false, 0, nil
			}
			return nil, false, 0, err
		}
		if len(hdr) >= 11 {
			if idx := bytes.LastIndex(hdr, []byte("<sheetData")); idx >= 0 {
				tail := hdr[idx:]
				if len(tail) > 0 && tail[len(tail)-1] == '>' {
					selfClosing := len(tail) >= 2 && tail[len(tail)-2] == '/'
					var estRows int32
					if dIdx := bytes.Index(hdr[:idx], []byte("<dimension")); dIdx >= 0 {
						dEnd := bytes.IndexByte(hdr[dIdx:idx], '>')
						if dEnd > 0 {
							if rVal, ok := findAttrValue(hdr[dIdx:dIdx+dEnd], "ref"); ok {
								if rg, pErr := coord.ParseRangeA1(string(rVal)); pErr == nil {
									estRows = rg.End.Row + 1
								}
							}
						}
					}
					if selfClosing {
						return hdr[:idx], false, estRows, nil
					}
					return hdr[:idx], true, estRows, nil
				}
			}
		}
	}
}

func parseSheetHeaderXML(hdrBytes []byte, sh *workbook.Sheet, meta *worksheetXMLMeta, resolvedStyles []uint32, th workbook.Theme) {
	// Ensure well-formed root closing for xml.Decoder.
	buf := make([]byte, 0, len(hdrBytes)+16)
	buf = append(buf, hdrBytes...)
	if !bytes.Contains(buf, []byte("</worksheet>")) {
		buf = append(buf, "</worksheet>"...)
	}
	dec := xml.NewDecoder(bytes.NewReader(buf))
	inSheetPr := false
	inSheetView := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "sheetPr":
				inSheetPr = true
			case "tabColor":
				if inSheetPr {
					var c xmlColor
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "rgb":
							c.RGB = a.Value
						case "theme":
							if n, e := strconv.Atoi(a.Value); e == nil {
								c.Theme = &n
							}
						case "tint":
							c.Tint, _ = strconv.ParseFloat(a.Value, 64)
						case "indexed":
							if n, e := strconv.Atoi(a.Value); e == nil {
								c.Indexed = &n
							}
						}
					}
					if hex := resolveXMLColor(&c, th, false); hex != "" {
						sh.TabColor = hex
					}
				}
			case "pageSetUpPr":
				if inSheetPr {
					for _, a := range el.Attr {
						if a.Name.Local == "fitToPage" && (a.Value == "1" || strings.EqualFold(a.Value, "true")) {
							sh.PageSetup.FitToPage = true
							sh.PageSetup.Custom = true
							if sh.PageSetup.Paper == "" {
								sh.PageSetup.Paper = "A4"
							}
						}
					}
				}
			case "sheetView":
				inSheetView = true
			case "pane":
				if inSheetView {
					var xSplit, ySplit int32
					frozen := false
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "xSplit":
							if n, e := strconv.Atoi(a.Value); e == nil {
								xSplit = int32(n)
							}
						case "ySplit":
							if n, e := strconv.Atoi(a.Value); e == nil {
								ySplit = int32(n)
							}
						case "state":
							frozen = a.Value == "frozen" || a.Value == "frozenSplit"
						}
					}
					if frozen && (xSplit > 0 || ySplit > 0) {
						sh.Freeze = workbook.FreezePanes{Rows: ySplit, Cols: xSplit}
					}
				}
			case "col":
				var cMin, cMax int
				var width float64
				var cp xmlColProps
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "min":
						cMin, _ = strconv.Atoi(a.Value)
					case "max":
						cMax, _ = strconv.Atoi(a.Value)
					case "width":
						width, _ = strconv.ParseFloat(a.Value, 64)
					case "hidden":
						cp.hidden = a.Value == "1" || a.Value == "true"
					case "outlineLevel":
						if n, e := strconv.Atoi(a.Value); e == nil && n > 0 {
							cp.outlineLevel = uint8(min(n, maxOutlineLevel))
						}
					case "collapsed":
						cp.collapsed = a.Value == "1" || a.Value == "true"
					case "style":
						cp.style, _ = strconv.Atoi(a.Value)
					}
				}
				if cMin >= 1 && cMax >= cMin && cMax-cMin < 2048 {
					hasNonDefaultW := width > 0 && math.Abs(width-9.140625) > 0.5
					for c := cMin; c <= cMax && c <= int(coord.MaxCols); c++ {
						colIdx := int32(c - 1)
						if hasNonDefaultW && colIdx <= 256 {
							p := sh.ColMeta[colIdx]
							p.Width = excelWidthToPixels(width)
							sh.ColMeta[colIdx] = p
						}
						if cp.style > 0 && cp.style < len(resolvedStyles) && resolvedStyles[cp.style] != style.DefaultStyleID {
							p := sh.ColMeta[colIdx]
							p.StyleID = resolvedStyles[cp.style]
							sh.ColMeta[colIdx] = p
						}
						if cp.hidden {
							p := sh.ColMeta[colIdx]
							p.Hidden = true
							sh.ColMeta[colIdx] = p
						}
						if cp.hidden || cp.outlineLevel > 0 || cp.collapsed || cp.style > 0 {
							cur := meta.cols[colIdx]
							cur.hidden = cur.hidden || cp.hidden
							if cp.outlineLevel > cur.outlineLevel {
								cur.outlineLevel = cp.outlineLevel
							}
							cur.collapsed = cur.collapsed || cp.collapsed
							if cp.style > 0 {
								cur.style = cp.style
							}
							meta.cols[colIdx] = cur
						}
					}
				}
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "sheetPr":
				inSheetPr = false
			case "sheetView":
				inSheetView = false
			}
		}
	}
}

// sheetDataScanner scans <sheetData>...</sheetData> with minimal allocations using buffered reads.
type sheetDataScanner struct {
	br     *bufio.Reader
	bufPtr *[]byte
	buf    []byte
	pos    int
	end    int
	eof    bool
}

func newSheetDataScanner(br *bufio.Reader) *sheetDataScanner {
	bp := acquireScannerBuf()
	return &sheetDataScanner{
		br:     br,
		bufPtr: bp,
		buf:    *bp,
	}
}

func (s *sheetDataScanner) close() {
	if s.bufPtr != nil {
		*s.bufPtr = s.buf
		releaseScannerBuf(s.bufPtr)
		s.bufPtr = nil
		s.buf = nil
	}
}

func (s *sheetDataScanner) refill() error {
	if s.pos > 0 {
		copy(s.buf, s.buf[s.pos:s.end])
		s.end -= s.pos
		s.pos = 0
	}
	if s.end == len(s.buf) {
		nb := make([]byte, len(s.buf)*2)
		copy(nb, s.buf[:s.end])
		s.buf = nb
	}
	n, err := s.br.Read(s.buf[s.end:])
	s.end += n
	if err == io.EOF {
		s.eof = true
		return nil
	}
	return err
}

// nextToken returns the next XML token inside <sheetData>.
// When isTag is true, tok is the bytes between '<' and '>' (excluding '<' and '>').
// When isTag is false, tok is character data before the next '<'.
func (s *sheetDataScanner) nextToken() (tok []byte, isTag bool, ok bool, err error) {
	for {
		if s.pos >= s.end {
			if s.eof {
				return nil, false, false, nil
			}
			if rErr := s.refill(); rErr != nil {
				return nil, false, false, rErr
			}
			if s.pos >= s.end {
				return nil, false, false, nil
			}
		}

		if s.buf[s.pos] == '<' {
			// Scan for matching '>'
			searchFrom := s.pos + 1
			for {
				if idx := bytes.IndexByte(s.buf[searchFrom:s.end], '>'); idx >= 0 {
					endPos := searchFrom + idx
					tok = s.buf[s.pos+1 : endPos]
					s.pos = endPos + 1
					return tok, true, true, nil
				}
				scanned := s.end - s.pos
				if s.eof {
					return nil, false, false, io.ErrUnexpectedEOF
				}
				if rErr := s.refill(); rErr != nil {
					return nil, false, false, rErr
				}
				searchFrom = scanned
			}
		}

		// Text content up to next '<'
		if idx := bytes.IndexByte(s.buf[s.pos:s.end], '<'); idx >= 0 {
			tok = s.buf[s.pos : s.pos+idx]
			s.pos += idx
			return tok, false, true, nil
		}
		if s.eof {
			tok = s.buf[s.pos:s.end]
			s.pos = s.end
			return tok, false, len(tok) > 0, nil
		}
		if rErr := s.refill(); rErr != nil {
			return nil, false, false, rErr
		}
	}
}

func (s *sheetDataScanner) remainingBytes() ([]byte, error) {
	tail := append([]byte(nil), s.buf[s.pos:s.end]...)
	if s.eof {
		return tail, nil
	}
	rest, err := io.ReadAll(s.br)
	if err != nil {
		return nil, err
	}
	return append(tail, rest...), nil
}

func parseSheetDataFast(
	br *bufio.Reader,
	sh *workbook.Sheet,
	bw *storage.BulkWriter,
	sst []string,
	richSST map[int]workbook.RichText,
	sstPoolIDs []uint32,
	resolvedStyles []uint32,
	xldaprCM map[int]bool,
	sharedMasters map[int]sharedFormulaMaster,
	meta *worksheetXMLMeta,
	onProgress ProgressFunc,
	basePct, nextPct int,
	estRows int32,
) ([]byte, int32, error) {
	sc := newSheetDataScanner(br)
	defer sc.close()
	grid := sh.Grid
	stringsPool := grid.Strings()
	numSST := len(sst)
	numStyles := len(resolvedStyles)
	var strCellCache map[string]uint32

	var curRow int32 = -1
	var nextCol int32
	var rowsSeen int32

	// Current cell state
	var inCell bool
	var curRef coord.CellRef
	var curStyleIdx int
	var curCellType byte // 0=num, 's'=shared string, 'r'=str, 'b'=bool, 'e'=err, 'i'=inlineStr
	var curCM int
	var hasFormula bool
	var formulaBody string
	var hasVal bool
	var valKind value.Kind
	var valNum float64
	var valBool bool
	var valErr value.ErrorCode
	var valStrID uint32
	var valStrRaw string

	// Inner sub-element capture state
	const (
		capNone = 0
		capF    = 1
		capV    = 2
		capIS   = 3
	)
	capState := capNone
	var fTypeAttr, fRefAttr, fSIAttr string
	var fDt2D, fDtr, fR1, fR2 string
	var fIsShared, fIsArray, fIsDataTable bool
	var fSI int
	var fHasSI bool
	var inISText bool
	var textBuf []byte

	flushCell := func() {
		if !inCell || !curRef.Valid() {
			inCell = false
			return
		}
		inCell = false

		var sid uint32
		if curStyleIdx > 0 && curStyleIdx < numStyles {
			sid = resolvedStyles[curStyleIdx]
		}
		if !hasFormula && !hasVal && sid == style.DefaultStyleID {
			return
		}

		var rec storage.CellRecord
		rec.StyleID = sid

		if hasFormula {
			var finalFormula string
			if fIsShared {
				siNum := fSI
				if !fHasSI && fSIAttr != "" {
					siNum, _ = strconv.Atoi(fSIAttr)
				}
				if formulaBody != "" {
					// Master shared formula (or explicit formula on shared group)
					sharedMasters[siNum] = sharedFormulaMaster{
						row:  curRef.Row,
						col:  curRef.Col,
						body: formulaBody,
					}
					finalFormula = normalizeFastFormula(formulaBody)
				} else if master, ok := sharedMasters[siNum]; ok {
					shifted := shiftSharedFormula(master.body, curRef.Row-master.row, curRef.Col-master.col)
					finalFormula = normalizeFastFormula(shifted)
				}
			} else if !fIsDataTable {
				finalFormula = formulaBody
			}
			if finalFormula != "" {
				rec.FormulaID = sh.InternFormula(finalFormula)
			}
			if len(xldaprCM) > 0 && curCM > 0 && xldaprCM[curCM] {
				sh.DynamicArrays[curRef] = true
			}
			if fIsArray && fRefAttr != "" && strings.Contains(fRefAttr, ":") {
				if rg, pErr := coord.ParseRangeA1(fRefAttr); pErr == nil {
					n := rg.Normalize()
					if n.Start != n.End {
						sh.Spills[curRef] = n
					}
				}
			}
			if fIsDataTable {
				attrs := map[string]string{
					"ref":  fRefAttr,
					"dt2D": fDt2D,
					"dtr":  fDtr,
					"r1":   fR1,
					"r2":   fR2,
				}
				meta.dataTables = append(meta.dataTables, parseXMLDataTable(curRef.String(), attrs))
			}
		}

		if hasVal {
			rec.Kind = valKind
			switch valKind {
			case value.KindNumber:
				rec.Num = valNum
			case value.KindBool:
				rec.Bool = valBool
			case value.KindError:
				rec.Err = valErr
			case value.KindString:
				if valStrID != 0 {
					rec.StrID = valStrID
				} else {
					rec.StrID = stringsPool.Intern(valStrRaw)
				}
			}
		}

		bw.Set(curRef, rec)
	}

	commitCapturedValue := func(kind int, b []byte) {
		switch kind {
		case capF:
			switch {
			case len(b) == 0:
				formulaBody = ""
			case fIsShared:
				formulaBody = decodeXMLBytes(b)
			case !fIsDataTable:
				formulaBody = normalizeFastFormulaBytes(b)
			}
		case capIS:
			if bytes.IndexByte(b, '&') < 0 {
				if pid, ok := strCellCache[unsafeBytesString(b)]; ok {
					valStrID = pid
					valKind = value.KindString
					hasVal = true
					return
				}
			}
			s := unique.Make(decodeXMLBytes(b)).Value()
			pid := stringsPool.Intern(s)
			if strCellCache == nil {
				strCellCache = make(map[string]uint32)
			}
			strCellCache[s] = pid
			valStrID = pid
			valKind = value.KindString
			hasVal = true
		case capV:
			if len(b) == 0 {
				return
			}
			switch curCellType {
			case 's':
				idx, ok := parseASCIIInt(b)
				if ok && idx >= 0 && idx < numSST {
					pid := sstPoolIDs[idx]
					if pid == 0 {
						pid = stringsPool.Intern(sst[idx]) + 1
						sstPoolIDs[idx] = pid
					}
					valStrID = pid - 1
					valKind = value.KindString
					hasVal = true
					if runs, ok := richSST[idx]; ok {
						sh.SetRichText(curRef, runs)
					}
				}
			case 'r':
				if bytes.IndexByte(b, '&') < 0 {
					if pid, ok := strCellCache[unsafeBytesString(b)]; ok {
						valStrID = pid
						valKind = value.KindString
						hasVal = true
						return
					}
				}
				s := unique.Make(decodeXMLBytes(b)).Value()
				pid := stringsPool.Intern(s)
				if strCellCache == nil {
					strCellCache = make(map[string]uint32)
				}
				strCellCache[s] = pid
				valStrID = pid
				valKind = value.KindString
				hasVal = true
			case 'b':
				valKind = value.KindBool
				valBool = len(b) == 1 && b[0] == '1' || bytes.EqualFold(b, []byte("true"))
				hasVal = true
			case 'e':
				valKind = value.KindError
				if code, ok := value.ParseErrorCode(unsafeBytesString(b)); ok {
					valErr = code
				} else {
					valErr = value.ErrValue
				}
				hasVal = true
			default:
				if fVal, err := strconv.ParseFloat(unsafeBytesString(b), 64); err == nil {
					valKind = value.KindNumber
					valNum = fVal
					hasVal = true
				} else {
					raw := decodeXMLBytes(b)
					parsed := value.ParseUserInput(raw)
					valKind = parsed.Value.Kind
					valNum = parsed.Value.Num
					valBool = parsed.Value.Bool
					valErr = parsed.Value.Err
					valStrRaw = parsed.Value.Str
					valStrID = 0
					hasVal = true
				}
			}
		}
	}

	for {
		tok, isTag, ok, err := sc.nextToken()
		if err != nil {
			return nil, rowsSeen, err
		}
		if !ok {
			break
		}
		if !isTag {
			switch capState {
			case capF, capV:
				textBuf = append(textBuf, tok...)
			case capIS:
				if inISText {
					textBuf = append(textBuf, tok...)
				}
			}
			continue
		}

		// End tags
		if len(tok) > 0 && tok[0] == '/' {
			tagName := trimTagName(tok[1:])
			switch string(tagName) {
			case "sheetData":
				flushCell()
				rem, rErr := sc.remainingBytes()
				return rem, rowsSeen, rErr
			case "c":
				flushCell()
				capState = capNone
				inISText = false
			case "f":
				if capState == capF {
					commitCapturedValue(capF, textBuf)
					textBuf = textBuf[:0]
					capState = capNone
				}
			case "v":
				if capState == capV {
					commitCapturedValue(capV, textBuf)
					textBuf = textBuf[:0]
					capState = capNone
				}
			case "t":
				if capState == capIS {
					inISText = false
				}
			case "is":
				if capState == capIS {
					commitCapturedValue(capIS, textBuf)
					capState = capNone
					inISText = false
					textBuf = textBuf[:0]
				}
			}
			continue
		}

		// Ignore processing instructions / comments
		if len(tok) == 0 || tok[0] == '?' || tok[0] == '!' {
			continue
		}

		selfClose := tok[len(tok)-1] == '/'
		if selfClose {
			tok = tok[:len(tok)-1]
		}
		tagName, attrSlice := splitTagAndAttrs(tok)

		switch string(tagName) {
		case "c":
			if inCell {
				flushCell()
			}
			inCell = true
			curStyleIdx = 0
			curCellType = 0
			curCM = 0
			hasFormula = false
			formulaBody = ""
			hasVal = false
			valKind = value.KindEmpty
			valNum = 0
			valBool = false
			valErr = value.ErrNone
			valStrID = 0
			valStrRaw = ""
			fTypeAttr, fRefAttr, fSIAttr = "", "", ""
			fIsShared, fIsArray, fIsDataTable = false, false, false
			fDt2D, fDtr, fR1, fR2 = "", "", "", ""
			fSI, fHasSI = 0, false
			capState = capNone
			textBuf = textBuf[:0]

			var rVal, tVal []byte
			var sVal, cmVal int
			var hasS, hasCM bool
			scanAttrsFast(attrSlice, func(k, v []byte) {
				switch string(k) {
				case "r":
					rVal = v
				case "s":
					if n, ok := parseASCIIInt(v); ok {
						sVal, hasS = n, true
					}
				case "t":
					tVal = v
				case "cm":
					if n, ok := parseASCIIInt(v); ok {
						cmVal, hasCM = n, true
					}
				}
			})
			if len(rVal) > 0 {
				if row, col, valid := parseA1BytesFast(rVal); valid {
					curRef = coord.CellRef{Row: row, Col: col}
					nextCol = col + 1
				} else {
					curRef = coord.CellRef{Row: curRow, Col: nextCol}
					nextCol++
				}
			} else {
				curRef = coord.CellRef{Row: curRow, Col: nextCol}
				nextCol++
			}
			if hasS {
				curStyleIdx = sVal
			}
			if hasCM {
				curCM = cmVal
			}
			if len(tVal) > 0 {
				switch string(tVal) {
				case "s":
					curCellType = 's'
				case "str":
					curCellType = 'r'
				case "b":
					curCellType = 'b'
				case "e":
					curCellType = 'e'
				case "inlineStr":
					curCellType = 'i'
				}
			}
			if selfClose {
				flushCell()
			}

		case "v":
			if !selfClose {
				capState = capV
				textBuf = textBuf[:0]
			}

		case "f":
			hasFormula = true
			fTypeAttr, fRefAttr, fSIAttr = "", "", ""
			fIsShared, fIsArray, fIsDataTable = false, false, false
			fDt2D, fDtr, fR1, fR2 = "", "", "", ""
			fSI, fHasSI = 0, false
			scanAttrsFast(attrSlice, func(k, v []byte) {
				switch string(k) {
				case "t":
					switch {
					case bytes.Equal(v, []byte("shared")):
						fIsShared = true
					case bytes.Equal(v, []byte("array")):
						fIsArray = true
					case bytes.Equal(v, []byte("dataTable")):
						fIsDataTable = true
					default:
						fTypeAttr = string(v)
					}
				case "ref":
					fRefAttr = string(v)
				case "si":
					if n, ok := parseASCIIInt(v); ok {
						fSI, fHasSI = n, true
					} else {
						fSIAttr = string(v)
					}
				case "dt2D":
					fDt2D = string(v)
				case "dtr":
					fDtr = string(v)
				case "r1":
					fR1 = string(v)
				case "r2":
					fR2 = string(v)
				}
			})
			_ = fTypeAttr
			if !selfClose {
				capState = capF
				textBuf = textBuf[:0]
			}

		case "is":
			if !selfClose {
				capState = capIS
				inISText = false
				textBuf = textBuf[:0]
			}

		case "t":
			if capState == capIS && !selfClose {
				inISText = true
			}

		case "row":
			rowNum := int(curRow) + 2
			var props xmlRowProps
			var hasHt, customFormat bool
			scanAttrsFast(attrSlice, func(k, v []byte) {
				switch string(k) {
				case "r":
					if n, ok := parseASCIIInt(v); ok {
						rowNum = n
					}
				case "hidden":
					props.hidden = (len(v) == 1 && v[0] == '1') || bytes.EqualFold(v, []byte("true"))
				case "ht":
					if f, fErr := strconv.ParseFloat(unsafeBytesString(v), 64); fErr == nil {
						props.height = f
						hasHt = true
					}
				case "outlineLevel":
					if n, ok := parseASCIIInt(v); ok && n > 0 {
						props.outlineLevel = uint8(min(n, maxOutlineLevel))
					}
				case "collapsed":
					props.collapsed = (len(v) == 1 && v[0] == '1') || bytes.EqualFold(v, []byte("true"))
				case "s":
					if n, ok := parseASCIIInt(v); ok {
						props.style = n
					}
				case "customFormat":
					customFormat = (len(v) == 1 && v[0] == '1') || bytes.EqualFold(v, []byte("true"))
				}
			})
			if !customFormat {
				props.style = 0
			}
			curRow = int32(rowNum - 1)
			nextCol = 0
			rowsSeen++
			if curRow >= 0 && curRow < coord.MaxRows {
				if hasHt && props.height > 0 && math.Abs(props.height-15.0) > 1.0 {
					rp := sh.RowMeta[curRow]
					rp.Height = math.Max(16, math.Round(props.height/0.75))
					sh.RowMeta[curRow] = rp
				}
				if props.hidden {
					rp := sh.RowMeta[curRow]
					rp.Hidden = true
					sh.RowMeta[curRow] = rp
				}
				if props.style > 0 && props.style < numStyles && resolvedStyles[props.style] != style.DefaultStyleID {
					rp := sh.RowMeta[curRow]
					rp.StyleID = resolvedStyles[props.style]
					sh.RowMeta[curRow] = rp
				}
				if props.outlineLevel > 0 || props.collapsed {
					meta.rows[curRow] = props
				}
			}
			if onProgress != nil && rowsSeen%5000 == 0 {
				pct := basePct
				if estRows > 0 && nextPct > basePct {
					frac := min(int(curRow), int(estRows))
					pct = basePct + (frac*(nextPct-basePct))/int(estRows)
				}
				onProgress(fmt.Sprintf("Sheet %q: row %d...", sh.Name, curRow+1), pct)
			}
		}
	}

	rem, rErr := sc.remainingBytes()
	return rem, rowsSeen, rErr
}

func trimTagName(b []byte) []byte {
	i := 0
	for i < len(b) && b[i] != ' ' && b[i] != '\t' && b[i] != '\r' && b[i] != '\n' {
		i++
	}
	return b[:i]
}

func splitTagAndAttrs(b []byte) (name, attrs []byte) {
	i := 0
	for i < len(b) && b[i] != ' ' && b[i] != '\t' && b[i] != '\r' && b[i] != '\n' {
		i++
	}
	return b[:i], b[i:]
}

func findAttrValue(tagBody []byte, key string) ([]byte, bool) {
	var found []byte
	var ok bool
	scanAttrsFast(tagBody, func(k, v []byte) {
		if string(k) == key {
			found = v
			ok = true
		}
	})
	return found, ok
}

func scanAttrsFast(b []byte, fn func(key, val []byte)) {
	n := len(b)
	i := 0
	for i < n {
		for i < n && (b[i] == ' ' || b[i] == '\t' || b[i] == '\r' || b[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}
		kStart := i
		for i < n && b[i] != '=' && b[i] != ' ' && b[i] != '\t' {
			i++
		}
		kEnd := i
		for i < n && b[i] != '=' {
			i++
		}
		if i >= n {
			break
		}
		i++ // skip '='
		for i < n && (b[i] == ' ' || b[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}
		quote := b[i]
		if quote != '"' && quote != '\'' {
			vStart := i
			for i < n && b[i] != ' ' && b[i] != '\t' {
				i++
			}
			fn(b[kStart:kEnd], b[vStart:i])
			continue
		}
		i++ // skip opening quote
		vStart := i
		for i < n && b[i] != quote {
			i++
		}
		vEnd := i
		if i < n {
			i++ // skip closing quote
		}
		fn(b[kStart:kEnd], b[vStart:vEnd])
	}
}

func parseASCIIInt(b []byte) (int, bool) {
	if len(b) == 0 {
		return 0, false
	}
	n := 0
	for _, ch := range b {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		n = n*10 + int(ch-'0')
	}
	return n, true
}

func parseA1BytesFast(b []byte) (row, col int32, ok bool) {
	n := len(b)
	i := 0
	var c int32
	for i < n {
		ch := b[i]
		switch {
		case ch >= 'A' && ch <= 'Z':
			c = c*26 + int32(ch-'A'+1)
		case ch >= 'a' && ch <= 'z':
			c = c*26 + int32(ch-'a'+1)
		default:
			goto doneCol
		}
		i++
	}
doneCol:
	if i == 0 || i == n {
		return 0, 0, false
	}
	var r int32
	for i < n {
		ch := b[i]
		if ch < '0' || ch > '9' {
			return 0, 0, false
		}
		r = r*10 + int32(ch-'0')
		i++
	}
	r--
	c--
	if r < 0 || r >= coord.MaxRows || c < 0 || c >= coord.MaxCols {
		return 0, 0, false
	}
	return r, c, true
}

func normalizeFastFormulaBytes(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if bytes.IndexByte(b, '&') < 0 {
		raw := unsafeBytesString(b)
		if !containsASCIIFold(raw, "_xlfn.") && !containsASCIIFold(raw, "_xlws.") {
			buf := make([]byte, 1+len(b))
			buf[0] = '='
			copy(buf[1:], b)
			return unsafe.String(&buf[0], len(buf))
		}
	}
	return normalizeFastFormula(decodeXMLBytes(b))
}

func normalizeFastFormula(body string) string {
	// Case-insensitive fast check without allocating a lowercase copy.
	hasPrefixMarker := containsASCIIFold(body, "_xlfn.") || containsASCIIFold(body, "_xlws.") || containsASCIIFold(body, "_xlpm.")
	if !hasPrefixMarker {
		return "=" + body
	}
	parsed, err := parser.Parse("=" + body)
	if err != nil {
		return "=" + body
	}
	cleaned := ast.RewriteFuncNames(parsed, funcs.StripXLFNPrefix)
	// _xlpm. marks LET variables / LAMBDA parameters in the file format; OpenGrid uses plain names.
	return "=" + strings.ReplaceAll(cleaned.Format(), "_xlpm.", "")
}

func containsASCIIFold(s, sub string) bool {
	if len(sub) > len(s) {
		return false
	}
	limit := len(s) - len(sub)
	firstLower := sub[0]
	firstUpper := firstLower
	if firstLower >= 'a' && firstLower <= 'z' {
		firstUpper = firstLower - ('a' - 'A')
	}
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c == firstLower || c == firstUpper {
			if strings.EqualFold(s[i:i+len(sub)], sub) {
				return true
			}
		}
	}
	return false
}

// --- Worksheet Footer, Comments, Tables & Print Metadata ---

func parseSheetFooterXML(hdrBytes, ftrBytes []byte, zr *zip.Reader, zipIndex map[string]*zip.File, sheetPath string, sh *workbook.Sheet, meta *worksheetXMLMeta, dxfs []parsedDxf) {
	// Reuse the opening <worksheet ...> tag from hdrBytes so XML namespaces (x14, xm, r) stay intact.
	wsOpenTag := []byte(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if wsIdx := bytes.Index(hdrBytes, []byte("<worksheet")); wsIdx >= 0 {
		if wsEnd := bytes.IndexByte(hdrBytes[wsIdx:], '>'); wsEnd > 0 {
			wsOpenTag = hdrBytes[wsIdx : wsIdx+wsEnd+1]
		}
	}
	buf := make([]byte, 0, len(wsOpenTag)+len(ftrBytes)+16)
	buf = append(buf, wsOpenTag...)
	buf = append(buf, ftrBytes...)
	if !bytes.Contains(ftrBytes, []byte("</worksheet>")) {
		buf = append(buf, "</worksheet>"...)
	}

	hyperlinkRels := hyperlinkRelsOf(zr, sheetPath)
	dec := xml.NewDecoder(bytes.NewReader(buf))
	var spark sparklineScanner
	breaksOf := ""
	var curDV *workbook.ValidationRule
	inDVFormula := 0 // 0 = none, 1 = formula1, 2 = formula2
	var dvFormula1, dvFormula2 strings.Builder
	var curDVType, curDVOperator, curDVErrorStyle, curDVErrorTitle, curDVErrorMessage string
	var curDVPromptTitle, curDVPrompt string
	var curDVHideDD, curDVNoError bool
	var curCF *workbook.CFRule
	var cfRanges []coord.RangeRef
	cfSeq := 0
	var curCFTyp, curCFOp, curCFText string
	curCFDxfID := -1
	var curCFFormulas []string
	inCFFormula := false
	var cfFormulaBuf strings.Builder
	var hfTag string
	var oddHeader, oddFooter strings.Builder
	var curColorScaleColors []string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.CharData:
			spark.text(el)
			switch inDVFormula {
			case 1:
				dvFormula1.Write(el)
			case 2:
				dvFormula2.Write(el)
			}
			if inCFFormula {
				cfFormulaBuf.Write(el)
			}
			switch hfTag {
			case "oddHeader":
				oddHeader.Write(el)
			case "oddFooter":
				oddFooter.Write(el)
			}
		case xml.StartElement:
			if spark.start(el) {
				continue
			}
			switch el.Name.Local {
			case "sheetProtection":
				sh.Protected = true
				meta.protected = true
				sh.Protection = parseSheetProtection(el.Attr)
			case "autoFilter":
				for _, a := range el.Attr {
					if a.Name.Local == "ref" && a.Value != "" {
						if rg, pErr := coord.ParseRangeA1(a.Value); pErr == nil {
							n := rg.Normalize()
							sh.AutoFilterRange = &n
						}
					}
				}
			case "mergeCell":
				for _, a := range el.Attr {
					if a.Name.Local == "ref" && a.Value != "" {
						if rg, pErr := coord.ParseRangeA1(a.Value); pErr == nil {
							_ = sh.AddMerge(rg)
						}
					}
				}
			case "hyperlink":
				var refStr, rid, loc string
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "ref":
						refStr = a.Value
					case "id":
						rid = a.Value
					case "location":
						loc = a.Value
					}
				}
				if ref, pErr := coord.ParseA1(refStr); pErr == nil {
					target := hyperlinkRels[rid]
					if target == "" && loc != "" {
						target = "#" + loc
					}
					if target != "" {
						sh.Hyperlinks[ref] = target
					}
				}
			case "dataValidation":
				var typ, sqref, operator, errStyle, errTitle, errMsg, promptTitle, prompt string
				allowBlank, hideDD, noErr := false, false, false
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "type":
						typ = a.Value
					case "sqref":
						sqref = a.Value
					case "operator":
						operator = a.Value
					case "allowBlank":
						allowBlank = a.Value == "1" || strings.EqualFold(a.Value, "true")
					case "errorStyle":
						errStyle = a.Value
					case "errorTitle":
						errTitle = a.Value
					case "error":
						errMsg = a.Value
					case "promptTitle":
						promptTitle = a.Value
					case "prompt":
						prompt = a.Value
					case "showDropDown":
						hideDD = a.Value == "1" || strings.EqualFold(a.Value, "true")
					case "showErrorMessage":
						noErr = a.Value == "0" || strings.EqualFold(a.Value, "false")
					}
				}
				curDV = nil
				dvFormula1.Reset()
				dvFormula2.Reset()
				inDVFormula = 0
				if sqref != "" {
					if rg, pErr := coord.ParseRangeA1(strings.Fields(sqref)[0]); pErr == nil {
						curDV = &workbook.ValidationRule{
							ID:         fmt.Sprintf("val-imp-%d", len(sh.Validations)+1),
							Range:      rg,
							AllowBlank: allowBlank,
						}
						curDVType, curDVOperator = typ, operator
						curDVErrorStyle, curDVErrorTitle, curDVErrorMessage = errStyle, errTitle, errMsg
						curDVPromptTitle, curDVPrompt, curDVHideDD, curDVNoError = promptTitle, prompt, hideDD, noErr
					}
				}
			case "formula1":
				if curDV != nil {
					inDVFormula = 1
				}
			case "formula2":
				if curDV != nil {
					inDVFormula = 2
				}
			case "conditionalFormatting":
				cfRanges = nil
				for _, a := range el.Attr {
					if a.Name.Local == "sqref" {
						for _, field := range strings.Fields(a.Value) {
							if rg, pErr := coord.ParseRangeA1(field); pErr == nil {
								cfRanges = append(cfRanges, rg)
							}
						}
					}
				}
			case "cfRule":
				curCFTyp, curCFOp, curCFText = "", "", ""
				curCFDxfID = -1
				curCFFormulas = nil
				inCFFormula = false
				cfSeq++
				curColorScaleColors = curColorScaleColors[:0]
				curCF = &workbook.CFRule{
					ID: fmt.Sprintf("cf-imp-%d", cfSeq),
				}
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "type":
						curCFTyp = a.Value
					case "operator":
						curCFOp = a.Value
					case "text":
						curCFText = a.Value
					case "dxfId":
						if n, pErr := strconv.Atoi(a.Value); pErr == nil {
							curCFDxfID = n
						}
					case "priority":
						if n, pErr := strconv.Atoi(a.Value); pErr == nil {
							curCF.Priority = n
						}
					case "stopIfTrue":
						curCF.StopIfTrue = a.Value == "1" || strings.EqualFold(a.Value, "true")
					case "rank":
						if v, pErr := strconv.ParseFloat(a.Value, 64); pErr == nil {
							curCF.Val1 = v
						}
					case "percent":
						curCF.Percent = a.Value == "1" || strings.EqualFold(a.Value, "true")
					case "bottom":
						curCF.Bottom = a.Value == "1" || strings.EqualFold(a.Value, "true")
					case "aboveAverage":
						if a.Value == "0" || strings.EqualFold(a.Value, "false") {
							curCF.Below = true
						}
					case "equalAverage":
						curCF.EqualAvg = a.Value == "1" || strings.EqualFold(a.Value, "true")
					case "timePeriod":
						curCF.TimePeriod = a.Value
					}
				}
				switch curCFTyp {
				case "colorScale":
					curCF.Kind = workbook.CFColorScale
				case "dataBar":
					curCF.Kind = workbook.CFDataBar
				case "duplicateValues":
					curCF.Kind = workbook.CFDuplicates
				case "iconSet":
					curCF.Kind = workbook.CFIconSet
				}
			case "formula":
				if curCF != nil && curDV == nil {
					inCFFormula = true
					cfFormulaBuf.Reset()
				}
			case "color":
				if curCF != nil {
					for _, a := range el.Attr {
						if a.Name.Local == "rgb" {
							hex := normalizeHexColor(a.Value)
							switch curCF.Kind {
							case workbook.CFDataBar:
								curCF.BarColor = hex
							case workbook.CFColorScale:
								curColorScaleColors = append(curColorScaleColors, hex)
							}
						}
					}
				}
			case "printOptions":
				for _, a := range el.Attr {
					on := a.Value == "1" || strings.EqualFold(a.Value, "true")
					switch a.Name.Local {
					case "gridLines":
						sh.PageSetup.PrintGridlines = on
						if on {
							sh.PageSetup.Custom = true
						}
					case "headings":
						sh.PageSetup.PrintHeadings = on
						if on {
							sh.PageSetup.Custom = true
						}
					case "horizontalCentered":
						sh.PageSetup.CenterH = on
						if on {
							sh.PageSetup.Custom = true
						}
					case "verticalCentered":
						sh.PageSetup.CenterV = on
						if on {
							sh.PageSetup.Custom = true
						}
					}
				}
			case "pageMargins":
				n := workbook.MarginsNormal
				pm := n
				changed := false
				for _, a := range el.Attr {
					v, fErr := strconv.ParseFloat(a.Value, 64)
					if fErr != nil {
						continue
					}
					switch a.Name.Local {
					case "top":
						pm.Top, changed = v, true
					case "bottom":
						pm.Bottom, changed = v, true
					case "left":
						pm.Left, changed = v, true
					case "right":
						pm.Right, changed = v, true
					case "header":
						pm.Header, changed = v, true
					case "footer":
						pm.Footer, changed = v, true
					}
				}
				if changed && pm != n {
					sh.PageSetup.Margins = pm
					sh.PageSetup.Custom = true
				}
			case "pageSetup":
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "paperSize":
						if code, e := strconv.Atoi(a.Value); e == nil && code != 9 {
							for name, p := range workbook.PaperSizes {
								if p.Code == code {
									sh.PageSetup.Paper = name
									sh.PageSetup.Custom = true
								}
							}
						}
					case "orientation":
						if a.Value == "landscape" {
							sh.PageSetup.Landscape = true
							sh.PageSetup.Custom = true
						}
					case "scale":
						if sc, e := strconv.Atoi(a.Value); e == nil && sc != 100 && sc >= 10 && sc <= 400 {
							sh.PageSetup.Scale = sc
							sh.PageSetup.Custom = true
						}
					case "fitToWidth":
						if n, e := strconv.Atoi(a.Value); e == nil {
							sh.PageSetup.FitWidth = n
						}
					case "fitToHeight":
						if n, e := strconv.Atoi(a.Value); e == nil {
							sh.PageSetup.FitHeight = n
						}
					}
				}
			case "oddHeader", "oddFooter":
				hfTag = el.Name.Local
			case "picture":
				for _, a := range el.Attr {
					if a.Name.Local == "id" && a.Value != "" {
						sh.Background, sh.BackgroundExt = extractSheetBackground(zr, sheetPath, a.Value)
					}
				}
			case "rowBreaks", "colBreaks":
				breaksOf = el.Name.Local
			case "brk":
				for _, a := range el.Attr {
					if a.Name.Local == "id" {
						if n, e := strconv.Atoi(a.Value); e == nil && n > 0 {
							if breaksOf == "rowBreaks" && n < int(coord.MaxRows) {
								sh.PageSetup.RowBreaks = append(sh.PageSetup.RowBreaks, int32(n))
								sh.PageSetup.Custom = true
							} else if breaksOf == "colBreaks" && n < int(coord.MaxCols) {
								sh.PageSetup.ColBreaks = append(sh.PageSetup.ColBreaks, int32(n))
								sh.PageSetup.Custom = true
							}
						}
					}
				}
			case "scenario":
				var sc workbook.Scenario
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "name":
						sc.Name = a.Value
					case "comment":
						sc.Comment = a.Value
					}
				}
				meta.scenarios = append(meta.scenarios, sc)
			case "inputCells":
				if n := len(meta.scenarios); n > 0 {
					var sc workbook.ScenarioCell
					ok := false
					for _, a := range el.Attr {
						switch a.Name.Local {
						case "r":
							if ref, rErr := coord.ParseA1(strings.ReplaceAll(a.Value, "$", "")); rErr == nil {
								sc.Ref, ok = ref, true
							}
						case "val":
							sc.Value = a.Value
						}
					}
					if ok {
						meta.scenarios[n-1].Cells = append(meta.scenarios[n-1].Cells, sc)
					}
				}
			case "tablePart":
				for _, a := range el.Attr {
					if a.Name.Local == "id" && a.Value != "" {
						readTablePart(zr, zipIndex, sheetPath, a.Value, sh)
					}
				}
			}
		case xml.EndElement:
			spark.end(el)
			switch el.Name.Local {
			case "rowBreaks", "colBreaks":
				breaksOf = ""
			case "formula1", "formula2":
				inDVFormula = 0
			case "dataValidation":
				if curDV != nil {
					applyImportedValidation(curDV, curDVType, curDVOperator, dvFormula1.String(), dvFormula2.String())
					if curDV.Kind != "" {
						curDV.Strict = curDVErrorStyle == "" || strings.EqualFold(curDVErrorStyle, "stop")
						curDV.ErrorMessage = curDVErrorMessage
						curDV.ErrorTitle = curDVErrorTitle
						curDV.InputTitle, curDV.InputMessage = curDVPromptTitle, curDVPrompt
						curDV.HideDropdown, curDV.NoErrorAlert = curDVHideDD, curDVNoError
						if strings.EqualFold(curDVErrorStyle, "warning") || strings.EqualFold(curDVErrorStyle, "information") {
							curDV.AlertStyle = strings.ToLower(curDVErrorStyle)
						}
						sh.Validations = append(sh.Validations, *curDV)
					}
				}
				curDV = nil
				inDVFormula = 0
			case "formula":
				if inCFFormula {
					curCFFormulas = append(curCFFormulas, cfFormulaBuf.String())
					inCFFormula = false
				}
			case "cfRule":
				if curCF != nil {
					if curCF.Kind == workbook.CFColorScale {
						if len(curColorScaleColors) >= 1 {
							curCF.MinColor = curColorScaleColors[0]
						}
						if len(curColorScaleColors) == 2 {
							curCF.MaxColor = curColorScaleColors[1]
						} else if len(curColorScaleColors) >= 3 {
							curCF.MidColor = curColorScaleColors[1]
							curCF.MaxColor = curColorScaleColors[2]
						}
					}
					if applyParsedCFRule(curCF, curCFTyp, curCFOp, curCFText, curCFDxfID, curCFFormulas, dxfs) {
						for i, rg := range cfRanges {
							rule := *curCF
							rule.Range = rg
							if i > 0 {
								rule.ID = fmt.Sprintf("%s-%d", curCF.ID, i+1)
							}
							sh.CFRules = append(sh.CFRules, rule)
						}
					}
					curCF = nil
				}
			case "conditionalFormatting":
				cfRanges = nil
			case "oddHeader", "oddFooter":
				hfTag = ""
			}
		}
	}
	meta.sparklines = spark.out
	if oddHeader.Len() > 0 || oddFooter.Len() > 0 {
		sh.PageHF = workbook.PageHeaderFooter{
			Header: oddHeader.String(),
			Footer: oddFooter.String(),
		}
	}
	if sh.PageSetup.Paper == "" {
		sh.PageSetup.Paper = "A4"
	}
	if !sh.PageSetup.FitToPage {
		sh.PageSetup.FitWidth = 0
		sh.PageSetup.FitHeight = 0
	}
	if sh.PageSetup.Margins == (workbook.PageMargins{}) && sh.PageSetup.Custom {
		sh.PageSetup.Margins = workbook.MarginsNormal
	}
}

func hyperlinkRelsOf(zr *zip.Reader, partPath string) map[string]string {
	dir, base := path.Split(partPath)
	data := readZipEntry(zr, dir+"_rels/"+base+".rels")
	out := map[string]string{}
	if data == nil {
		return out
	}
	var doc struct {
		Rel []struct {
			ID         string `xml:"Id,attr"`
			Type       string `xml:"Type,attr"`
			Target     string `xml:"Target,attr"`
			TargetMode string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return out
	}
	for _, r := range doc.Rel {
		if !strings.HasSuffix(r.Type, "/hyperlink") {
			continue
		}
		target := r.Target
		if !strings.EqualFold(r.TargetMode, "External") && !strings.Contains(target, "://") && !strings.HasPrefix(target, "mailto:") && !strings.HasPrefix(target, "#") {
			if strings.HasPrefix(target, "/") {
				target = strings.TrimPrefix(target, "/")
			} else {
				target = path.Clean(path.Join(dir, target))
			}
		}
		out[r.ID] = target
	}
	return out
}

func readSheetComments(zr *zip.Reader, zipIndex map[string]*zip.File, sheetPath string, sh *workbook.Sheet) {
	cRels := relsOf(zr, sheetPath, "/comments")
	for _, cPath := range cRels {
		data, err := readZipFileBytes(zipIndex[cPath])
		if err != nil || len(data) == 0 {
			continue
		}
		var doc struct {
			Comments []struct {
				Ref  string `xml:"ref,attr"`
				Text struct {
					T    string `xml:"t"`
					Runs []struct {
						T string `xml:"t"`
					} `xml:"r"`
				} `xml:"text"`
			} `xml:"commentList>comment"`
		}
		if xml.Unmarshal(data, &doc) != nil {
			continue
		}
		for _, c := range doc.Comments {
			ref, pErr := coord.ParseA1(c.Ref)
			if pErr != nil {
				continue
			}
			txt := c.Text.T
			if len(c.Text.Runs) > 0 {
				var b strings.Builder
				for _, r := range c.Text.Runs {
					b.WriteString(r.T)
				}
				txt = b.String()
			}
			if txt != "" {
				sh.Comments[ref] = txt
			}
		}
	}
}

func readTablePart(zr *zip.Reader, zipIndex map[string]*zip.File, sheetPath, rid string, sh *workbook.Sheet) {
	tRels := relsOf(zr, sheetPath, "/table")
	tPath := tRels[rid]
	if tPath == "" {
		return
	}
	data, err := readZipFileBytes(zipIndex[tPath])
	if err != nil || len(data) == 0 {
		return
	}
	var tbl struct {
		Name           string `xml:"name,attr"`
		DisplayName    string `xml:"displayName,attr"`
		Ref            string `xml:"ref,attr"`
		HeaderRowCount *int   `xml:"headerRowCount,attr"`
		StyleInfo      *struct {
			ShowRowStripes *bool `xml:"showRowStripes,attr"`
		} `xml:"tableStyleInfo"`
	}
	if xml.Unmarshal(data, &tbl) != nil {
		return
	}
	rg, err := coord.ParseRangeA1(tbl.Ref)
	if err != nil {
		return
	}
	hasHdr := tbl.HeaderRowCount == nil || *tbl.HeaderRowCount > 0
	stripes := tbl.StyleInfo == nil || tbl.StyleInfo.ShowRowStripes == nil || *tbl.StyleInfo.ShowRowStripes
	name := tbl.Name
	if name == "" {
		name = tbl.DisplayName
	}
	sh.Tables = append(sh.Tables, workbook.TableSpec{
		Name:           name,
		Range:          rg,
		HasHeaderRow:   hasHdr,
		ShowRowStripes: stripes,
		AccentColor:    "#2563EB",
	})
}

func applyPrintDefinedName(sh *workbook.Sheet, lowerName, refersTo string) {
	switch lowerName {
	case "_xlnm.print_area":
		first := strings.Split(refersTo, ",")[0]
		if _, rg, err := splitSheetRef(first); err == nil {
			sh.PageSetup.PrintArea = &rg
			sh.PageSetup.Custom = true
		}
	case "_xlnm.print_titles":
		for _, part := range strings.Split(refersTo, ",") {
			if rows, cols, ok := parseTitleSpan(part); ok {
				if rows != nil {
					sh.PageSetup.TitleRows = rows
				}
				if cols != nil {
					sh.PageSetup.TitleCols = cols
				}
				sh.PageSetup.Custom = true
			}
		}
	}
}
