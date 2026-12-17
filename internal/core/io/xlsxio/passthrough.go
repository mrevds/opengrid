package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"opengrid/internal/core/workbook"
)

const (
	vbaProjectPath = "xl/vbaProject.bin"
	vbaRelType     = "http://schemas.microsoft.com/office/2006/relationships/vbaProject"
	xlsmMainCT     = "application/vnd.ms-excel.sheet.macroEnabled.main+xml"
	xlsxMainCT     = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
)

type preservedArchiveData struct {
	isMacroEnabled bool
	parts          map[string][]byte
	contentTypes   map[string]string
	workbookRels   []workbook.PreservedRel
}

// isPreservedZipPart reports whether a ZIP entry is an OOXML feature OpenGrid does not regenerate
// and therefore carries through verbatim on save (macros, customXml, externalLinks, controls, embeddings).
func isPreservedZipPart(name string) bool {
	if name == "customXml/opengrid_queries.xml" ||
		name == "customXml/opengrid_dashboard.xml" ||
		name == "customXml/opengrid_dbconns.xml" ||
		name == "customXml/opengrid_rich_objects.xml" {
		return false
	}
	if strings.HasPrefix(name, "xl/drawings/opengrid_math_") ||
		strings.HasPrefix(name, "xl/diagrams/opengrid_") ||
		strings.HasPrefix(name, "xl/embeddings/opengrid_") {
		return false
	}
	if name == vbaProjectPath || name == "xl/vbaData.xml" {
		return true
	}
	for _, pfx := range []string{
		"customXml/",
		"xl/externalLinks/",
		"xl/ctrlProps/",
		"xl/activeX/",
		"xl/embeddings/",
	} {
		if strings.HasPrefix(name, pfx) {
			return true
		}
	}
	return false
}

func extractPreservedParts(zr *zip.Reader) preservedArchiveData {
	out := preservedArchiveData{
		parts:        make(map[string][]byte),
		contentTypes: make(map[string]string),
	}
	var ctRaw, wbRelsRaw []byte
	for _, f := range zr.File {
		switch {
		case f.Name == "[Content_Types].xml":
			if rc, err := f.Open(); err == nil {
				ctRaw, _ = io.ReadAll(rc)
				_ = rc.Close()
			}
		case f.Name == "xl/_rels/workbook.xml.rels":
			if rc, err := f.Open(); err == nil {
				wbRelsRaw, _ = io.ReadAll(rc)
				_ = rc.Close()
			}
		case isPreservedZipPart(f.Name):
			if rc, err := f.Open(); err == nil {
				data, rErr := io.ReadAll(rc)
				_ = rc.Close()
				if rErr == nil {
					out.parts[f.Name] = data
					if f.Name == vbaProjectPath {
						out.isMacroEnabled = true
					}
				}
			}
		}
	}

	// Capture matching Override ContentTypes and macro-enabled flag from [Content_Types].xml.
	if len(ctRaw) > 0 {
		dec := xml.NewDecoder(bytes.NewReader(ctRaw))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			el, ok := tok.(xml.StartElement)
			if !ok || el.Name.Local != "Override" {
				continue
			}
			var partName, contentType string
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "PartName":
					partName = a.Value
				case "ContentType":
					contentType = a.Value
				}
			}
			if contentType == xlsmMainCT {
				out.isMacroEnabled = true
			}
			trimmed := strings.TrimPrefix(partName, "/")
			if _, keep := out.parts[trimmed]; keep && contentType != "" {
				out.contentTypes[partName] = contentType
			}
		}
	}

	// Capture workbook-level relationships pointing to any preserved part.
	if len(wbRelsRaw) > 0 {
		dec := xml.NewDecoder(bytes.NewReader(wbRelsRaw))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			el, ok := tok.(xml.StartElement)
			if !ok || el.Name.Local != "Relationship" {
				continue
			}
			var typ, tgt string
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "Type":
					typ = a.Value
				case "Target":
					tgt = a.Value
				}
			}
			if tgt == "" || typ == "" {
				continue
			}
			resolved := strings.TrimPrefix(path.Clean(path.Join("xl", tgt)), "/")
			if _, keep := out.parts[resolved]; keep || typ == vbaRelType {
				out.workbookRels = append(out.workbookRels, workbook.PreservedRel{Type: typ, Target: tgt})
			}
		}
	}

	if len(out.parts) == 0 {
		out.parts = nil
	}
	if len(out.contentTypes) == 0 {
		out.contentTypes = nil
	}
	return out
}

var reRelID = regexp.MustCompile(`Id="rId(\d+)"`)

// patchPreservedParts re-injects preserved OOXML parts (VBA macros, customXml, externalLinks, controls)
// byte-for-byte into the saved archive and updates [Content_Types].xml and xl/_rels/workbook.xml.rels.
func patchPreservedParts(zipBytes []byte, wb *workbook.Workbook, isXLSM bool) ([]byte, error) {
	_, hasVBA := wb.PreservedParts[vbaProjectPath]
	macroMode := isXLSM || wb.IsMacroEnabled || hasVBA
	if len(wb.PreservedParts) == 0 && !macroMode {
		return zipBytes, nil
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("xlsxio: read zip for pass-through: %w", err)
	}

	existing := make(map[string]bool, len(zr.File))
	for _, f := range zr.File {
		existing[f.Name] = true
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			_ = zw.Close()
			return nil, err
		}

		switch f.Name {
		case "[Content_Types].xml":
			raw = patchContentTypesForPreserved(raw, wb.PreservedContentTypes, macroMode, hasVBA)
		case "xl/_rels/workbook.xml.rels":
			raw = patchWorkbookRelsForPreserved(raw, wb.PreservedWorkbookRels, hasVBA)
		}

		hdr := f.FileHeader
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(raw); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}

	// Write preserved entries in deterministic sorted order.
	names := make([]string, 0, len(wb.PreservedParts))
	for name := range wb.PreservedParts {
		if !existing[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(wb.PreservedParts[name]); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func patchContentTypesForPreserved(raw []byte, overrides map[string]string, macroMode, hasVBA bool) []byte {
	s := string(raw)
	if macroMode {
		s = strings.ReplaceAll(s, xlsxMainCT, xlsmMainCT)
	}
	var inserts strings.Builder
	if hasVBA && !strings.Contains(s, `Extension="bin"`) {
		inserts.WriteString(`<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/>`)
	}
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, partName := range keys {
		ct := overrides[partName]
		if ct == "" || strings.Contains(s, `PartName="`+partName+`"`) {
			continue
		}
		inserts.WriteString(`<Override PartName="` + partName + `" ContentType="` + ct + `"/>`)
	}
	if inserts.Len() == 0 {
		return []byte(s)
	}
	if idx := strings.LastIndex(s, "</Types>"); idx >= 0 {
		s = s[:idx] + inserts.String() + s[idx:]
	}
	return []byte(s)
}

func patchWorkbookRelsForPreserved(raw []byte, rels []workbook.PreservedRel, hasVBA bool) []byte {
	s := string(raw)
	maxID := 0
	for _, m := range reRelID.FindAllStringSubmatch(s, -1) {
		if len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > maxID {
				maxID = n
			}
		}
	}
	allRels := append([]workbook.PreservedRel(nil), rels...)
	if hasVBA {
		foundVBA := false
		for _, r := range allRels {
			if r.Type == vbaRelType {
				foundVBA = true
				break
			}
		}
		if !foundVBA {
			allRels = append(allRels, workbook.PreservedRel{Type: vbaRelType, Target: "vbaProject.bin"})
		}
	}
	var inserts strings.Builder
	for _, r := range allRels {
		if strings.Contains(s, `Target="`+r.Target+`"`) && strings.Contains(s, `Type="`+r.Type+`"`) {
			continue
		}
		maxID++
		fmt.Fprintf(&inserts, `<Relationship Id="rId%d" Type="%s" Target="%s"/>`, maxID, r.Type, r.Target)
	}
	if inserts.Len() == 0 {
		return raw
	}
	if idx := strings.LastIndex(s, "</Relationships>"); idx >= 0 {
		s = s[:idx] + inserts.String() + s[idx:]
	}
	return []byte(s)
}
