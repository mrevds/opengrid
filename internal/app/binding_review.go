package app

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const userDictFileName = "user_dict.txt"

// checkWorkbookStructureLocked returns an error if the workbook structure is protected.
func (a *App) checkWorkbookStructureLocked() error {
	if a.wb.ProtectStructure {
		return fmt.Errorf("структура книги защищена — снимите защиту книги на вкладке «Рецензирование»")
	}
	return nil
}

// SetWorkbookProtected enables or disables workbook structure protection (undoable, persisted in .xlsx).
func (a *App) SetWorkbookProtected(protected bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.history.Execute(a.wb, &command.SetWorkbookProtectedCommand{Protected: protected}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
}

// GetWorkbookStats computes cell, formula, table, pivot, chart, image, shape, comment, and merge counts
// for both sheetID and the entire workbook (Review → Workbook Statistics).
func (a *App) GetWorkbookStats(sheetID string) (dto.WorkbookStatsDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	curSh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.WorkbookStatsDTO{}, err
	}

	countSheet := func(sh *workbook.Sheet) dto.SheetStatsDTO {
		st := dto.SheetStatsDTO{
			Name:     sh.Name,
			Tables:   len(sh.Tables),
			Charts:   len(sh.Charts),
			Images:   len(sh.Images),
			Shapes:   len(sh.Shapes),
			Comments: len(sh.Comments),
			Merges:   len(sh.Merges),
		}
		if sh.Pivot != nil {
			st.Pivots = 1
		}
		sh.Grid.ForEach(func(_ coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID != 0 {
				st.FormulaCells++
				st.DataCells++
			} else if rec.Kind != value.KindEmpty {
				st.DataCells++
			}
			return true
		})
		return st
	}

	curStats := countSheet(curSh)
	wbStats := dto.SheetStatsDTO{Sheets: len(a.wb.Sheets)}
	for _, sh := range a.wb.Sheets {
		s := countSheet(sh)
		wbStats.DataCells += s.DataCells
		wbStats.FormulaCells += s.FormulaCells
		wbStats.Tables += s.Tables
		wbStats.Pivots += s.Pivots
		wbStats.Charts += s.Charts
		wbStats.Images += s.Images
		wbStats.Shapes += s.Shapes
		wbStats.Comments += s.Comments
		wbStats.Merges += s.Merges
	}

	return dto.WorkbookStatsDTO{
		CurrentSheet: curStats,
		Workbook:     wbStats,
	}, nil
}

// ListComments returns all comments on sheetID sorted in reading order (row, then column)
// for Review → Previous / Next Comment navigation.
func (a *App) ListComments(sheetID string) ([]dto.CommentItemDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.CommentItemDTO, 0, len(sh.Comments))
	for ref, text := range sh.Comments {
		if strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, dto.CommentItemDTO{
			Row:  ref.Row,
			Col:  ref.Col,
			Addr: ref.String(),
			Text: text,
		})
	}
	slices.SortFunc(out, func(x, y dto.CommentItemDTO) int {
		return cmp.Or(cmp.Compare(x.Row, y.Row), cmp.Compare(x.Col, y.Col))
	})
	return out, nil
}

// DeleteAllComments removes every comment on sheetID in a single Undo step (Review → Delete All Comments).
func (a *App) DeleteAllComments(sheetID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if len(sh.Comments) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	var cmds []command.Command
	refs := make([]coord.CellRef, 0, len(sh.Comments))
	for ref := range sh.Comments {
		refs = append(refs, ref)
	}
	slices.SortFunc(refs, func(x, y coord.CellRef) int {
		return cmp.Or(cmp.Compare(x.Row, y.Row), cmp.Compare(x.Col, y.Col))
	})
	for _, ref := range refs {
		cmds = append(cmds, &command.SetCommentCommand{SheetID: sheetID, Ref: ref, Text: ""})
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Удалить все примечания",
		Commands: cmds,
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// CheckSheetSpelling scans text cells on sheetID for unrecognized Russian/English words (Review → Spelling, F7).
func (a *App) CheckSheetSpelling(sheetID string) ([]dto.SpellIssueDTO, error) {
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return nil, err
	}
	type textCell struct {
		ref  coord.CellRef
		text string
	}
	var cells []textCell
	sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
		if rec.FormulaID != 0 {
			return true
		}
		v := sh.Grid.RecordToValue(rec)
		if v.Kind == value.KindString && strings.TrimSpace(v.Str) != "" {
			cells = append(cells, textCell{ref: ref, text: v.Str})
		}
		return true
	})
	a.mu.RUnlock()

	slices.SortFunc(cells, func(x, y textCell) int {
		return cmp.Or(cmp.Compare(x.ref.Row, y.ref.Row), cmp.Compare(x.ref.Col, y.ref.Col))
	})

	sc := analysis.DefaultSpellChecker()
	userWords := a.loadUserDictSet()
	issues := []dto.SpellIssueDTO{}
	for _, tc := range cells {
		for _, f := range sc.CheckText(tc.text, userWords) {
			sugs := f.Suggestions
			if sugs == nil {
				sugs = []string{}
			}
			issues = append(issues, dto.SpellIssueDTO{
				SheetID:     sheetID,
				Row:         tc.ref.Row,
				Col:         tc.ref.Col,
				Addr:        tc.ref.String(),
				Word:        f.Word,
				CellText:    tc.text,
				Suggestions: sugs,
			})
			if len(issues) >= 500 {
				return issues, nil
			}
		}
	}
	return issues, nil
}

// ReplaceSpellWord replaces wrongWord with replacement in cell (row, col) as one Undo step.
func (a *App) ReplaceSpellWord(sheetID string, row, col int32, wrongWord, replacement string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ref := coord.CellRef{Row: row, Col: col}
	if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{Start: ref, End: ref}); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	v := sh.ValueAt(ref)
	if v.Kind != value.KindString {
		return dto.MutationResponse{}, fmt.Errorf("ячейка %s не содержит текст", ref.String())
	}
	updated := analysis.ReplaceWordInText(v.Str, wrongWord, replacement)
	if _, err := a.history.Execute(a.wb, &command.SetCellInputCommand{
		SheetID: sheetID,
		Ref:     ref,
		Raw:     literalRaw(updated),
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// AddUserDictionaryWord saves word to the user's persistent spellcheck dictionary.
func (a *App) AddUserDictionaryWord(word string) error {
	clean := strings.TrimSpace(word)
	if clean == "" {
		return nil
	}
	dir, err := a.env.ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dictPath := filepath.Join(dir, userDictFileName)
	existing := a.loadUserDictSet()
	norm := strings.ReplaceAll(strings.ToLower(clean), "ё", "е")
	if _, ok := existing[norm]; ok {
		return nil
	}
	f, err := os.OpenFile(dictPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = fmt.Fprintln(f, norm)
	return err
}

func (a *App) loadUserDictSet() map[string]struct{} {
	out := make(map[string]struct{})
	if a.env == nil {
		return out
	}
	dir, err := a.env.ConfigDir()
	if err != nil {
		return out
	}
	data, err := os.ReadFile(filepath.Join(dir, userDictFileName))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		w := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(line)), "ё", "е")
		if w != "" {
			out[w] = struct{}{}
		}
	}
	return out
}
