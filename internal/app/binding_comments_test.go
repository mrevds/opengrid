package app

import (
	"regexp"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

func TestThreadedCommentsWorkflow(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	s := a.GetSettings()
	s.UserName = "Jane Doe"
	_, _ = a.SaveSettings(s)
	sid := a.GetWorkbookMeta().ActiveSheetID

	if _, err := a.AddThreadComment(sid, 0, 0, "Please check Q1"); err != nil {
		t.Fatalf("AddThreadComment: %v", err)
	}
	if _, err := a.ReplyThreadComment(sid, 0, 0, "Looks accurate"); err != nil {
		t.Fatalf("ReplyThreadComment: %v", err)
	}
	if _, err := a.ResolveThreadComment(sid, 0, 0, true); err != nil {
		t.Fatalf("ResolveThreadComment: %v", err)
	}

	threads := a.ListThreadComments(sid)
	if len(threads) != 1 || threads[0].Author != "Jane Doe" || !threads[0].Resolved || len(threads[0].Replies) != 1 {
		t.Fatalf("unexpected threads: %+v", threads)
	}

	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 2, StartCol: 0, EndCol: 2})
	if err != nil {
		t.Fatalf("GetViewport: %v", err)
	}
	var found bool
	for _, c := range vp.Cells {
		if c.Row == 0 && c.Col == 0 {
			found = c.HasThread && c.ThreadResolved && c.ThreadCount == 2
		}
	}
	if !found {
		t.Fatalf("expected HasThread & ThreadResolved in viewport cells: %+v", vp.Cells)
	}

	// Row insert above row 0 shifts A1 -> A2 cleanly.
	if _, err := a.InsertRows(sid, 0, 1); err != nil {
		t.Fatalf("InsertRows: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if sh.Threads[coord.CellRef{Row: 1, Col: 0}] == nil {
		t.Fatalf("thread did not shift on InsertRows: %+v", sh.Threads)
	}

	if _, err := a.DeleteThreadComment(sid, 1, 0); err != nil {
		t.Fatalf("DeleteThreadComment: %v", err)
	}
	if len(a.ListThreadComments(sid)) != 0 {
		t.Fatalf("expected 0 threads after delete")
	}
}

func TestThreadedCommentsUndoDirtyGUIDAndProtection(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	guidRe := regexp.MustCompile(`^\{[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}\}$`)

	if a.history.Dirty() || a.GetWorkbookMeta().Dirty {
		t.Fatal("fresh workbook should not be dirty")
	}

	if _, err := a.AddThreadComment(sid, 0, 0, "Root note"); err != nil {
		t.Fatalf("AddThreadComment: %v", err)
	}
	if !a.history.Dirty() || !a.GetWorkbookMeta().Dirty {
		t.Fatal("expected Dirty() == true after AddThreadComment")
	}
	threads := a.ListThreadComments(sid)
	if len(threads) != 1 || !guidRe.MatchString(threads[0].ID) {
		t.Fatalf("expected GUID root ID, got %+v", threads)
	}

	if _, err := a.ReplyThreadComment(sid, 0, 0, "Reply 1"); err != nil {
		t.Fatalf("ReplyThreadComment: %v", err)
	}
	threads = a.ListThreadComments(sid)
	if len(threads[0].Replies) != 1 || !guidRe.MatchString(threads[0].Replies[0].ID) {
		t.Fatalf("expected GUID reply ID, got %+v", threads[0].Replies)
	}

	if _, err := a.ResolveThreadComment(sid, 0, 0, true); err != nil {
		t.Fatalf("ResolveThreadComment: %v", err)
	}
	if !a.ListThreadComments(sid)[0].Resolved {
		t.Fatal("expected thread resolved")
	}

	// Undo Resolve -> open again.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo Resolve: %v", err)
	}
	if a.ListThreadComments(sid)[0].Resolved {
		t.Fatal("expected thread unresolved after Undo")
	}

	// Undo Reply -> 0 replies.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo Reply: %v", err)
	}
	if len(a.ListThreadComments(sid)[0].Replies) != 0 {
		t.Fatal("expected 0 replies after Undo")
	}

	// Undo Add -> 0 threads.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo Add: %v", err)
	}
	if len(a.ListThreadComments(sid)) != 0 {
		t.Fatal("expected 0 threads after Undo of Add")
	}

	// Redo Add -> thread returns.
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo Add: %v", err)
	}
	if len(a.ListThreadComments(sid)) != 1 {
		t.Fatal("expected 1 thread after Redo")
	}

	// Delete + Undo restores thread.
	if _, err := a.DeleteThreadComment(sid, 0, 0); err != nil {
		t.Fatalf("DeleteThreadComment: %v", err)
	}
	if len(a.ListThreadComments(sid)) != 0 {
		t.Fatal("expected 0 threads after delete")
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo Delete: %v", err)
	}
	if len(a.ListThreadComments(sid)) != 1 {
		t.Fatal("expected thread restored after Undo of Delete")
	}

	// Protected sheet rejects all 4 thread comment mutations on locked cells.
	if _, err := a.SetSheetProtected(sid, true); err != nil {
		t.Fatalf("SetSheetProtected: %v", err)
	}
	if _, err := a.AddThreadComment(sid, 0, 0, "Blocked"); err == nil {
		t.Fatal("expected protected sheet error on AddThreadComment")
	}
	if _, err := a.ReplyThreadComment(sid, 0, 0, "Blocked"); err == nil {
		t.Fatal("expected protected sheet error on ReplyThreadComment")
	}
	if _, err := a.ResolveThreadComment(sid, 0, 0, true); err == nil {
		t.Fatal("expected protected sheet error on ResolveThreadComment")
	}
	if _, err := a.DeleteThreadComment(sid, 0, 0); err == nil {
		t.Fatal("expected protected sheet error on DeleteThreadComment")
	}
}
