package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"

	"opengrid/internal/core/workbook"
)

const (
	queriesXMLPath     = "customXml/opengrid_queries.xml"
	queriesXMLNS       = "urn:opengrid:queries:v1"
	queriesContentType = "application/xml"
	queriesRelType     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml"
)

type xmlQueriesDoc struct {
	XMLName xml.Name       `xml:"opengridQueries"`
	Xmlns   string         `xml:"xmlns,attr"`
	Queries []xmlQueryElem `xml:"query"`
}

type xmlQueryElem struct {
	ID          string        `xml:"id,attr"`
	Name        string        `xml:"name,attr"`
	SourceSheet string        `xml:"sourceSheet,attr,omitempty"`
	SourceTable string        `xml:"sourceTable,attr,omitempty"`
	SourceRange string        `xml:"sourceRange,attr,omitempty"`
	TargetSheet string        `xml:"targetSheet,attr,omitempty"`
	Steps       []xmlStepElem `xml:"step"`
}

type xmlStepElem struct {
	Kind       string   `xml:"kind,attr"`
	Column     string   `xml:"column,attr,omitempty"`
	Operator   string   `xml:"operator,attr,omitempty"`
	Value      string   `xml:"value,attr,omitempty"`
	Desc       bool     `xml:"desc,attr,omitempty"`
	IDCols     int      `xml:"idCols,attr,omitempty"`
	RightSheet string   `xml:"rightSheet,attr,omitempty"`
	LeftKey    string   `xml:"leftKey,attr,omitempty"`
	RightKey   string   `xml:"rightKey,attr,omitempty"`
	JoinType   string   `xml:"joinType,attr,omitempty"`
	GroupCol   string   `xml:"groupCol,attr,omitempty"`
	AggCol     string   `xml:"aggCol,attr,omitempty"`
	AggFunc    string   `xml:"aggFunc,attr,omitempty"`
	NewCol     string   `xml:"newCol,attr,omitempty"`
	Expr       string   `xml:"expr,attr,omitempty"`
	Columns    []string `xml:"col,omitempty"`
}

type queriesPackagePatch struct {
	extraFiles       map[string][]byte
	contentTypeOvds  string
	workbookRelEntry string
}

func hasPowerQueries(wb *workbook.Workbook) bool {
	return wb != nil && len(wb.Queries) > 0
}

func buildQueriesCustomXML(wb *workbook.Workbook) ([]byte, bool) {
	if !hasPowerQueries(wb) {
		return nil, false
	}

	doc := xmlQueriesDoc{
		Xmlns:   queriesXMLNS,
		Queries: make([]xmlQueryElem, len(wb.Queries)),
	}
	for i, q := range wb.Queries {
		steps := make([]xmlStepElem, len(q.Steps))
		for j, st := range q.Steps {
			steps[j] = xmlStepElem{
				Kind:       st.Kind,
				Column:     st.Column,
				Operator:   st.Operator,
				Value:      st.Value,
				Desc:       st.Desc,
				IDCols:     st.IDCols,
				RightSheet: st.RightSheet,
				LeftKey:    st.LeftKey,
				RightKey:   st.RightKey,
				JoinType:   st.JoinType,
				GroupCol:   st.GroupCol,
				AggCol:     st.AggCol,
				AggFunc:    st.AggFunc,
				NewCol:     st.NewCol,
				Expr:       st.Expr,
				Columns:    append([]string(nil), st.Columns...),
			}
		}
		doc.Queries[i] = xmlQueryElem{
			ID:          q.ID,
			Name:        q.Name,
			SourceSheet: q.SourceSheet,
			SourceTable: q.SourceTable,
			SourceRange: q.SourceRange,
			TargetSheet: q.TargetSheet,
			Steps:       steps,
		}
	}

	body, err := xml.MarshalIndent(&doc, "", "  ")
	if err != nil {
		return nil, false
	}
	out := make([]byte, 0, len(xml.Header)+len(body)+1)
	out = append(out, xml.Header...)
	out = append(out, body...)
	out = append(out, '\n')
	return out, true
}

func parseQueriesCustomXML(data []byte) ([]workbook.PowerQuery, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}

	var doc xmlQueriesDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("xlsxio: parse queries xml: %w", err)
	}
	if doc.Xmlns != "" && doc.Xmlns != queriesXMLNS {
		return nil, fmt.Errorf("xlsxio: unexpected queries xml namespace %q", doc.Xmlns)
	}

	out := make([]workbook.PowerQuery, len(doc.Queries))
	for i, qe := range doc.Queries {
		steps := make([]workbook.QueryStep, len(qe.Steps))
		for j, se := range qe.Steps {
			steps[j] = workbook.QueryStep{
				Kind:       se.Kind,
				Column:     se.Column,
				Operator:   se.Operator,
				Value:      se.Value,
				Columns:    append([]string(nil), se.Columns...),
				Desc:       se.Desc,
				IDCols:     se.IDCols,
				RightSheet: se.RightSheet,
				LeftKey:    se.LeftKey,
				RightKey:   se.RightKey,
				JoinType:   se.JoinType,
				GroupCol:   se.GroupCol,
				AggCol:     se.AggCol,
				AggFunc:    se.AggFunc,
				NewCol:     se.NewCol,
				Expr:       se.Expr,
			}
		}
		out[i] = workbook.PowerQuery{
			ID:          qe.ID,
			Name:        qe.Name,
			SourceSheet: qe.SourceSheet,
			SourceTable: qe.SourceTable,
			SourceRange: qe.SourceRange,
			TargetSheet: qe.TargetSheet,
			Steps:       steps,
		}
	}
	return out, nil
}

func buildQueriesPackagePatch(wb *workbook.Workbook) queriesPackagePatch {
	var p queriesPackagePatch
	xmlBytes, ok := buildQueriesCustomXML(wb)
	if !ok {
		return p
	}
	p.extraFiles = map[string][]byte{
		queriesXMLPath: xmlBytes,
	}
	p.contentTypeOvds = fmt.Sprintf(`<Override PartName="/%s" ContentType="%s"/>`, queriesXMLPath, queriesContentType)
	p.workbookRelEntry = fmt.Sprintf(`<Relationship Id="rIdOgQueries" Type="%s" Target="../%s"/>`, queriesRelType, queriesXMLPath)
	return p
}

func readQueriesFromZip(zipIndex map[string]*zip.File, wb *workbook.Workbook) {
	if wb == nil || zipIndex == nil {
		return
	}
	zf := zipIndex[queriesXMLPath]
	if zf == nil {
		return
	}
	data, err := readZipFileBytes(zf)
	if err != nil || len(data) == 0 {
		return
	}
	queries, err := parseQueriesCustomXML(data)
	if err != nil || len(queries) == 0 {
		return
	}
	wb.Queries = queries
}
