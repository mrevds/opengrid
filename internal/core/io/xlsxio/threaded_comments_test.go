package xlsxio

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path/filepath"
	"regexp"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestThreadedCommentsAndNotesRoundtrip(t *testing.T) {
	wb := workbook.New()
	wb.Author = "Alice"
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Revenue"))
	sh.Comments[coord.CellRef{Row: 0, Col: 0}] = "Legacy note on A1"
	sh.Threads[coord.CellRef{Row: 1, Col: 0}] = &workbook.ThreadComment{
		ID:        "{ROOT-1}",
		Author:    "Alice",
		Text:      "Check Q4 numbers",
		CreatedAt: "2026-12-14T10:00:00Z",
		Resolved:  true,
		Replies: []workbook.ThreadReply{
			{
				ID:        "{REPLY-1}",
				Author:    "Bob",
				Text:      "Verified against ledger",
				CreatedAt: "2026-12-14T10:05:00Z",
			},
		},
	}

	out := filepath.Join(t.TempDir(), "threaded.xlsx")
	if err := WriteFileAtomic(out, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	gotWB, err := ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	gotSh := gotWB.ActiveSheet()
	if gotSh.Comments[coord.CellRef{Row: 0, Col: 0}] != "Legacy note on A1" {
		t.Fatalf("legacy note lost: %+v", gotSh.Comments)
	}
	tc := gotSh.Threads[coord.CellRef{Row: 1, Col: 0}]
	if tc == nil {
		t.Fatalf("threaded comment lost: %+v", gotSh.Threads)
	}
	if tc.Author != "Alice" || tc.Text != "Check Q4 numbers" || !tc.Resolved {
		t.Fatalf("thread root mismatch: %+v", tc)
	}
	if len(tc.Replies) != 1 || tc.Replies[0].Author != "Bob" || tc.Replies[0].Text != "Verified against ledger" {
		t.Fatalf("thread replies mismatch: %+v", tc.Replies)
	}

	// Inspect raw zip threadedComment1.xml to confirm all id and parentId values are valid ST_Guid {8-4-4-4-12}.
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatalf("zip.OpenReader: %v", err)
	}
	defer func() { _ = zr.Close() }()

	var rawTCXML []byte
	for _, zf := range zr.File {
		if zf.Name == "xl/threadedComments/threadedComment1.xml" {
			rc, err := zf.Open()
			if err != nil {
				t.Fatalf("open threadedComment1.xml: %v", err)
			}
			rawTCXML, err = io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatalf("read threadedComment1.xml: %v", err)
			}
			break
		}
	}
	if len(rawTCXML) == 0 {
		t.Fatalf("xl/threadedComments/threadedComment1.xml not found in output zip")
	}

	var doc struct {
		Items []struct {
			ID       string `xml:"id,attr"`
			ParentID string `xml:"parentId,attr"`
		} `xml:"threadedComment"`
	}
	if err := xml.Unmarshal(rawTCXML, &doc); err != nil {
		t.Fatalf("xml.Unmarshal threadedComment1.xml: %v", err)
	}
	if len(doc.Items) != 2 {
		t.Fatalf("threadedComment element count = %d, want 2", len(doc.Items))
	}
	guidRe := regexp.MustCompile(`^\{[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}\}$`)
	for i, item := range doc.Items {
		if !guidRe.MatchString(item.ID) {
			t.Fatalf("item %d id = %q, want valid ST_Guid {8-4-4-4-12}", i, item.ID)
		}
		if item.ParentID != "" && !guidRe.MatchString(item.ParentID) {
			t.Fatalf("item %d parentId = %q, want valid ST_Guid {8-4-4-4-12}", i, item.ParentID)
		}
	}
	if doc.Items[1].ParentID != doc.Items[0].ID {
		t.Fatalf("reply parentId = %q, want root id %q", doc.Items[1].ParentID, doc.Items[0].ID)
	}
}
