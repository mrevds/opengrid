package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 32, G: 112, B: 192, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestEquationCRUDUndoRedoAndProtection(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	resp, err := a.AddEquation(sid, dto.EquationDTO{
		Latex: `\frac{-b \pm \sqrt{b^2-4ac}}{2a}`,
		Color: "#1e293b",
	})
	if err != nil {
		t.Fatalf("AddEquation: %v", err)
	}
	if !resp.Meta.Dirty || !resp.Meta.CanUndo {
		t.Fatalf("expected dirty and undoable after AddEquation, got %+v", resp.Meta)
	}

	list, err := a.ListEquations(sid)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListEquations: len=%d err=%v", len(list), err)
	}
	eq := list[0]
	if eq.ID == "" || eq.Width != defaultEquationWidth || eq.Height != defaultEquationHeight || eq.FontSize != defaultEquationFontPx {
		t.Fatalf("unexpected defaults on equation: %+v", eq)
	}
	if eq.X <= 0 || eq.Y <= 0 {
		t.Fatalf("expected positive default X/Y, got (%v, %v)", eq.X, eq.Y)
	}

	sh, _ := a.wb.SheetByID(sid)
	if sh.Equations[0].Anchor == nil {
		t.Fatal("expected equation anchor to be initialized")
	}

	if _, err := a.UpdateEquation(sid, dto.EquationDTO{
		ID:       eq.ID,
		Latex:    `E = mc^2`,
		X:        240,
		Y:        160,
		Width:    320,
		Height:   96,
		FontSize: 22,
		Color:    "#0f172a",
	}); err != nil {
		t.Fatalf("UpdateEquation: %v", err)
	}

	list, _ = a.ListEquations(sid)
	if list[0].Latex != `E = mc^2` || list[0].X != 240 || list[0].Width != 320 || list[0].FontSize != 22 || list[0].Color != "#0f172a" {
		t.Fatalf("UpdateEquation did not persist: %+v", list[0])
	}

	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo update: %v", err)
	}
	list, _ = a.ListEquations(sid)
	if list[0].Latex != `\frac{-b \pm \sqrt{b^2-4ac}}{2a}` || list[0].Width != defaultEquationWidth {
		t.Fatalf("Undo did not restore original equation: %+v", list[0])
	}

	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo update: %v", err)
	}
	list, _ = a.ListEquations(sid)
	if list[0].Latex != `E = mc^2` {
		t.Fatalf("Redo did not reapply equation update: %+v", list[0])
	}

	if _, err := a.DeleteEquation(sid, eq.ID); err != nil {
		t.Fatalf("DeleteEquation: %v", err)
	}
	list, _ = a.ListEquations(sid)
	if len(list) != 0 {
		t.Fatalf("expected 0 equations after delete, got %d", len(list))
	}

	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo delete: %v", err)
	}
	list, _ = a.ListEquations(sid)
	if len(list) != 1 || list[0].ID != eq.ID {
		t.Fatalf("expected equation restored on Undo delete, got %+v", list)
	}

	// Protection checks
	sh.Protected = true
	if _, err := a.AddEquation(sid, dto.EquationDTO{Latex: "x+1"}); err == nil {
		t.Error("expected AddEquation to fail on protected sheet")
	}
	if _, err := a.UpdateEquation(sid, dto.EquationDTO{ID: eq.ID, Latex: "x+2"}); err == nil {
		t.Error("expected UpdateEquation to fail on protected sheet")
	}
	if _, err := a.DeleteEquation(sid, eq.ID); err == nil {
		t.Error("expected DeleteEquation to fail on protected sheet")
	}
}

func TestSmartArtCRUDUndoRedoReadOnlyAndProtection(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	if _, err := a.AddSmartArt(sid, dto.SmartArtDTO{Layout: "cycle", Category: "cycle"}); err != nil {
		t.Fatalf("AddSmartArt: %v", err)
	}
	list, err := a.ListSmartArts(sid)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListSmartArts: len=%d err=%v", len(list), err)
	}
	sa := list[0]
	if sa.Width != defaultSmartArtWidth || sa.Height != defaultSmartArtHeight || sa.Palette != "copper" || len(sa.Nodes) != 3 {
		t.Fatalf("unexpected SmartArt defaults: %+v", sa)
	}

	if _, err := a.UpdateSmartArt(sid, dto.SmartArtDTO{
		ID:       sa.ID,
		Layout:   "hierarchy",
		Category: "hierarchy",
		Palette:  "emerald",
		Nodes: []dto.SmartArtNodeDTO{
			{ID: "n1", Text: "Root", Level: 0},
			{ID: "n2", Text: "Child", Level: 1},
		},
		X:      210,
		Y:      130,
		Width:  500,
		Height: 300,
	}); err != nil {
		t.Fatalf("UpdateSmartArt: %v", err)
	}
	list, _ = a.ListSmartArts(sid)
	if list[0].Layout != "hierarchy" || list[0].Palette != "emerald" || len(list[0].Nodes) != 2 {
		t.Fatalf("UpdateSmartArt did not persist: %+v", list[0])
	}

	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo SmartArt edit: %v", err)
	}
	list, _ = a.ListSmartArts(sid)
	if list[0].Layout != "cycle" || list[0].Palette != "copper" || len(list[0].Nodes) != 3 {
		t.Fatalf("Undo did not restore SmartArt: %+v", list[0])
	}

	if _, err := a.DeleteSmartArt(sid, sa.ID); err != nil {
		t.Fatalf("DeleteSmartArt: %v", err)
	}
	if list, _ = a.ListSmartArts(sid); len(list) != 0 {
		t.Fatalf("expected 0 SmartArts after delete, got %d", len(list))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo SmartArt delete: %v", err)
	}
	if list, _ = a.ListSmartArts(sid); len(list) != 1 {
		t.Fatalf("expected SmartArt restored on Undo, got %d", len(list))
	}

	// ReadOnly third-party SmartArt: reject text/layout edits, allow move/resize.
	if _, err := a.AddSmartArt(sid, dto.SmartArtDTO{
		Layout:   "imported-vendor",
		Category: "other",
		Palette:  "cobalt",
		Nodes:    []dto.SmartArtNodeDTO{{ID: "ro-1", Text: "Locked", Level: 0}},
		ReadOnly: true,
	}); err != nil {
		t.Fatalf("AddSmartArt ReadOnly: %v", err)
	}
	list, _ = a.ListSmartArts(sid)
	ro := list[1]
	if _, err := a.UpdateSmartArt(sid, dto.SmartArtDTO{
		ID:    ro.ID,
		Nodes: []dto.SmartArtNodeDTO{{ID: "ro-1", Text: "Tampered", Level: 0}},
	}); err == nil {
		t.Error("expected node text edit on ReadOnly SmartArt to fail")
	}
	if _, err := a.UpdateSmartArt(sid, dto.SmartArtDTO{
		ID:     ro.ID,
		Layout: "process",
	}); err == nil {
		t.Error("expected layout edit on ReadOnly SmartArt to fail")
	}
	// Move/resize with unchanged metadata should succeed.
	roMove := ro
	roMove.X = 330
	roMove.Y = 220
	roMove.Width = 480
	roMove.Height = 280
	if _, err := a.UpdateSmartArt(sid, roMove); err != nil {
		t.Fatalf("expected move/resize on ReadOnly SmartArt to succeed, got %v", err)
	}
	list, _ = a.ListSmartArts(sid)
	if list[1].X != 330 || list[1].Y != 220 || list[1].Width != 480 || list[1].Height != 280 {
		t.Fatalf("ReadOnly move/resize did not update geometry: %+v", list[1])
	}

	// Sheet protection checks.
	sh, _ := a.wb.SheetByID(sid)
	sh.Protected = true
	if _, err := a.AddSmartArt(sid, dto.SmartArtDTO{}); err == nil {
		t.Error("expected AddSmartArt to fail on protected sheet")
	}
	if _, err := a.UpdateSmartArt(sid, dto.SmartArtDTO{ID: sa.ID, X: 100}); err == nil {
		t.Error("expected UpdateSmartArt to fail on protected sheet")
	}
	if _, err := a.DeleteSmartArt(sid, sa.ID); err == nil {
		t.Error("expected DeleteSmartArt to fail on protected sheet")
	}
}

func TestEmbeddedObjectLifecycleAndSync(t *testing.T) {
	origOpener := openEmbeddedFileFunc
	var openedPath string
	openEmbeddedFileFunc = func(p string) error {
		openedPath = p
		return nil
	}
	t.Cleanup(func() { openEmbeddedFileFunc = origOpener })

	tmpDir := t.TempDir()
	a := New(testEnv{dir: tmpDir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	srcPath := filepath.Join(tmpDir, "notes.txt")
	if err := os.WriteFile(srcPath, []byte("hello v1"), 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}

	if _, err := a.InsertEmbeddedObjectFile(sid, srcPath, "", 180, 140); err != nil {
		t.Fatalf("InsertEmbeddedObjectFile: %v", err)
	}
	list, err := a.ListEmbeddedObjects(sid)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListEmbeddedObjects: len=%d err=%v", len(list), err)
	}
	obj := list[0]
	if obj.Label != "notes.txt" || obj.FileName != "notes.txt" || obj.SizeBytes != 8 || obj.Width != defaultEmbeddedWidth || obj.Height != defaultEmbeddedHeight {
		t.Fatalf("unexpected embedded object metadata: %+v", obj)
	}
	if !strings.HasPrefix(obj.MimeType, "text/plain") {
		t.Fatalf("expected text/plain MIME type, got %q", obj.MimeType)
	}

	// Reject files > 25 MiB.
	hugePath := filepath.Join(tmpDir, "huge.bin")
	if err := os.WriteFile(hugePath, []byte{0}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(hugePath, maxEmbeddedObjectBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := a.InsertEmbeddedObjectFile(sid, hugePath, "", 0, 0); err == nil {
		t.Error("expected >25 MiB file to be rejected")
	}

	// Open -> edit temp file -> Sync -> Undo/Redo.
	tempPath, err := a.OpenEmbeddedObject(sid, obj.ID)
	if err != nil {
		t.Fatalf("OpenEmbeddedObject: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(tempPath)) })
	if openedPath != tempPath {
		t.Fatalf("expected opener called with %q, got %q", tempPath, openedPath)
	}
	info, err := os.Stat(tempPath)
	if err != nil {
		t.Fatalf("stat temp file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions on temp file, got %v", info.Mode().Perm())
	}

	if err := os.WriteFile(tempPath, []byte("hello v2 edited"), 0o600); err != nil {
		t.Fatalf("edit temp file: %v", err)
	}
	if _, err := a.SyncEmbeddedObject(sid, obj.ID); err != nil {
		t.Fatalf("SyncEmbeddedObject: %v", err)
	}

	sh, _ := a.wb.SheetByID(sid)
	if string(sh.EmbeddedObjects[0].Data) != "hello v2 edited" {
		t.Fatalf("expected synced payload, got %q", string(sh.EmbeddedObjects[0].Data))
	}

	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo sync: %v", err)
	}
	if string(sh.EmbeddedObjects[0].Data) != "hello v1" {
		t.Fatalf("expected Undo to restore original bytes, got %q", string(sh.EmbeddedObjects[0].Data))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo sync: %v", err)
	}
	if string(sh.EmbeddedObjects[0].Data) != "hello v2 edited" {
		t.Fatalf("expected Redo to restore updated bytes, got %q", string(sh.EmbeddedObjects[0].Data))
	}

	if _, err := a.MoveEmbeddedObject(sid, obj.ID, 310, 220, 210, 90); err != nil {
		t.Fatalf("MoveEmbeddedObject: %v", err)
	}
	if sh.EmbeddedObjects[0].X != 310 || sh.EmbeddedObjects[0].Y != 220 || sh.EmbeddedObjects[0].Width != 210 || sh.EmbeddedObjects[0].Height != 90 {
		t.Fatalf("MoveEmbeddedObject did not persist: %+v", sh.EmbeddedObjects[0])
	}

	if _, err := a.DeleteEmbeddedObject(sid, obj.ID); err != nil {
		t.Fatalf("DeleteEmbeddedObject: %v", err)
	}
	if len(sh.EmbeddedObjects) != 0 {
		t.Fatalf("expected 0 embedded objects after delete, got %d", len(sh.EmbeddedObjects))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo delete embedded object: %v", err)
	}
	if len(sh.EmbeddedObjects) != 1 {
		t.Fatalf("expected embedded object restored on Undo, got %d", len(sh.EmbeddedObjects))
	}

	sh.Protected = true
	if _, err := a.InsertEmbeddedObjectFile(sid, srcPath, "", 0, 0); err == nil {
		t.Error("expected InsertEmbeddedObjectFile to fail on protected sheet")
	}
	if _, err := a.SyncEmbeddedObject(sid, obj.ID); err == nil {
		t.Error("expected SyncEmbeddedObject to fail on protected sheet")
	}
	if _, err := a.MoveEmbeddedObject(sid, obj.ID, 100, 100, 170, 76); err == nil {
		t.Error("expected MoveEmbeddedObject to fail on protected sheet")
	}
	if _, err := a.DeleteEmbeddedObject(sid, obj.ID); err == nil {
		t.Error("expected DeleteEmbeddedObject to fail on protected sheet")
	}
}

func TestScreenshotCaptureRoundtripAndUndo(t *testing.T) {
	origCapture := captureScreenFunc
	t.Cleanup(func() { captureScreenFunc = origCapture })

	tmpDir := t.TempDir()
	a := New(testEnv{dir: tmpDir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Reject invalid mode.
	if _, err := a.CaptureScreenshot(sid, "fullscreen"); err == nil {
		t.Error("expected invalid screenshot mode to fail")
	}

	// Cancelled screenshot returns clear error.
	captureScreenFunc = func(mode string) ([]byte, error) {
		return nil, nil
	}
	if _, err := a.CaptureScreenshot(sid, ""); err == nil || !strings.Contains(err.Error(), "screenshot cancelled") {
		t.Fatalf("expected 'screenshot cancelled', got %v", err)
	}

	// Valid 1040x520 PNG is clamped to width 520 preserving 2:1 aspect ratio -> height 260.
	pngBytes := makeTestPNG(t, 1040, 520)
	var seenMode string
	captureScreenFunc = func(mode string) ([]byte, error) {
		seenMode = mode
		return pngBytes, nil
	}
	resp, err := a.CaptureScreenshot(sid, "")
	if err != nil {
		t.Fatalf("CaptureScreenshot: %v", err)
	}
	if seenMode != "region" {
		t.Fatalf("expected default mode 'region', got %q", seenMode)
	}
	if !resp.Meta.Dirty || !resp.Meta.CanUndo {
		t.Fatalf("expected dirty and undoable after screenshot, got %+v", resp.Meta)
	}

	sh, _ := a.wb.SheetByID(sid)
	if len(sh.Images) != 1 {
		t.Fatalf("expected 1 image on sheet, got %d", len(sh.Images))
	}
	img := sh.Images[0]
	if img.Width != 520 || img.Height != 260 || img.Ext != ".png" || !strings.HasPrefix(img.DataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected screenshot image spec: width=%v height=%v ext=%q", img.Width, img.Height, img.Ext)
	}

	// Survives .xlsx SaveFile -> OpenFile roundtrip.
	xlsxPath := filepath.Join(tmpDir, "shot.xlsx")
	if _, err := a.SaveFile(xlsxPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	a2 := New(testEnv{dir: tmpDir}, nil, "")
	if _, err := a2.OpenFile(xlsxPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	sh2, _ := a2.wb.SheetByID(a2.GetWorkbookMeta().ActiveSheetID)
	if len(sh2.Images) != 1 || !strings.HasPrefix(sh2.Images[0].DataURL, "data:image/png;base64,") {
		t.Fatalf("expected screenshot image to roundtrip through .xlsx, got %+v", sh2.Images)
	}

	// Undo removes screenshot, Redo restores it.
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo screenshot: %v", err)
	}
	if len(sh.Images) != 0 {
		t.Fatalf("expected 0 images after Undo, got %d", len(sh.Images))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo screenshot: %v", err)
	}
	if len(sh.Images) != 1 {
		t.Fatalf("expected 1 image after Redo, got %d", len(sh.Images))
	}

	// Protected sheet rejects CaptureScreenshot.
	sh.Protected = true
	if _, err := a.CaptureScreenshot(sid, "window"); err == nil {
		t.Error("expected CaptureScreenshot to fail on protected sheet")
	}
}
