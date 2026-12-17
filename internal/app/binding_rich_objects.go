package app

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/workbook"
)

const (
	defaultRichObjectX     = 120.0
	defaultRichObjectY     = 80.0
	defaultEquationWidth   = 260.0
	defaultEquationHeight  = 72.0
	defaultEquationFontPx  = 16.0
	defaultSmartArtWidth   = 420.0
	defaultSmartArtHeight  = 240.0
	defaultEmbeddedWidth   = 170.0
	defaultEmbeddedHeight  = 76.0
	maxEmbeddedObjectBytes = 25 << 20 // 25 MiB
)

var (
	oleTempPaths         sync.Map
	openEmbeddedFileFunc = openFileWithOS
)

func oleTempKey(sheetID, id string) string {
	return sheetID + ":" + id
}

func defaultXY(x, y float64) (float64, float64) {
	if x <= 0 {
		x = defaultRichObjectX
	}
	if y <= 0 {
		y = defaultRichObjectY
	}
	return x, y
}

func setEquationAnchor(sh *workbook.Sheet, eq *workbook.EquationSpec) {
	ref, ox, oy := sh.PixelToAnchor(eq.X, eq.Y)
	eq.Anchor = &ref
	eq.OffX, eq.OffY = ox, oy
}

func setSmartArtAnchor(sh *workbook.Sheet, sa *workbook.SmartArtSpec) {
	ref, ox, oy := sh.PixelToAnchor(sa.X, sa.Y)
	sa.Anchor = &ref
	sa.OffX, sa.OffY = ox, oy
}

func setEmbeddedObjectAnchor(sh *workbook.Sheet, obj *workbook.EmbeddedObjectSpec) {
	ref, ox, oy := sh.PixelToAnchor(obj.X, obj.Y)
	obj.Anchor = &ref
	obj.OffX, obj.OffY = ox, oy
}

// --- Equations ---

// ListEquations returns all floating equations on sheetID.
func (a *App) ListEquations(sheetID string) ([]dto.EquationDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.EquationDTO, 0, len(sh.Equations))
	for _, eq := range sh.Equations {
		out = append(out, dto.EquationDTO{
			ID:       eq.ID,
			Latex:    eq.Latex,
			OMML:     eq.OMML,
			X:        eq.X,
			Y:        eq.Y,
			Width:    eq.Width,
			Height:   eq.Height,
			FontSize: eq.FontSize,
			Color:    eq.Color,
		})
	}
	return out, nil
}

// AddEquation inserts a new equation floating over sheetID (undoable).
func (a *App) AddEquation(sheetID string, req dto.EquationDTO) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("AddEquation", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	x, y := defaultXY(req.X, req.Y)
	w := req.Width
	if w <= 0 {
		w = defaultEquationWidth
	}
	h := req.Height
	if h <= 0 {
		h = defaultEquationHeight
	}
	fontSize := req.FontSize
	if fontSize <= 0 {
		fontSize = defaultEquationFontPx
	}
	a.nextID++
	spec := workbook.EquationSpec{
		ID:       fmt.Sprintf("eq-%d", a.nextID),
		Latex:    req.Latex,
		OMML:     req.OMML,
		X:        x,
		Y:        y,
		Width:    w,
		Height:   h,
		FontSize: fontSize,
		Color:    req.Color,
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Equation",
		Apply: func(sh *workbook.Sheet) error {
			setEquationAnchor(sh, &spec)
			sh.Equations = append(sh.Equations, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateEquation updates an existing equation's formula, style, or geometry (undoable).
func (a *App) UpdateEquation(sheetID string, req dto.EquationDTO) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("UpdateEquation", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Edit Equation",
		Apply: func(sh *workbook.Sheet) error {
			i := slices.IndexFunc(sh.Equations, func(e workbook.EquationSpec) bool { return e.ID == req.ID })
			if i < 0 {
				return fmt.Errorf("equation not found")
			}
			eq := sh.Equations[i]
			if req.Latex != eq.Latex && req.OMML == "" {
				eq.OMML = ""
			} else if req.OMML != "" {
				eq.OMML = req.OMML
			}
			eq.Latex = req.Latex
			if req.X > 0 {
				eq.X = req.X
			}
			if req.Y > 0 {
				eq.Y = req.Y
			}
			if req.Width > 0 {
				eq.Width = req.Width
			}
			if req.Height > 0 {
				eq.Height = req.Height
			}
			if req.FontSize > 0 {
				eq.FontSize = req.FontSize
			}
			if req.Color != "" {
				eq.Color = req.Color
			}
			setEquationAnchor(sh, &eq)
			sh.Equations[i] = eq
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// DeleteEquation removes an equation by ID (undoable).
func (a *App) DeleteEquation(sheetID, id string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("DeleteEquation", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete Equation",
		Apply: func(sh *workbook.Sheet) error {
			sh.Equations = slices.DeleteFunc(sh.Equations, func(e workbook.EquationSpec) bool { return e.ID == id })
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// --- SmartArt ---

func toSmartArtNodeDTOs(nodes []workbook.SmartArtNode) []dto.SmartArtNodeDTO {
	out := make([]dto.SmartArtNodeDTO, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, dto.SmartArtNodeDTO{
			ID:    n.ID,
			Text:  n.Text,
			Level: n.Level,
		})
	}
	return out
}

func fromSmartArtNodeDTOs(nodes []dto.SmartArtNodeDTO) []workbook.SmartArtNode {
	out := make([]workbook.SmartArtNode, 0, len(nodes))
	for i, n := range nodes {
		nid := strings.TrimSpace(n.ID)
		if nid == "" {
			nid = fmt.Sprintf("node-%d", i+1)
		}
		out = append(out, workbook.SmartArtNode{
			ID:    nid,
			Text:  n.Text,
			Level: max(0, n.Level),
		})
	}
	return out
}

func smartArtNodesEqual(a []workbook.SmartArtNode, b []dto.SmartArtNodeDTO) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Text != b[i].Text || a[i].Level != b[i].Level || (b[i].ID != "" && a[i].ID != b[i].ID) {
			return false
		}
	}
	return true
}

// ListSmartArts returns all SmartArt diagrams on sheetID.
func (a *App) ListSmartArts(sheetID string) ([]dto.SmartArtDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.SmartArtDTO, 0, len(sh.SmartArts))
	for _, sa := range sh.SmartArts {
		out = append(out, dto.SmartArtDTO{
			ID:           sa.ID,
			Layout:       sa.Layout,
			Category:     sa.Category,
			Palette:      sa.Palette,
			Nodes:        toSmartArtNodeDTOs(sa.Nodes),
			X:            sa.X,
			Y:            sa.Y,
			Width:        sa.Width,
			Height:       sa.Height,
			CachedShapes: append([]workbook.ShapeSpec(nil), sa.CachedShapes...),
			ReadOnly:     sa.ReadOnly,
		})
	}
	return out, nil
}

// AddSmartArt inserts a new SmartArt diagram on sheetID (undoable).
func (a *App) AddSmartArt(sheetID string, req dto.SmartArtDTO) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("AddSmartArt", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	x, y := defaultXY(req.X, req.Y)
	w := req.Width
	if w <= 0 {
		w = defaultSmartArtWidth
	}
	h := req.Height
	if h <= 0 {
		h = defaultSmartArtHeight
	}
	palette := strings.TrimSpace(req.Palette)
	if palette == "" {
		palette = "copper"
	}
	layout := strings.TrimSpace(req.Layout)
	if layout == "" {
		layout = "process"
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = "process"
	}
	nodes := fromSmartArtNodeDTOs(req.Nodes)
	if len(nodes) == 0 {
		nodes = []workbook.SmartArtNode{
			{ID: "node-1", Text: "Step 1", Level: 0},
			{ID: "node-2", Text: "Step 2", Level: 0},
			{ID: "node-3", Text: "Step 3", Level: 0},
		}
	}
	a.nextID++
	spec := workbook.SmartArtSpec{
		ID:           fmt.Sprintf("smartart-%d", a.nextID),
		Layout:       layout,
		Category:     category,
		Palette:      palette,
		Nodes:        nodes,
		X:            x,
		Y:            y,
		Width:        w,
		Height:       h,
		CachedShapes: append([]workbook.ShapeSpec(nil), req.CachedShapes...),
		ReadOnly:     req.ReadOnly,
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert SmartArt",
		Apply: func(sh *workbook.Sheet) error {
			setSmartArtAnchor(sh, &spec)
			sh.SmartArts = append(sh.SmartArts, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateSmartArt updates a SmartArt diagram (undoable). ReadOnly diagrams allow move/resize
// but reject edits to text, nodes, layout, category, or palette.
func (a *App) UpdateSmartArt(sheetID string, req dto.SmartArtDTO) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("UpdateSmartArt", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Edit SmartArt",
		Apply: func(sh *workbook.Sheet) error {
			i := slices.IndexFunc(sh.SmartArts, func(s workbook.SmartArtSpec) bool { return s.ID == req.ID })
			if i < 0 {
				return fmt.Errorf("smartart not found")
			}
			sa := sh.SmartArts[i]
			if sa.ReadOnly {
				if (req.Layout != "" && req.Layout != sa.Layout) ||
					(req.Category != "" && req.Category != sa.Category) ||
					(req.Palette != "" && req.Palette != sa.Palette) ||
					(req.Nodes != nil && !smartArtNodesEqual(sa.Nodes, req.Nodes)) {
					return fmt.Errorf("imported SmartArt is read-only and cannot edit text or layout")
				}
			} else {
				if req.Layout != "" {
					sa.Layout = req.Layout
				}
				if req.Category != "" {
					sa.Category = req.Category
				}
				if req.Palette != "" {
					sa.Palette = req.Palette
				}
				if req.Nodes != nil {
					sa.Nodes = fromSmartArtNodeDTOs(req.Nodes)
				}
				if req.CachedShapes != nil {
					sa.CachedShapes = append([]workbook.ShapeSpec(nil), req.CachedShapes...)
				}
			}
			if req.X > 0 {
				sa.X = req.X
			}
			if req.Y > 0 {
				sa.Y = req.Y
			}
			if req.Width > 0 {
				sa.Width = req.Width
			}
			if req.Height > 0 {
				sa.Height = req.Height
			}
			setSmartArtAnchor(sh, &sa)
			sh.SmartArts[i] = sa
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// DeleteSmartArt removes a SmartArt diagram by ID (undoable).
func (a *App) DeleteSmartArt(sheetID, id string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("DeleteSmartArt", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete SmartArt",
		Apply: func(sh *workbook.Sheet) error {
			sh.SmartArts = slices.DeleteFunc(sh.SmartArts, func(s workbook.SmartArtSpec) bool { return s.ID == id })
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// --- Embedded Objects ---

func readBoundedFile(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("cannot embed a directory")
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("embedded file exceeds %d MiB limit", maxBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("embedded file exceeds %d MiB limit", maxBytes>>20)
	}
	return data, nil
}

func detectEmbeddedMime(filePath string, data []byte) string {
	if ext := strings.ToLower(filepath.Ext(filePath)); ext != "" {
		if m := mime.TypeByExtension(ext); m != "" {
			if base, _, ok := strings.Cut(m, ";"); ok {
				return strings.TrimSpace(base)
			}
			return m
		}
	}
	if m := http.DetectContentType(data); m != "" {
		if base, _, ok := strings.Cut(m, ";"); ok {
			return strings.TrimSpace(base)
		}
		return m
	}
	return "application/octet-stream"
}

func sanitizeOLEID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "object"
	}
	return b.String()
}

func openFileWithOS(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "linux":
		return exec.Command("xdg-open", path).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	default:
		return fmt.Errorf("opening embedded files is not supported on %s", runtime.GOOS)
	}
}

// ListEmbeddedObjects returns metadata for all embedded objects on sheetID.
func (a *App) ListEmbeddedObjects(sheetID string) ([]dto.EmbeddedObjectDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.EmbeddedObjectDTO, 0, len(sh.EmbeddedObjects))
	for _, obj := range sh.EmbeddedObjects {
		out = append(out, dto.EmbeddedObjectDTO{
			ID:        obj.ID,
			FileName:  obj.FileName,
			MimeType:  obj.MimeType,
			Label:     obj.Label,
			SizeBytes: int64(len(obj.Data)),
			X:         obj.X,
			Y:         obj.Y,
			Width:     obj.Width,
			Height:    obj.Height,
		})
	}
	return out, nil
}

// InsertEmbeddedObjectFile embeds the file at filePath onto sheetID (undoable, max 25 MiB).
func (a *App) InsertEmbeddedObjectFile(sheetID, filePath, label string, x, y float64) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("InsertEmbeddedObjectFile", &err)
	cleanPath := filepath.Clean(strings.TrimSpace(filePath))
	if cleanPath == "" || cleanPath == "." {
		return dto.MutationResponse{}, fmt.Errorf("file path is required")
	}

	a.mu.RLock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		a.mu.RUnlock()
		return dto.MutationResponse{}, err
	}
	a.mu.RUnlock()

	data, err := readBoundedFile(cleanPath, maxEmbeddedObjectBytes)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	fileName := filepath.Base(cleanPath)
	lbl := strings.TrimSpace(label)
	if lbl == "" {
		lbl = fileName
	}
	mimeType := detectEmbeddedMime(cleanPath, data)
	px, py := defaultXY(x, y)

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	a.nextID++
	spec := workbook.EmbeddedObjectSpec{
		ID:       fmt.Sprintf("ole-%d", a.nextID),
		FileName: fileName,
		MimeType: mimeType,
		Label:    lbl,
		Data:     data,
		X:        px,
		Y:        py,
		Width:    defaultEmbeddedWidth,
		Height:   defaultEmbeddedHeight,
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Insert Embedded Object",
		Apply: func(sh *workbook.Sheet) error {
			setEmbeddedObjectAnchor(sh, &spec)
			sh.EmbeddedObjects = append(sh.EmbeddedObjects, spec)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// InsertEmbeddedObjectDialog prompts the user for a file and embeds it on sheetID (undoable).
func (a *App) InsertEmbeddedObjectDialog(sheetID string, x, y float64) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("InsertEmbeddedObjectDialog", &err)
	a.mu.RLock()
	ctx := a.ctx
	editErr := a.checkSheetEditableLocked(sheetID)
	a.mu.RUnlock()
	if editErr != nil {
		return dto.MutationResponse{}, editErr
	}
	if ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	selected, err := wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Insert Embedded Object",
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if selected == "" {
		resp := a.GetWorkbookMetaAsMutation()
		resp.Cancelled = true
		return resp, nil
	}
	return a.InsertEmbeddedObjectFile(sheetID, selected, "", x, y)
}

// OpenEmbeddedObject writes the embedded object's bytes to a secure temp path and launches the OS opener.
func (a *App) OpenEmbeddedObject(sheetID, id string) (tempPath string, err error) {
	defer a.recoverBinding("OpenEmbeddedObject", &err)
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return "", err
	}
	i := slices.IndexFunc(sh.EmbeddedObjects, func(o workbook.EmbeddedObjectSpec) bool { return o.ID == id })
	if i < 0 {
		a.mu.RUnlock()
		return "", fmt.Errorf("embedded object not found")
	}
	obj := sh.EmbeddedObjects[i]
	dataCopy := append([]byte(nil), obj.Data...)
	fileName := filepath.Base(obj.FileName)
	a.mu.RUnlock()

	if fileName == "" || fileName == "." || fileName == string(filepath.Separator) {
		fileName = "embedded.bin"
	}
	dir := filepath.Join(os.TempDir(), "opengrid-ole", sanitizeOLEID(id))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tempPath = filepath.Join(dir, fileName)
	if err := os.WriteFile(tempPath, dataCopy, 0o600); err != nil {
		return "", err
	}
	oleTempPaths.Store(oleTempKey(sheetID, id), tempPath)
	if err := openEmbeddedFileFunc(tempPath); err != nil {
		return "", err
	}
	return tempPath, nil
}

// SyncEmbeddedObject re-reads a previously opened embedded object's temp file and commits
// the updated payload into the sheet via an undoable command.
func (a *App) SyncEmbeddedObject(sheetID, id string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("SyncEmbeddedObject", &err)
	rawPath, ok := oleTempPaths.Load(oleTempKey(sheetID, id))
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("embedded object %q has not been opened", id)
	}
	tempPath, ok := rawPath.(string)
	if !ok || tempPath == "" {
		return dto.MutationResponse{}, fmt.Errorf("embedded object %q has no temp file", id)
	}
	data, err := readBoundedFile(tempPath, maxEmbeddedObjectBytes)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Sync Embedded Object",
		Apply: func(sh *workbook.Sheet) error {
			i := slices.IndexFunc(sh.EmbeddedObjects, func(o workbook.EmbeddedObjectSpec) bool { return o.ID == id })
			if i < 0 {
				return fmt.Errorf("embedded object not found")
			}
			sh.EmbeddedObjects[i].Data = data
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// MoveEmbeddedObject updates an embedded object's position and size (undoable).
func (a *App) MoveEmbeddedObject(sheetID, id string, x, y, w, h float64) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("MoveEmbeddedObject", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Move Embedded Object",
		Apply: func(sh *workbook.Sheet) error {
			i := slices.IndexFunc(sh.EmbeddedObjects, func(o workbook.EmbeddedObjectSpec) bool { return o.ID == id })
			if i < 0 {
				return fmt.Errorf("embedded object not found")
			}
			obj := sh.EmbeddedObjects[i]
			obj.X = max(0, x)
			obj.Y = max(0, y)
			if w > 0 {
				obj.Width = w
			}
			if h > 0 {
				obj.Height = h
			}
			setEmbeddedObjectAnchor(sh, &obj)
			sh.EmbeddedObjects[i] = obj
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// DeleteEmbeddedObject removes an embedded object by ID (undoable).
func (a *App) DeleteEmbeddedObject(sheetID, id string) (resp dto.MutationResponse, err error) {
	defer a.recoverBinding("DeleteEmbeddedObject", &err)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete Embedded Object",
		Apply: func(sh *workbook.Sheet) error {
			sh.EmbeddedObjects = slices.DeleteFunc(sh.EmbeddedObjects, func(o workbook.EmbeddedObjectSpec) bool { return o.ID == id })
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	oleTempPaths.Delete(oleTempKey(sheetID, id))
	return a.mutationRespLocked(sheetID, true), nil
}
