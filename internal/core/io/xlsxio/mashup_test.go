package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"testing"
)

func TestExtractMashupQueries(t *testing.T) {
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("Formulas/Section1.m")
	_, _ = w.Write([]byte("section Section1;\r\n\r\nshared Sales = let\r\n    Source = Excel.CurrentWorkbook(){[Name=\"T\"]}[Content]\r\nin\r\n    Source;\r\n\r\nshared #\"Top 10\" = let x = 1 in x;\r\n"))
	_ = zw.Close()
	pkg := zb.Bytes()
	bin := make([]byte, 8, 8+len(pkg)+4)
	binary.LittleEndian.PutUint32(bin[4:], uint32(len(pkg)))
	bin = append(bin, pkg...)
	bin = append(bin, 0, 0, 0, 0)
	xml := `<?xml version="1.0"?><DataMashup xmlns="http://schemas.microsoft.com/DataMashup">` + base64.StdEncoding.EncodeToString(bin) + `</DataMashup>`
	got := ExtractMashupQueries(map[string][]byte{"customXml/item1.xml": []byte(xml)})
	if len(got) != 2 || got[0].Name != "Sales" || got[1].Name != "Top 10" {
		t.Fatalf("queries = %+v", got)
	}
	if got[0].M == "" || got[1].M != "let x = 1 in x" {
		t.Fatalf("bodies = %+v", got)
	}
}
