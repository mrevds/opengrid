package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// ImportedQuery is a Power Query (M) query found in an Excel file's DataMashup part.
// OpenGrid shows it read-only and preserves the original bytes when saving.
type ImportedQuery struct {
	Name string `json:"name"`
	M    string `json:"m"`
}

var dataMashupRe = regexp.MustCompile(`(?s)<(?:\w+:)?DataMashup[^>]*>(.*?)</(?:\w+:)?DataMashup>`)

// ExtractMashupQueries reads the M queries stored in preserved customXml parts (the DataMashup format:
// 4-byte version, 4-byte package length, an OPC zip with Formulas/Section1.m, then permissions/metadata).
func ExtractMashupQueries(parts map[string][]byte) []ImportedQuery {
	names := make([]string, 0, len(parts))
	for n := range parts {
		if strings.HasPrefix(n, "customXml/item") && strings.HasSuffix(n, ".xml") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		raw := parts[n]
		if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE { // UTF-16LE with BOM
			u := make([]uint16, 0, len(raw)/2)
			for i := 2; i+1 < len(raw); i += 2 {
				u = append(u, binary.LittleEndian.Uint16(raw[i:]))
			}
			raw = []byte(string(utf16.Decode(u)))
		}
		m := dataMashupRe.FindSubmatch(raw)
		if m == nil {
			continue
		}
		b64 := strings.Join(strings.Fields(string(m[1])), "")
		bin, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(bin) < 8 {
			continue
		}
		pkgLen := int(binary.LittleEndian.Uint32(bin[4:8]))
		if pkgLen <= 0 || 8+pkgLen > len(bin) {
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(bin[8:8+pkgLen]), int64(pkgLen))
		if err != nil {
			continue
		}
		for _, f := range zr.File {
			if !strings.EqualFold(f.Name, "Formulas/Section1.m") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			return splitSection(strings.TrimPrefix(string(data), "\xef\xbb\xbf"))
		}
	}
	return nil
}

var sharedRe = regexp.MustCompile(`(?m)^\s*shared\s+(#"[^"]+"|[A-Za-z_][\w.]*)\s*=`)

// splitSection splits a Section1.m document into one entry per `shared <name> = ...;` definition.
func splitSection(src string) []ImportedQuery {
	idx := sharedRe.FindAllStringSubmatchIndex(src, -1)
	out := make([]ImportedQuery, 0, len(idx))
	for i, m := range idx {
		name := strings.Trim(strings.TrimPrefix(src[m[2]:m[3]], "#"), `"`)
		end := len(src)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		body := strings.TrimSpace(src[m[1]:end])
		body = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(body), ";"))
		out = append(out, ImportedQuery{Name: name, M: body})
	}
	return out
}
