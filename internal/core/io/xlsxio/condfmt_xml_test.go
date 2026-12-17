package xlsxio

import (
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestConditionalFormattingWave12Roundtrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	for r := int32(0); r < 5; r++ {
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.Number(float64((r+1)*10)))
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 0}}
	sh.CFRules = []workbook.CFRule{
		{ID: "r1", Range: rg, Kind: workbook.CFTopN, Val1: 20, Percent: true, Priority: 1, StopIfTrue: true, BgColor: "#DCFCE7", TextColor: "#166534"},
		{ID: "r2", Range: rg, Kind: workbook.CFAboveAvg, Below: true, EqualAvg: true, Priority: 2, BgColor: "#FEE2E2", TextColor: "#991B1B"},
		{ID: "r3", Range: rg, Kind: workbook.CFTimePeriod, TimePeriod: "lastWeek", Priority: 3, BgColor: "#FEF3C7", TextColor: "#92400E"},
		{ID: "r4", Range: rg, Kind: workbook.CFFormula, Text: "=$A1>25", Priority: 4, BgColor: "#E0E7FF", TextColor: "#1E40AF"},
		{ID: "r5", Range: rg, Kind: workbook.CFGreater, Val1: 15, Priority: 5, BgColor: "#F3E8FF", TextColor: "#6B21A8"},
		{ID: "r6", Range: rg, Kind: workbook.CFColorScale, Priority: 6, MinColor: "#FCA5A5", MidColor: "#FEF08A", MaxColor: "#86EFAC"},
		{ID: "r7", Range: rg, Kind: workbook.CFDataBar, Priority: 7, BarColor: "#3B82F6"},
		{ID: "r8", Range: rg, Kind: workbook.CFDuplicates, Priority: 8, BgColor: "#FEE2E2", TextColor: "#991B1B"},
	}

	out := filepath.Join(t.TempDir(), "cf_wave12.xlsx")
	if err := WriteFileAtomic(out, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	gotWB, err := ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	got := gotWB.ActiveSheet().CFRules
	if len(got) != len(sh.CFRules) {
		t.Fatalf("CFRules count = %d, want %d (%+v)", len(got), len(sh.CFRules), got)
	}
	if got[0].Kind != workbook.CFTopN || got[0].Val1 != 20 || !got[0].Percent || !got[0].StopIfTrue || got[0].Priority != 1 || got[0].BgColor != "#DCFCE7" {
		t.Fatalf("rule 0 mismatch: %+v", got[0])
	}
	if got[1].Kind != workbook.CFAboveAvg || !got[1].Below || !got[1].EqualAvg || got[1].Priority != 2 {
		t.Fatalf("rule 1 mismatch: %+v", got[1])
	}
	if got[2].Kind != workbook.CFTimePeriod || got[2].TimePeriod != "lastWeek" || got[2].Priority != 3 {
		t.Fatalf("rule 2 mismatch: %+v", got[2])
	}
	if got[3].Kind != workbook.CFFormula || got[3].Text != "=$A1>25" || got[3].BgColor != "#E0E7FF" {
		t.Fatalf("rule 3 mismatch: %+v", got[3])
	}
	if got[4].Kind != workbook.CFGreater || got[4].Val1 != 15 || got[4].TextColor != "#6B21A8" {
		t.Fatalf("rule 4 mismatch: %+v", got[4])
	}
	if got[5].Kind != workbook.CFColorScale || got[5].MidColor != "#FEF08A" {
		t.Fatalf("rule 5 mismatch: %+v", got[5])
	}
	if got[6].Kind != workbook.CFDataBar || got[6].BarColor != "#3B82F6" {
		t.Fatalf("rule 6 mismatch: %+v", got[6])
	}
	if got[7].Kind != workbook.CFDuplicates {
		t.Fatalf("rule 7 mismatch: %+v", got[7])
	}
}

func TestConditionalFormattingEqualTextRoundtrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 4, Col: 0}}
	sh.CFRules = []workbook.CFRule{
		{ID: "eq-text", Range: rg, Kind: workbook.CFEqual, Text: `Say "Hi"`, Priority: 1, BgColor: "#DCFCE7", TextColor: "#166534"},
		{ID: "eq-num", Range: rg, Kind: workbook.CFEqual, Val1: 42, Priority: 2, BgColor: "#DBEAFE", TextColor: "#1E40AF"},
	}

	out := filepath.Join(t.TempDir(), "cf_equal_text.xlsx")
	if err := WriteFileAtomic(out, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	gotWB, err := ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	got := gotWB.ActiveSheet().CFRules
	if len(got) != 2 {
		t.Fatalf("CFRules count = %d, want 2 (%+v)", len(got), got)
	}
	if got[0].Kind != workbook.CFEqual || got[0].Text != `Say "Hi"` {
		t.Fatalf("CFEqual text rule mismatch: %+v", got[0])
	}
	if got[1].Kind != workbook.CFEqual || got[1].Val1 != 42 || got[1].Text != "" {
		t.Fatalf("CFEqual numeric rule mismatch: %+v", got[1])
	}
}
