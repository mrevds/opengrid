package xlsxio

import (
	"bytes"
	"encoding/xml"
	"fmt"

	"opengrid/internal/core/workbook"
)

const (
	dbConnsXMLPath = "customXml/opengrid_dbconns.xml"
	dbConnsXMLNS   = "urn:opengrid:dbconns:v1"
)

type dbConnsCustomXML struct {
	XMLName     xml.Name        `xml:"opengridDBConnections"`
	Xmlns       string          `xml:"xmlns,attr,omitempty"`
	Connections []dbConnElemXML `xml:"connection"`
}

type dbConnElemXML struct {
	ID          string `xml:"id,attr"`
	Name        string `xml:"name,attr"`
	Driver      string `xml:"driver,attr"`
	Host        string `xml:"host,attr,omitempty"`
	Port        int    `xml:"port,attr,omitempty"`
	Database    string `xml:"database,attr,omitempty"`
	Username    string `xml:"username,attr,omitempty"`
	SSLMode     string `xml:"sslMode,attr,omitempty"`
	FilePath    string `xml:"filePath,attr,omitempty"`
	TargetSheet string `xml:"targetSheet,attr,omitempty"`
	SavedQuery  string `xml:"savedQuery"`
}

// hasDBConnections reports whether wb defines any external database connections.
func hasDBConnections(wb *workbook.Workbook) bool {
	return wb != nil && len(wb.DBConnections) > 0
}

// buildDBConnsCustomXML serializes wb.DBConnections into an OpenGrid customXml payload
// without writing any passwords.
func buildDBConnsCustomXML(wb *workbook.Workbook) ([]byte, bool) {
	if !hasDBConnections(wb) {
		return nil, false
	}

	doc := dbConnsCustomXML{
		Xmlns:       dbConnsXMLNS,
		Connections: make([]dbConnElemXML, len(wb.DBConnections)),
	}
	for i, c := range wb.DBConnections {
		doc.Connections[i] = dbConnElemXML{
			ID:          c.ID,
			Name:        c.Name,
			Driver:      c.Driver,
			Host:        c.Host,
			Port:        c.Port,
			Database:    c.Database,
			Username:    c.Username,
			SSLMode:     c.SSLMode,
			FilePath:    c.FilePath,
			TargetSheet: c.TargetSheet,
			SavedQuery:  c.SavedQuery,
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

// applyDBConnsCustomXML decodes customXml database connections onto wb.DBConnections.
func applyDBConnsCustomXML(data []byte, wb *workbook.Workbook) error {
	if wb == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}

	var doc dbConnsCustomXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("xlsxio: decode db connections xml: %w", err)
	}
	if doc.XMLName.Local != "opengridDBConnections" {
		return fmt.Errorf("xlsxio: unexpected db connections xml root %q", doc.XMLName.Local)
	}
	if doc.XMLName.Space != "" && doc.XMLName.Space != dbConnsXMLNS {
		return fmt.Errorf("xlsxio: unexpected db connections xml namespace %q", doc.XMLName.Space)
	}

	if len(doc.Connections) == 0 {
		wb.DBConnections = nil
		return nil
	}

	conns := make([]workbook.DBConnectionSpec, len(doc.Connections))
	for i, c := range doc.Connections {
		conns[i] = workbook.DBConnectionSpec{
			ID:          c.ID,
			Name:        c.Name,
			Driver:      c.Driver,
			Host:        c.Host,
			Port:        c.Port,
			Database:    c.Database,
			Username:    c.Username,
			SSLMode:     c.SSLMode,
			FilePath:    c.FilePath,
			SavedQuery:  c.SavedQuery,
			TargetSheet: c.TargetSheet,
		}
	}
	wb.DBConnections = conns
	return nil
}
