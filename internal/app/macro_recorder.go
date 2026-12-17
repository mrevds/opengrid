package app

import (
	"fmt"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

// StartMacroRecording clears any previously recorded steps and begins recording user edits as a Starlark script.
func (a *App) StartMacroRecording() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.macroSteps = nil
	a.macroRecording = true
	return nil
}

// StopMacroRecording ends recording and returns the recorded Starlark macro script.
func (a *App) StopMacroRecording() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.macroRecording = false
	return a.buildRecordedMacroLocked()
}

// IsMacroRecording reports whether macro recording is currently active.
func (a *App) IsMacroRecording() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.macroRecording
}

// GetRecordedMacro returns the current recorded Starlark macro script.
func (a *App) GetRecordedMacro() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.buildRecordedMacroLocked()
}

func (a *App) buildRecordedMacroLocked() string {
	var b strings.Builder
	b.WriteString("# Recorded OpenGrid macro\n")
	for _, step := range a.macroSteps {
		b.WriteString(step)
		b.WriteByte('\n')
	}
	return b.String()
}

func (a *App) recordCellInputLocked(row, col int32, raw string) {
	if !a.macroRecording {
		return
	}
	ref := coord.CellRef{Row: row, Col: col}.String()
	a.macroSteps = append(a.macroSteps, fmt.Sprintf("sheet.set(%q, %q)", ref, raw))
}

func (a *App) recordClearRangeLocked(r1, c1, r2, c2 int32) {
	if !a.macroRecording {
		return
	}
	rg := coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: c1},
		End:   coord.CellRef{Row: r2, Col: c2},
	}.Normalize()
	a.macroSteps = append(a.macroSteps, fmt.Sprintf("sheet.clear(%q)", rg.String()))
}

func (a *App) recordStylePatchLocked(r1, c1, r2, c2 int32, p dto.StylePatch) {
	if !a.macroRecording {
		return
	}
	var kwargs []string
	if p.Bold != nil {
		kwargs = append(kwargs, "bold="+starlarkBool(*p.Bold))
	}
	if p.Italic != nil {
		kwargs = append(kwargs, "italic="+starlarkBool(*p.Italic))
	}
	if p.FillColor != nil {
		kwargs = append(kwargs, fmt.Sprintf("fill=%q", *p.FillColor))
	}
	if p.FontColor != nil {
		kwargs = append(kwargs, fmt.Sprintf("color=%q", *p.FontColor))
	}
	if p.NumFmt != nil {
		kwargs = append(kwargs, fmt.Sprintf("num_fmt=%q", *p.NumFmt))
	}
	if len(kwargs) == 0 {
		return
	}
	rg := coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: c1},
		End:   coord.CellRef{Row: r2, Col: c2},
	}.Normalize()
	a.macroSteps = append(a.macroSteps, fmt.Sprintf("sheet.set_style(%q, %s)", rg.String(), strings.Join(kwargs, ", ")))
}

func (a *App) recordAddSheetLocked(name string) {
	if !a.macroRecording {
		return
	}
	a.macroSteps = append(a.macroSteps, fmt.Sprintf("workbook.add_sheet(%q)", name))
}

func starlarkBool(v bool) string {
	if v {
		return "True"
	}
	return "False"
}
