package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"opengrid/internal/core/workbook"
)

func attrTrue(v string) bool { return v == "1" || strings.EqualFold(v, "true") }

// parseSheetProtection reads <sheetProtection>. In the file, formatCells... sort, autoFilter and
// pivotTables are "locked" flags (default 1), objects/scenarios/select* are "locked" flags (default 0).
func parseSheetProtection(attrs []xml.Attr) workbook.SheetProtection {
	var p workbook.SheetProtection
	get := map[string]string{}
	for _, a := range attrs {
		get[a.Name.Local] = a.Value
	}
	allowed := func(name string) bool { // default (absent) = locked
		v, ok := get[name]
		return ok && !attrTrue(v)
	}
	p.PasswordHash = strings.ToUpper(get["password"])
	p.AlgorithmName = get["algorithmName"]
	p.HashValue = get["hashValue"]
	p.SaltValue = get["saltValue"]
	if n, err := strconv.Atoi(get["spinCount"]); err == nil {
		p.SpinCount = n
	}
	p.AllowFormatCells = allowed("formatCells")
	p.AllowFormatColumns = allowed("formatColumns")
	p.AllowFormatRows = allowed("formatRows")
	p.AllowInsertColumns = allowed("insertColumns")
	p.AllowInsertRows = allowed("insertRows")
	p.AllowInsertHyperlinks = allowed("insertHyperlinks")
	p.AllowDeleteColumns = allowed("deleteColumns")
	p.AllowDeleteRows = allowed("deleteRows")
	p.AllowSort = allowed("sort")
	p.AllowAutoFilter = allowed("autoFilter")
	p.AllowPivotTables = allowed("pivotTables")
	p.AllowObjects = !attrTrue(get["objects"])
	p.AllowScenarios = !attrTrue(get["scenarios"])
	p.NoSelectLocked = attrTrue(get["selectLockedCells"])
	p.NoSelectUnlocked = attrTrue(get["selectUnlockedCells"])
	return p
}

func sheetProtectionXML(p workbook.SheetProtection) string {
	var b strings.Builder
	b.WriteString(`<sheetProtection sheet="1"`)
	if p.HashValue != "" {
		fmt.Fprintf(&b, ` algorithmName=%q hashValue=%q saltValue=%q spinCount="%d"`, p.AlgorithmName, p.HashValue, p.SaltValue, p.SpinCount)
	} else if p.PasswordHash != "" {
		fmt.Fprintf(&b, ` password=%q`, p.PasswordHash)
	}
	locked := func(name string, allow bool) {
		if allow {
			fmt.Fprintf(&b, ` %s="0"`, name)
		}
	}
	if !p.AllowObjects {
		b.WriteString(` objects="1"`)
	}
	if !p.AllowScenarios {
		b.WriteString(` scenarios="1"`)
	}
	locked("formatCells", p.AllowFormatCells)
	locked("formatColumns", p.AllowFormatColumns)
	locked("formatRows", p.AllowFormatRows)
	locked("insertColumns", p.AllowInsertColumns)
	locked("insertRows", p.AllowInsertRows)
	locked("insertHyperlinks", p.AllowInsertHyperlinks)
	locked("deleteColumns", p.AllowDeleteColumns)
	locked("deleteRows", p.AllowDeleteRows)
	locked("sort", p.AllowSort)
	locked("autoFilter", p.AllowAutoFilter)
	locked("pivotTables", p.AllowPivotTables)
	if p.NoSelectLocked {
		b.WriteString(` selectLockedCells="1"`)
	}
	if p.NoSelectUnlocked {
		b.WriteString(` selectUnlockedCells="1"`)
	}
	b.WriteString(`/>`)
	return b.String()
}

var sheetProtectionRe = regexp.MustCompile(`<sheetProtection\b[^>]*(?:/>|></sheetProtection>)`)

// patchSheetProtection replaces excelize's generic <sheetProtection/> with the sheet's exact options
// and password hash.
func patchSheetProtection(zipBytes []byte, wb *workbook.Workbook) ([]byte, error) {
	want := map[int]string{}
	for i, sh := range wb.Sheets {
		if sh.Protected {
			want[i+1] = sheetProtectionXML(sh.Protection)
		}
	}
	if len(want) == 0 {
		return zipBytes, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read zip for sheet protection: %w", err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		idx, isSheet := worksheetIndexFromPath(f.Name)
		xmlText, patch := want[idx]
		if !isSheet || !patch {
			if err := zw.Copy(f); err != nil {
				return nil, err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		data = sheetProtectionRe.ReplaceAllLiteral(data, []byte(xmlText))
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
