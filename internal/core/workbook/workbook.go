package workbook

import (
	"fmt"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
)

// FormulaBackup records a cell's previous raw formula text before structural rewriting.
type FormulaBackup struct {
	SheetID    string
	Ref        coord.CellRef
	OldFormula string
}

// RecalcHook is an optional formula recalculation callback attached by higher layers (Phase 3 DAG).
type RecalcHook interface {
	OnCellChanged(wb *Workbook, sheetID string, ref coord.CellRef) []coord.CellRef
	OnStructuralEdit(wb *Workbook, targetSheetName string, isCol bool, atIndex, delta int32) []FormulaBackup
	RecalcAll(wb *Workbook)
}

// WatchEntry records a cell tracked in the Watch Window.
type WatchEntry struct {
	ID      string `json:"id"`
	SheetID string `json:"sheetId"`
	Row     int32  `json:"row"`
	Col     int32  `json:"col"`
}

// PreservedRel records an OOXML relationship from xl/_rels/workbook.xml.rels that OpenGrid
// preserves verbatim on save (e.g. vbaProject.bin, externalLinks, customXml).
type PreservedRel struct {
	Type   string
	Target string
}

// Workbook is the root in-memory spreadsheet document.
type Workbook struct {
	FilePath string
	// Creator is the document author read from the file (docProps/core.xml); kept on save.
	Creator string
	// Author is the current user (from settings) written as the last editor and comment author.
	Author string
	// LastModifiedBy is the last editor read from the file.
	LastModifiedBy string
	// DefaultFont is the workbook's "Normal" font (Family/Size only) used by cells without their own font.
	DefaultFont      style.Font
	Theme            Theme // Workbook theme colors & fonts (xl/theme/theme1.xml)
	ProtectStructure bool  // Locks workbook structure (cannot add/delete/rename/move sheets)
	IsMacroEnabled   bool  // True when loaded from .xlsm or containing xl/vbaProject.bin
	// Pass-through OOXML archive parts (VBA macros, customXml, externalLinks, ActiveX/controls)
	// preserved byte-for-byte on save without executing macros.
	PreservedParts        map[string][]byte
	PreservedContentTypes map[string]string
	PreservedWorkbookRels []PreservedRel
	ActiveSheetID         string
	Sheets                []*Sheet
	Styles                *style.Table
	CellStyles            []NamedCellStyle   // custom & imported named cell styles
	Queries               []PowerQuery       // repeatable step-based Power Query pipelines
	DBConnections         []DBConnectionSpec // saved external database query connections (passwordless)
	NameCase              map[string]string  // uppercase name -> name as typed (display/export spelling)
	Names                 map[string]string  // uppercase name -> expression/reference (e.g. "Sheet1!$A$1:$A$10" or "0.2")
	Watches               []WatchEntry       // cells tracked in the Watch Window
	Recalc                RecalcHook
	nextSheetSeq          int
}

// New creates a new Workbook with one default worksheet ("Sheet1").
func New() *Workbook {
	wb := &Workbook{
		Styles:       style.NewTable(),
		Names:        make(map[string]string),
		nextSheetSeq: 1,
	}
	first := NewSheet("sheet-1", "Sheet1")
	wb.Sheets = []*Sheet{first}
	wb.ActiveSheetID = first.ID
	return wb
}

// ValidateDefinedName enforces Excel naming rules for Named Ranges:
// must start with a letter, '_' or '\', contain only letters/digits/'_'/'.',
// cannot be TRUE/FALSE/R/C, and cannot collide with an A1 or R1C1 cell address.
func ValidateDefinedName(name string) error {
	clean := strings.TrimSpace(name)
	if clean == "" || len(clean) > 255 {
		return fmt.Errorf("workbook: invalid defined name %q", name)
	}
	runes := []rune(clean)
	first := runes[0]
	if !isNameLetter(first) && first != '_' && first != '\\' {
		return fmt.Errorf("workbook: defined name %q must start with a letter or underscore", name)
	}
	for _, r := range runes[1:] {
		if !isNameLetter(r) && (r < '0' || r > '9') && r != '_' && r != '.' && r != '\\' {
			return fmt.Errorf("workbook: invalid character %q in defined name %q", r, name)
		}
	}
	u := strings.ToUpper(clean)
	if u == "TRUE" || u == "FALSE" || u == "R" || u == "C" {
		return fmt.Errorf("workbook: %q is a reserved name", name)
	}
	if _, err := coord.ParseA1(clean); err == nil {
		return fmt.Errorf("workbook: defined name %q cannot be a cell reference", name)
	}
	// Reject R1C1-style names like R1C1, R12C3.
	if len(u) >= 2 && u[0] == 'R' {
		rest := u[1:]
		if cIdx := strings.IndexByte(rest, 'C'); cIdx >= 0 {
			rPart, cPart := rest[:cIdx], rest[cIdx+1:]
			if isAllDigits(rPart) && isAllDigits(cPart) {
				return fmt.Errorf("workbook: defined name %q cannot be an R1C1 reference", name)
			}
		}
	}
	return nil
}

func isNameLetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r >= 0x80
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// DefineName registers or updates a workbook-level named range or constant.
func (wb *Workbook) DefineName(name, refersTo string) error {
	clean := strings.TrimSpace(name)
	if err := ValidateDefinedName(clean); err != nil {
		return err
	}
	if wb.Names == nil {
		wb.Names = make(map[string]string)
	}
	wb.Names[strings.ToUpper(clean)] = strings.TrimSpace(refersTo)
	if wb.NameCase == nil {
		wb.NameCase = make(map[string]string)
	}
	wb.NameCase[strings.ToUpper(clean)] = clean
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
	return nil
}

// DeleteName removes a defined name.
func (wb *Workbook) DeleteName(name string) {
	if wb.Names == nil {
		return
	}
	delete(wb.Names, strings.ToUpper(strings.TrimSpace(name)))
	delete(wb.NameCase, strings.ToUpper(strings.TrimSpace(name)))
	if wb.Recalc != nil {
		wb.Recalc.RecalcAll(wb)
	}
}

// DisplayName returns the spelling a defined name was typed with (falls back to the stored key).
func (wb *Workbook) DisplayName(key string) string {
	if d, ok := wb.NameCase[key]; ok {
		return d
	}
	return key
}

// ResolveName looks up a defined name (case-insensitive).
func (wb *Workbook) ResolveName(name string) (string, bool) {
	if wb.Names == nil {
		return "", false
	}
	v, ok := wb.Names[strings.ToUpper(strings.TrimSpace(name))]
	return v, ok
}

// SheetByID finds a worksheet by its stable ID.
func (wb *Workbook) SheetByID(id string) (*Sheet, error) {
	for _, s := range wb.Sheets {
		if s.ID == id {
			return s, nil
		}
	}
	return nil, fmt.Errorf("%w: id=%q", ErrSheetNotFound, id)
}

// SheetByName finds a worksheet by name (case-insensitive, matching Excel).
func (wb *Workbook) SheetByName(name string) (*Sheet, error) {
	for _, s := range wb.Sheets {
		if strings.EqualFold(s.Name, name) {
			return s, nil
		}
	}
	return nil, fmt.Errorf("%w: name=%q", ErrSheetNotFound, name)
}

// ActiveSheet returns the currently active worksheet.
func (wb *Workbook) ActiveSheet() *Sheet {
	if s, err := wb.SheetByID(wb.ActiveSheetID); err == nil {
		return s
	}
	if len(wb.Sheets) > 0 {
		wb.ActiveSheetID = wb.Sheets[0].ID
		return wb.Sheets[0]
	}
	return nil
}

// NextDefaultSheetName returns the next unused "SheetN" name.
func (wb *Workbook) NextDefaultSheetName() string {
	for i := len(wb.Sheets) + 1; ; i++ {
		candidate := "Sheet" + strconv.Itoa(i)
		if _, err := wb.SheetByName(candidate); err != nil {
			return candidate
		}
	}
}

// AddSheet creates and appends a new worksheet. If name is empty, generates a unique default name.
func (wb *Workbook) AddSheet(name string) (*Sheet, error) {
	if name == "" {
		name = wb.NextDefaultSheetName()
	}
	if err := ValidateSheetName(name); err != nil {
		return nil, err
	}
	if _, err := wb.SheetByName(name); err == nil {
		return nil, fmt.Errorf("%w: %q", ErrDuplicateSheetName, name)
	}
	wb.nextSheetSeq++
	id := "sheet-" + strconv.Itoa(wb.nextSheetSeq)
	sh := NewSheet(id, name)
	wb.Sheets = append(wb.Sheets, sh)
	return sh, nil
}

// InsertExistingSheet re-inserts a previously deleted sheet at index idx (used by Undo).
func (wb *Workbook) InsertExistingSheet(sh *Sheet, idx int) {
	if idx < 0 {
		idx = 0
	}
	if idx > len(wb.Sheets) {
		idx = len(wb.Sheets)
	}
	wb.Sheets = append(wb.Sheets, nil)
	copy(wb.Sheets[idx+1:], wb.Sheets[idx:])
	wb.Sheets[idx] = sh
}

// DeleteSheet removes the worksheet identified by id and returns it along with its former index.
func (wb *Workbook) DeleteSheet(id string) (*Sheet, int, error) {
	if len(wb.Sheets) <= 1 {
		return nil, -1, ErrCannotDeleteLastSheet
	}
	idx := -1
	for i, s := range wb.Sheets {
		if s.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, -1, fmt.Errorf("%w: id=%q", ErrSheetNotFound, id)
	}
	removed := wb.Sheets[idx]
	wb.Sheets = append(wb.Sheets[:idx], wb.Sheets[idx+1:]...)
	if wb.ActiveSheetID == id {
		nextIdx := idx
		if nextIdx >= len(wb.Sheets) {
			nextIdx = len(wb.Sheets) - 1
		}
		wb.ActiveSheetID = wb.Sheets[nextIdx].ID
	}
	return removed, idx, nil
}

// RenameSheet changes the display name of the worksheet identified by id.
func (wb *Workbook) RenameSheet(id, newName string) (string, error) {
	if err := ValidateSheetName(newName); err != nil {
		return "", err
	}
	sh, err := wb.SheetByID(id)
	if err != nil {
		return "", err
	}
	for _, other := range wb.Sheets {
		if other.ID != id && strings.EqualFold(other.Name, newName) {
			return "", fmt.Errorf("%w: %q", ErrDuplicateSheetName, newName)
		}
	}
	oldName := sh.Name
	sh.Name = newName
	sh.Touch()
	return oldName, nil
}
