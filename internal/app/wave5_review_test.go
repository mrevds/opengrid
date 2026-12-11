package app

import (
	"path/filepath"
	"testing"

	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestWave5_Review_WorkbookProtectionStatsCommentsAndSpelling(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Add a second sheet first so DeleteSheet/MoveSheet can be tested when structure is locked.
	r2, err := a.AddSheet("Отчёт")
	if err != nil {
		t.Fatal(err)
	}
	sid2 := r2.Meta.ActiveSheetID

	// 1. Protect workbook structure: blocks Add/Delete/Rename/Duplicate/Move; survives .xlsx roundtrip; Undo unlocks.
	protResp, err := a.SetWorkbookProtected(true)
	if err != nil || !protResp.Meta.WorkbookProtected {
		t.Fatalf("SetWorkbookProtected(true): resp=%+v err=%v", protResp.Meta, err)
	}
	if _, err := a.AddSheet("Третий"); err == nil {
		t.Error("expected AddSheet to fail while workbook structure is protected")
	}
	if _, err := a.RenameSheet(sid2, "Новое"); err == nil {
		t.Error("expected RenameSheet to fail while workbook structure is protected")
	}
	if _, err := a.DeleteSheet(sid2); err == nil {
		t.Error("expected DeleteSheet to fail while workbook structure is protected")
	}
	if _, err := a.DuplicateSheet(sid); err == nil {
		t.Error("expected DuplicateSheet to fail while workbook structure is protected")
	}
	if _, err := a.MoveSheet(sid2, -1); err == nil {
		t.Error("expected MoveSheet to fail while workbook structure is protected")
	}

	// Save protected workbook to .xlsx and verify ProtectStructure round-trips!
	outPath := filepath.Join(dir, "protected_book.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	reloaded := New(testEnv{dir: dir}, nil, "")
	if _, err := reloaded.OpenFile(outPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if !reloaded.GetWorkbookMeta().WorkbookProtected {
		t.Fatal("reopened workbook lost ProtectStructure flag")
	}
	if _, err := reloaded.AddSheet("Blocked"); err == nil {
		t.Fatal("reopened protected workbook should block AddSheet")
	}

	// Undo unlocks workbook structure.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if a.GetWorkbookMeta().WorkbookProtected {
		t.Fatal("Undo should disable workbook structure protection")
	}

	// 2. Workbook statistics across 2 sheets.
	_, _ = a.SetCellInput(sid, 0, 0, "Доход")
	_, _ = a.SetCellInput(sid, 1, 0, "100")
	_, _ = a.SetCellInput(sid, 2, 0, "=A2*2")
	_, _ = a.SetCellInput(sid2, 0, 0, "Итого")
	_, _ = a.SetComment(sid, 0, 0, "Проверить сумму")
	_, _ = a.SetComment(sid, 2, 0, "Формула удвоения")
	_, _ = a.SetComment(sid2, 0, 0, "Примечание на 2 листе")
	_, _ = a.MergeCells(sid, 3, 0, 3, 1, "center")
	if _, err := a.AddChart(analysis.ChartSpec{
		SheetID:   sid,
		Title:     "График",
		Type:      workbook.ChartColumn,
		DataRange: coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 2, Col: 1}},
	}); err != nil {
		t.Fatal(err)
	}

	stats, err := a.GetWorkbookStats(sid)
	if err != nil {
		t.Fatalf("GetWorkbookStats: %v", err)
	}
	if stats.Workbook.Sheets != 2 || stats.CurrentSheet.DataCells != 3 || stats.CurrentSheet.FormulaCells != 1 ||
		stats.CurrentSheet.Comments != 2 || stats.CurrentSheet.Charts != 1 || stats.CurrentSheet.Merges != 1 {
		t.Fatalf("unexpected current sheet stats: %+v", stats)
	}
	if stats.Workbook.DataCells != 4 || stats.Workbook.Comments != 3 {
		t.Fatalf("unexpected workbook totals: %+v", stats.Workbook)
	}

	// 3. ListComments (reading order) + DeleteAllComments + Undo.
	notes, err := a.ListComments(sid)
	if err != nil || len(notes) != 2 || notes[0].Addr != "A1" || notes[1].Addr != "A3" {
		t.Fatalf("ListComments = %+v (%v)", notes, err)
	}
	if _, err := a.DeleteAllComments(sid); err != nil {
		t.Fatalf("DeleteAllComments: %v", err)
	}
	if notesAfter, _ := a.ListComments(sid); len(notesAfter) != 0 {
		t.Fatalf("expected 0 comments after DeleteAllComments, got %+v", notesAfter)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if notesUndo, _ := a.ListComments(sid); len(notesUndo) != 2 {
		t.Fatalf("expected 2 comments restored after Undo, got %+v", notesUndo)
	}

	// 4. Spellcheck (F7): find Russian & English typos, replace word (undoable), add to user dictionary.
	_, _ = a.SetCellInput(sid, 5, 0, "Бухгалтирия и кастомслово")
	_, _ = a.SetCellInput(sid, 6, 0, "Please recieve report")

	issues, err := a.CheckSheetSpelling(sid)
	if err != nil {
		t.Fatalf("CheckSheetSpelling: %v", err)
	}
	if len(issues) != 3 {
		t.Fatalf("expected 3 spell issues (Бухгалтирия, кастомслово, recieve), got %+v", issues)
	}
	if _, err := a.ReplaceSpellWord(sid, 5, 0, "Бухгалтирия", "Бухгалтерия"); err != nil {
		t.Fatalf("ReplaceSpellWord: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 0}); got != value.String("Бухгалтерия и кастомслово") {
		t.Fatalf("after ReplaceSpellWord A6 = %+v", got)
	}
	if err := a.AddUserDictionaryWord("кастомслово"); err != nil {
		t.Fatalf("AddUserDictionaryWord: %v", err)
	}
	issuesAfter, err := a.CheckSheetSpelling(sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(issuesAfter) != 1 || issuesAfter[0].Word != "recieve" {
		t.Fatalf("expected only 'recieve' left, got %+v", issuesAfter)
	}
}
