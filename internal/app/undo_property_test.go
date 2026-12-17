package app

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

// snapshot renders everything a user can see or change in the workbook as text.
func snapshot(a *App) string {
	var b strings.Builder
	for _, sh := range a.wb.Sheets {
		fmt.Fprintf(&b, "sheet %q hidden=%v tab=%q\n", sh.Name, sh.Hidden, sh.TabColor)
		bounds, ok := sh.Grid.UsedBounds()
		if ok {
			for r := bounds.Start.Row; r <= bounds.End.Row; r++ {
				for c := bounds.Start.Col; c <= bounds.End.Col; c++ {
					ref := coord.CellRef{Row: r, Col: c}
					raw := sh.RawInputAt(ref)
					st := sh.Grid.GetRecord(ref).StyleID
					if raw == "" && st == 0 {
						continue
					}
					stl := a.wb.Styles.Get(st)
					fmt.Fprintf(&b, " %s raw=%q val=%q bold=%v fill=%q fmt=%q\n", ref, raw, sh.ValueAt(ref).DisplayString(), stl.Font.Bold, stl.FillColor, stl.NumFmt)
				}
			}
		}
		cols := make([]int, 0)
		for c, p := range sh.ColMeta {
			if p.Width != 0 || p.Hidden {
				cols = append(cols, int(c))
			}
		}
		sort.Ints(cols)
		for _, c := range cols {
			fmt.Fprintf(&b, " col %d %+v\n", c, sh.ColMeta[int32(c)])
		}
		rows := make([]int, 0)
		for r, p := range sh.RowMeta {
			if p.Height != 0 || p.Hidden {
				rows = append(rows, int(r))
			}
		}
		sort.Ints(rows)
		for _, r := range rows {
			fmt.Fprintf(&b, " row %d %+v\n", r, sh.RowMeta[int32(r)])
		}
		for _, m := range sh.Merges {
			fmt.Fprintf(&b, " merge %v\n", m)
		}
	}
	names := make([]string, 0)
	for k, v := range a.wb.Names {
		names = append(names, k+"="+v)
	}
	sort.Strings(names)
	fmt.Fprintf(&b, "names %v active=%s\n", names, a.wb.ActiveSheetID)
	return b.String()
}

// Every undoable operation must be exactly reversible, and redo must reproduce the result.
func TestUndoRedoRandomOperations(t *testing.T) {
	for seed := int64(1); seed <= 150; seed++ {
		rng := rand.New(rand.NewSource(seed))
		a := newTestApp(t)
		sid := a.wb.ActiveSheetID
		fill(t, a, sid, [][]string{{"n", "v", "w"}, {"a", "3", "=B2*2"}, {"b", "1", "=B3*2"}, {"c", "2", "=SUM(B2:B4)"}, {"d", "9", ""}})
		start := snapshot(a)
		bold := true
		fill := "#ff0000"
		var steps []string
		states := []string{start}
		for i := 0; i < 12; i++ {
			r, c := int32(rng.Intn(6)), int32(rng.Intn(4))
			var err error
			var name string
			switch rng.Intn(14) {
			case 0:
				name = "set"
				_, err = a.SetCellInput(sid, r, c, fmt.Sprint(rng.Intn(100)))
			case 1:
				name = "formula"
				_, err = a.SetCellInput(sid, r, c, fmt.Sprintf("=%s+1", coord.CellRef{Row: int32(rng.Intn(5)), Col: int32(rng.Intn(3))}))
			case 2:
				name = "style"
				_, err = a.ApplyStylePatch(sid, r, c, r+1, c+1, dto.StylePatch{Bold: &bold, FillColor: &fill})
			case 3:
				name = "insertRows"
				_, err = a.InsertRows(sid, r, 1+int32(rng.Intn(2)))
			case 4:
				name = "deleteRows"
				_, err = a.DeleteRows(sid, r, 1)
			case 5:
				name = "insertCols"
				_, err = a.InsertCols(sid, c, 1)
			case 6:
				name = "deleteCols"
				_, err = a.DeleteCols(sid, c, 1)
			case 7:
				name = "sort"
				_, err = a.SortRange(sid, 1, 0, 4, 2, int32(rng.Intn(3)), rng.Intn(2) == 0, false)
			case 8:
				name = "clear"
				_, err = a.ClearRange(sid, r, c, r+1, c+1, rng.Intn(2) == 0)
			case 9:
				name = "resizeCol"
				_, err = a.ResizeCol(sid, c, float64(60+rng.Intn(100)))
			case 10:
				name = "merge"
				_, err = a.MergeCells(sid, r, c, r+1, c+1, "merge")
			case 11:
				name = "autofill"
				_, err = a.AutoFill(sid, 1, 1, 2, 1, 3, 1, 5+int32(rng.Intn(3)), 1)
			case 12:
				name = "move"
				_, err = a.MoveRange(sid, 1, 0, 2, 1, 6+r, c)
			case 13:
				name = "paste"
				_, err = a.PasteTSV(sid, r, c, "x\t1\ny\t=A1", 0, 0, false)
			}
			steps = append(steps, name)
			if err != nil {
				if snapshot(a) != states[len(states)-1] {
					t.Fatalf("seed %d: %s failed (%v) but changed the workbook", seed, name, err)
				}
				continue // an operation may legitimately refuse; it must then leave the state alone
			}
			if cur := snapshot(a); cur != states[len(states)-1] {
				states = append(states, cur)
			}
		}
		// Incremental recalculation must agree with a from-scratch recalculation.
		if a.wb.Recalc != nil {
			a.wb.Recalc.RecalcAll(a.wb)
			if full := snapshot(a); full != states[len(states)-1] {
				t.Fatalf("seed %d steps %v: incremental recalc differs from full recalc\n--- incremental\n%s\n--- full\n%s", seed, steps, states[len(states)-1], full)
			}
		}
		// Step by step: every undo must restore exactly the previous state.
		for i := len(states) - 1; i >= 1; i-- {
			for tries := 0; ; tries++ {
				if _, err := a.Undo(); err != nil {
					t.Fatalf("seed %d steps %v: undo %d failed: %v", seed, steps, i, err)
				}
				got := snapshot(a)
				if got == states[i-1] {
					break
				}
				if got != states[i] || tries >= 3 {
					t.Fatalf("seed %d steps %v: undo of state %d is wrong\n--- want\n%s\n--- got\n%s", seed, steps, i, states[i-1], got)
				}
			}
		}
		for i := 1; i < len(states); i++ {
			for tries := 0; ; tries++ {
				if _, err := a.Redo(); err != nil {
					t.Fatalf("seed %d steps %v: redo %d failed: %v", seed, steps, i, err)
				}
				got := snapshot(a)
				if got == states[i] {
					break
				}
				if got != states[i-1] || tries >= 3 {
					t.Fatalf("seed %d steps %v: redo to state %d is wrong\n--- want\n%s\n--- got\n%s", seed, steps, i, states[i], got)
				}
			}
		}
		for i := len(states) - 1; i >= 1; i-- { // leave the history in the state the rest of the test expects
			_, _ = a.Undo()
		}
		end := snapshot(a)
		undone := 0
		for snapshot(a) != start {
			if _, err := a.Undo(); err != nil {
				t.Fatalf("seed %d steps %v: ran out of undo before reaching the start state\n--- start\n%s\n--- now\n%s", seed, steps, start, snapshot(a))
			}
			undone++
		}
		if got := snapshot(a); got != start {
			t.Fatalf("seed %d steps %v: undo did not restore the start\n--- start\n%s\n--- after undo\n%s", seed, steps, start, got)
		}
		for i := 0; i < undone; i++ {
			if _, err := a.Redo(); err != nil {
				t.Fatalf("seed %d: redo %d failed: %v", seed, i, err)
			}
		}
		if got := snapshot(a); got != end {
			t.Fatalf("seed %d steps %v: redo did not reproduce the end state\n--- end\n%s\n--- after redo\n%s", seed, steps, end, got)
		}
	}
}
