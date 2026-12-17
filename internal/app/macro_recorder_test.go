package app

import (
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
)

func TestMacroRecorderRecordAndReplay(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	if a.IsMacroRecording() {
		t.Fatal("expected IsMacroRecording() = false initially")
	}

	if err := a.StartMacroRecording(); err != nil {
		t.Fatalf("StartMacroRecording: %v", err)
	}
	if !a.IsMacroRecording() {
		t.Fatal("expected IsMacroRecording() = true after StartMacroRecording")
	}

	if _, err := a.SetCellInput(sid, 0, 0, "Header"); err != nil {
		t.Fatalf("SetCellInput A1: %v", err)
	}
	if _, err := a.SetCellInput(sid, 1, 0, "42"); err != nil {
		t.Fatalf("SetCellInput A2: %v", err)
	}
	if _, err := a.SetCellInput(sid, 2, 0, "=A2*2"); err != nil {
		t.Fatalf("SetCellInput A3: %v", err)
	}
	if _, err := a.SetCellInput(sid, 3, 0, "TEMP"); err != nil {
		t.Fatalf("SetCellInput A4: %v", err)
	}
	if _, err := a.SetCellInput(sid, 0, 3, "WIPE"); err != nil {
		t.Fatalf("SetCellInput D1: %v", err)
	}

	bold := true
	fill := "#1E293B"
	if _, err := a.ApplyStylePatch(sid, 0, 0, 0, 0, dto.StylePatch{
		Bold:      &bold,
		FillColor: &fill,
	}); err != nil {
		t.Fatalf("ApplyStylePatch A1: %v", err)
	}

	// Style patches without Starlark-supported kwargs should be skipped cleanly.
	borderAll := true
	if _, err := a.ApplyStylePatch(sid, 0, 0, 0, 0, dto.StylePatch{BorderAll: &borderAll}); err != nil {
		t.Fatalf("ApplyStylePatch border: %v", err)
	}

	if _, err := a.ClearRange(sid, 3, 0, 3, 0, false); err != nil {
		t.Fatalf("ClearRange A4: %v", err)
	}
	if _, err := a.ClearRangeMode(sid, 0, 3, 0, 3, "contents"); err != nil {
		t.Fatalf("ClearRangeMode D1: %v", err)
	}
	if _, err := a.AddSheet("Summary"); err != nil {
		t.Fatalf("AddSheet Summary: %v", err)
	}

	if !a.IsMacroRecording() {
		t.Fatal("expected IsMacroRecording() = true before StopMacroRecording")
	}
	inProgress := a.GetRecordedMacro()
	recorded := a.StopMacroRecording()
	if a.IsMacroRecording() {
		t.Fatal("expected IsMacroRecording() = false after StopMacroRecording")
	}
	if inProgress != recorded {
		t.Fatalf("GetRecordedMacro() = %q, StopMacroRecording() = %q", inProgress, recorded)
	}

	for _, want := range []string{
		"# Recorded OpenGrid macro",
		`sheet.set("A1", "Header")`,
		`sheet.set("A2", "42")`,
		`sheet.set("A3", "=A2*2")`,
		`sheet.set_style("A1", bold=True, fill="#1E293B")`,
		`sheet.clear("A4")`,
		`sheet.clear("D1")`,
		`workbook.add_sheet("Summary")`,
	} {
		if !strings.Contains(recorded, want) {
			t.Fatalf("recorded macro missing %q:\n%s", want, recorded)
		}
	}

	// Replay on a fresh App instance and verify cells, styles, added sheet, and single-step Undo.
	b := New(testEnv{dir: t.TempDir()}, nil, "")
	sidB := b.GetWorkbookMeta().ActiveSheetID

	res, err := b.RunMacro(sidB, recorded)
	if err != nil {
		t.Fatalf("RunMacro replay failed: %v\nscript:\n%s", err, recorded)
	}
	if res.CommandsApplied == 0 {
		t.Fatal("expected CommandsApplied > 0 on replay")
	}

	meta := b.GetWorkbookMeta()
	if len(meta.Sheets) != 2 || meta.Sheets[1].Name != "Summary" {
		t.Fatalf("sheets after replay = %+v, want Sheet1 and Summary", meta.Sheets)
	}

	vp, err := b.GetViewport(dto.ViewportRequest{SheetID: sidB, StartRow: 0, EndRow: 5, StartCol: 0, EndCol: 5})
	if err != nil {
		t.Fatalf("GetViewport: %v", err)
	}
	cells := make(map[coord.CellRef]dto.CellDTO, len(vp.Cells))
	for _, c := range vp.Cells {
		cells[coord.CellRef{Row: c.Row, Col: c.Col}] = c
	}

	if got := cells[coord.CellRef{Row: 0, Col: 0}].Display; got != "Header" {
		t.Fatalf("A1 display = %q, want Header", got)
	}
	if got := cells[coord.CellRef{Row: 1, Col: 0}].Display; got != "42" {
		t.Fatalf("A2 display = %q, want 42", got)
	}
	if got := cells[coord.CellRef{Row: 2, Col: 0}].Display; got != "84" {
		t.Fatalf("A3 display = %q, want 84", got)
	}
	if rawA3, _ := b.GetCellRaw(sidB, 2, 0); rawA3 != "=A2*2" {
		t.Fatalf("A3 raw = %q, want =A2*2", rawA3)
	}
	if rawA4, _ := b.GetCellRaw(sidB, 3, 0); rawA4 != "" {
		t.Fatalf("A4 raw = %q, want empty after clear", rawA4)
	}
	if rawD1, _ := b.GetCellRaw(sidB, 0, 3); rawD1 != "" {
		t.Fatalf("D1 raw = %q, want empty after clear", rawD1)
	}

	a1StyleID := cells[coord.CellRef{Row: 0, Col: 0}].StyleID
	a1Style := vp.Styles[a1StyleID]
	if !a1Style.Font.Bold || a1Style.FillColor != "#1E293B" {
		t.Fatalf("A1 style = %+v, want Bold=true and FillColor=#1E293B", a1Style)
	}

	// One Undo must revert the entire replayed macro cleanly.
	if _, err := b.Undo(); err != nil {
		t.Fatalf("Undo after replay: %v", err)
	}
	metaAfterUndo := b.GetWorkbookMeta()
	if len(metaAfterUndo.Sheets) != 1 {
		t.Fatalf("sheets after single Undo = %+v, want 1 sheet", metaAfterUndo.Sheets)
	}
	for _, ref := range []coord.CellRef{{Row: 0, Col: 0}, {Row: 1, Col: 0}, {Row: 2, Col: 0}} {
		if raw, _ := b.GetCellRaw(sidB, ref.Row, ref.Col); raw != "" {
			t.Fatalf("cell %s raw after Undo = %q, want empty", ref, raw)
		}
	}
	vpUndo, err := b.GetViewport(dto.ViewportRequest{SheetID: sidB, StartRow: 0, EndRow: 2, StartCol: 0, EndCol: 2})
	if err != nil {
		t.Fatalf("GetViewport after Undo: %v", err)
	}
	for _, c := range vpUndo.Cells {
		if c.Row == 0 && c.Col == 0 {
			st := vpUndo.Styles[c.StyleID]
			if st.Font.Bold || st.FillColor != "" {
				t.Fatalf("A1 style after Undo = %+v, want reset", st)
			}
		}
	}
}

func TestAllowLocalPythonSettingSync(t *testing.T) {
	defer funcs.SetAllowLocalPython(false)

	if funcs.AllowLocalPython() {
		t.Fatal("funcs.AllowLocalPython() = true by default, want false")
	}

	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	if funcs.AllowLocalPython() {
		t.Fatal("funcs.AllowLocalPython() = true after New with defaults, want false")
	}

	s := a.GetSettings()
	s.AllowLocalPython = true
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings(true): %v", err)
	}
	if !funcs.AllowLocalPython() {
		t.Fatal("funcs.AllowLocalPython() = false after SaveSettings(true), want true")
	}

	// Reloading App from persisted settings must also sync AllowLocalPython.
	funcs.SetAllowLocalPython(false)
	_ = New(testEnv{dir: dir}, nil, "")
	if !funcs.AllowLocalPython() {
		t.Fatal("funcs.AllowLocalPython() = false after New with saved AllowLocalPython=true, want true")
	}

	s.AllowLocalPython = false
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings(false): %v", err)
	}
	if funcs.AllowLocalPython() {
		t.Fatal("funcs.AllowLocalPython() = true after SaveSettings(false), want false")
	}
}
