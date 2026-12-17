package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"opengrid/internal/app/dto"
	"opengrid/internal/app/versions"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/odsio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/workbook"
)

// maxVersionDiffs caps the comparison list.
const maxVersionDiffs = 2000

func (a *App) versionStore() (versions.Store, error) {
	dir, err := a.env.ConfigDir()
	if err != nil {
		return versions.Store{}, err
	}
	return versions.Store{Root: filepath.Join(dir, "versions"), Keep: a.settings.KeepVersions}, nil
}

// addVersionLocked stores a copy of the file just saved at path (when history is on).
func (a *App) addVersionLocked(path string) {
	if a.settings.KeepVersions == 0 {
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx", ".xlsm", ".ods":
	default:
		return
	}
	st, err := a.versionStore()
	if err == nil {
		err = st.Add(path, time.Now())
	}
	if err != nil {
		a.logger.Warn("versions: add", "err", err)
	}
}

// ListVersions returns saved versions of the open file, newest first.
func (a *App) ListVersions() ([]dto.VersionDTO, error) {
	a.mu.RLock()
	path := a.wb.FilePath
	a.mu.RUnlock()
	out := make([]dto.VersionDTO, 0)
	if path == "" {
		return out, nil
	}
	st, err := a.versionStore()
	if err != nil {
		return out, err
	}
	list, err := st.List(path)
	if err != nil {
		return out, err
	}
	for _, v := range list {
		out = append(out, dto.VersionDTO{ID: v.ID, SavedAt: v.SavedAt.Format(time.RFC3339), Size: v.Size})
	}
	return out, nil
}

func (a *App) readVersion(id string) (*workbook.Workbook, string, error) {
	a.mu.RLock()
	path := a.wb.FilePath
	a.mu.RUnlock()
	if path == "" {
		return nil, "", fmt.Errorf("workbook has not been saved yet: no versions")
	}
	st, err := a.versionStore()
	if err != nil {
		return nil, "", err
	}
	file, err := st.PathOf(path, id)
	if err != nil {
		return nil, "", err
	}
	var wb *workbook.Workbook
	if strings.EqualFold(filepath.Ext(file), ".ods") {
		wb, err = odsio.ReadFile(file)
	} else {
		wb, err = xlsxio.ReadFile(file)
	}
	if err != nil {
		return nil, "", fmt.Errorf("failed to read version: %w", err)
	}
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	eng.RecalcAll(wb)
	return wb, path, nil
}

// RestoreVersion opens version id in place of the current workbook. The file on disk is not
// touched until the user saves; the current state is already in the history (it was saved).
func (a *App) RestoreVersion(id string) (dto.MutationResponse, error) {
	wb, path, err := a.readVersion(id)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	eng, ok := wb.Recalc.(*dag.Engine)
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("version restore: missing calculation engine")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	wb.FilePath = path
	a.wb = wb
	a.engine = eng
	a.history.Reset()
	a.onWorkbookLoadedLocked()
	a.history.MarkUnsaved()
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

// CompareWithVersion lists cells whose shown value differs between version id and the open workbook.
func (a *App) CompareWithVersion(id string) ([]dto.VersionDiffDTO, error) {
	old, _, err := a.readVersion(id)
	if err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]dto.VersionDiffDTO, 0)
	oldByName := map[string]*workbook.Sheet{}
	for _, sh := range old.Sheets {
		oldByName[strings.ToLower(sh.Name)] = sh
	}
	for _, cur := range a.wb.Sheets {
		prev, ok := oldByName[strings.ToLower(cur.Name)]
		if !ok {
			out = append(out, dto.VersionDiffDTO{Sheet: cur.Name, Addr: "—", New: "new sheet"})
			continue
		}
		delete(oldByName, strings.ToLower(cur.Name))
		diffs := analysis.DiffSheets(prev, cur)
		sort.Slice(diffs, func(i, j int) bool {
			if diffs[i].Ref.Row != diffs[j].Ref.Row {
				return diffs[i].Ref.Row < diffs[j].Ref.Row
			}
			return diffs[i].Ref.Col < diffs[j].Ref.Col
		})
		for _, d := range diffs {
			if len(out) >= maxVersionDiffs {
				return out, nil
			}
			out = append(out, dto.VersionDiffDTO{Sheet: cur.Name, Addr: d.Addr, Old: d.OldValue, New: d.NewValue})
		}
	}
	for _, sh := range old.Sheets {
		if _, gone := oldByName[strings.ToLower(sh.Name)]; gone {
			out = append(out, dto.VersionDiffDTO{Sheet: sh.Name, Addr: "—", Old: "sheet deleted"})
		}
	}
	return out, nil
}
