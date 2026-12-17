package xlsxio

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

const (
	relTypePerson          = "http://schemas.microsoft.com/office/2017/10/relationships/person"
	relTypeThreadedComment = "http://schemas.microsoft.com/office/2017/10/relationships/threadedComment"
	ctPerson               = "application/vnd.ms-excel.person+xml"
	ctThreadedComment      = "application/vnd.ms-excel.threadedcomments+xml"
	nsThreadedComments     = "http://schemas.microsoft.com/office/spreadsheetml/2018/threadedcomments"
)

func hasAnyThreads(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, sh := range wb.Sheets {
		if len(sh.Threads) > 0 {
			return true
		}
	}
	return false
}

type threadedCommentsPackagePatch struct {
	extraFiles       map[string][]byte // zip path -> XML bytes for xl/persons/person.xml and xl/threadedComments/threadedCommentN.xml
	sheetRelsEntries map[string]string // sheet rels path -> Relationship element XML to inject/create
	contentTypeOvds  string            // Override XML elements to insert before </Types>
	workbookRelEntry string            // Relationship XML element to insert into xl/_rels/workbook.xml.rels
}

func buildThreadedCommentsPatch(wb *workbook.Workbook) threadedCommentsPackagePatch {
	var p threadedCommentsPackagePatch
	if !hasAnyThreads(wb) {
		return p
	}
	p.extraFiles = make(map[string][]byte)
	p.sheetRelsEntries = make(map[string]string)

	personIDByAuthor := make(map[string]string)
	var authors []string
	ensurePerson := func(author string) string {
		name := strings.TrimSpace(author)
		if name == "" {
			name = defaultAuthor
		}
		if id, ok := personIDByAuthor[name]; ok {
			return id
		}
		idx := len(authors) + 1
		id := fmt.Sprintf("{%08X-0000-4000-8000-000000000001}", idx)
		personIDByAuthor[name] = id
		authors = append(authors, name)
		return id
	}

	var ctBuf strings.Builder
	ctBuf.WriteString(`<Override PartName="/xl/persons/person.xml" ContentType="`)
	ctBuf.WriteString(ctPerson)
	ctBuf.WriteString(`"/>`)

	for i, sh := range wb.Sheets {
		if len(sh.Threads) == 0 {
			continue
		}
		sheetNum := i + 1
		tcPart := fmt.Sprintf("xl/threadedComments/threadedComment%d.xml", sheetNum)
		refs := make([]coord.CellRef, 0, len(sh.Threads))
		for ref, tc := range sh.Threads {
			if tc != nil {
				refs = append(refs, ref)
			}
		}
		sort.Slice(refs, func(a, b int) bool {
			if refs[a].Row != refs[b].Row {
				return refs[a].Row < refs[b].Row
			}
			return refs[a].Col < refs[b].Col
		})

		var xmlBuf strings.Builder
		xmlBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
		fmt.Fprintf(&xmlBuf, `<ThreadedComments xmlns="%s">`, nsThreadedComments)
		for _, ref := range refs {
			tc := sh.Threads[ref]
			rootID := toSTGuid(tc.ID, fmt.Sprintf("tc:%d:%s", sheetNum, ref.String()))
			pid := ensurePerson(tc.Author)
			doneAttr := ""
			if tc.Resolved {
				doneAttr = ` done="1"`
			}
			dtAttr := ""
			if tc.CreatedAt != "" {
				dtAttr = fmt.Sprintf(` dT="%s"`, xmlEscapeAttr(tc.CreatedAt))
			}
			fmt.Fprintf(&xmlBuf, `<threadedComment ref="%s"%s personId="%s" id="%s"%s><text>%s</text></threadedComment>`,
				xmlEscapeAttr(ref.String()), dtAttr, xmlEscapeAttr(pid), xmlEscapeAttr(rootID), doneAttr, xmlEscapeText(tc.Text))

			for rIdx, rp := range tc.Replies {
				rpID := toSTGuid(rp.ID, fmt.Sprintf("tc:%d:%s:r%d", sheetNum, ref.String(), rIdx+1))
				rpid := ensurePerson(rp.Author)
				rdt := ""
				if rp.CreatedAt != "" {
					rdt = fmt.Sprintf(` dT="%s"`, xmlEscapeAttr(rp.CreatedAt))
				}
				fmt.Fprintf(&xmlBuf, `<threadedComment ref="%s"%s personId="%s" id="%s" parentId="%s"><text>%s</text></threadedComment>`,
					xmlEscapeAttr(ref.String()), rdt, xmlEscapeAttr(rpid), xmlEscapeAttr(rpID), xmlEscapeAttr(rootID), xmlEscapeText(rp.Text))
			}
		}
		xmlBuf.WriteString(`</ThreadedComments>`)
		p.extraFiles[tcPart] = []byte(xmlBuf.String())

		fmt.Fprintf(&ctBuf, `<Override PartName="/%s" ContentType="%s"/>`, tcPart, ctThreadedComment)
		relsPath := fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", sheetNum)
		p.sheetRelsEntries[relsPath] = fmt.Sprintf(`<Relationship Id="rIdOgTC%d" Type="%s" Target="../threadedComments/threadedComment%d.xml"/>`,
			sheetNum, relTypeThreadedComment, sheetNum)
	}

	var pBuf strings.Builder
	pBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&pBuf, `<personList xmlns="%s">`, nsThreadedComments)
	for _, name := range authors {
		pid := personIDByAuthor[name]
		fmt.Fprintf(&pBuf, `<person displayName="%s" id="%s" userId="%s" providerId="None"/>`,
			xmlEscapeAttr(name), xmlEscapeAttr(pid), xmlEscapeAttr(name))
	}
	pBuf.WriteString(`</personList>`)
	p.extraFiles["xl/persons/person.xml"] = []byte(pBuf.String())
	p.contentTypeOvds = ctBuf.String()
	p.workbookRelEntry = fmt.Sprintf(`<Relationship Id="rIdOgPersons" Type="%s" Target="persons/person.xml"/>`, relTypePerson)
	return p
}

func isSTGuid(s string) bool {
	if len(s) != 38 || s[0] != '{' || s[37] != '}' {
		return false
	}
	if s[9] != '-' || s[14] != '-' || s[19] != '-' || s[24] != '-' {
		return false
	}
	for i := 1; i < 37; i++ {
		if i == 9 || i == 14 || i == 19 || i == 24 {
			continue
		}
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'A' && c <= 'F') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}

func toSTGuid(id, fallbackSeed string) string {
	key := strings.TrimSpace(id)
	if isSTGuid(key) {
		return strings.ToUpper(key)
	}
	if key == "" {
		key = fallbackSeed
	}
	sum := sha256.Sum256([]byte("opengrid-st-guid:" + key))
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("{%X-%X-%X-%X-%X}", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func injectXMLBeforeClosing(raw []byte, closingTag, snippet string) []byte {
	if snippet == "" {
		return raw
	}
	s := string(raw)
	if strings.Contains(s, snippet) {
		return raw
	}
	if idx := strings.LastIndex(s, closingTag); idx >= 0 {
		return []byte(s[:idx] + snippet + s[idx:])
	}
	return raw
}

func newRelsDocument(relEntry string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		relEntry +
		`</Relationships>`)
}

// parsePersonsXML reads xl/persons/person.xml mapping person ID -> displayName.
func parsePersonsXML(zf *zip.File) map[string]string {
	data, err := readZipFileBytes(zf)
	if err != nil || len(data) == 0 {
		return nil
	}
	var doc struct {
		Persons []struct {
			ID          string `xml:"id,attr"`
			DisplayName string `xml:"displayName,attr"`
			UserID      string `xml:"userId,attr"`
		} `xml:"person"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	out := make(map[string]string, len(doc.Persons))
	for _, p := range doc.Persons {
		name := strings.TrimSpace(p.DisplayName)
		if name == "" {
			name = strings.TrimSpace(p.UserID)
		}
		if name == "" {
			name = defaultAuthor
		}
		out[p.ID] = name
	}
	return out
}

// readSheetThreadedComments reads Excel 365 threaded comments for sheetPath into sh.Threads.
func readSheetThreadedComments(zr *zip.Reader, zipIndex map[string]*zip.File, sheetPath string, sh *workbook.Sheet, persons map[string]string) {
	tRels := relsOf(zr, sheetPath, "/threadedComment")
	if len(tRels) == 0 {
		return
	}
	if sh.Threads == nil {
		sh.Threads = make(map[coord.CellRef]*workbook.ThreadComment)
	}
	type rawTC struct {
		Ref      string `xml:"ref,attr"`
		DT       string `xml:"dT,attr"`
		PersonID string `xml:"personId,attr"`
		ID       string `xml:"id,attr"`
		ParentID string `xml:"parentId,attr"`
		Done     string `xml:"done,attr"`
		Text     string `xml:"text"`
	}
	for _, tcPath := range tRels {
		data, err := readZipFileBytes(zipIndex[tcPath])
		if err != nil || len(data) == 0 {
			continue
		}
		var doc struct {
			Items []rawTC `xml:"threadedComment"`
		}
		if xml.Unmarshal(data, &doc) != nil {
			continue
		}
		byID := make(map[string]*workbook.ThreadComment, len(doc.Items))
		var pendingReplies []rawTC
		for _, item := range doc.Items {
			author := persons[item.PersonID]
			if author == "" {
				author = defaultAuthor
			}
			if item.ParentID != "" {
				pendingReplies = append(pendingReplies, item)
				continue
			}
			ref, pErr := coord.ParseA1(item.Ref)
			if pErr != nil {
				continue
			}
			tc := &workbook.ThreadComment{
				ID:        item.ID,
				Author:    author,
				Text:      item.Text,
				CreatedAt: item.DT,
				Resolved:  item.Done == "1" || strings.EqualFold(item.Done, "true"),
			}
			sh.Threads[ref] = tc
			if item.ID != "" {
				byID[item.ID] = tc
			}
		}
		for _, rp := range pendingReplies {
			parent := byID[rp.ParentID]
			if parent == nil {
				if ref, pErr := coord.ParseA1(rp.Ref); pErr == nil {
					parent = sh.Threads[ref]
				}
			}
			if parent == nil {
				continue
			}
			author := persons[rp.PersonID]
			if author == "" {
				author = defaultAuthor
			}
			parent.Replies = append(parent.Replies, workbook.ThreadReply{
				ID:        rp.ID,
				Author:    author,
				Text:      rp.Text,
				CreatedAt: rp.DT,
			})
		}
	}
}
