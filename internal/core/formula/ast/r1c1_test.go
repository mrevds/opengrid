package ast

import (
	"testing"

	"opengrid/internal/core/coord"
)

func TestFormulaR1C1Roundtrip(t *testing.T) {
	b2 := coord.CellRef{Row: 1, Col: 1} // B2

	cases := []struct {
		base coord.CellRef
		a1   string
		r1c1 string
	}{
		{b2, "=A1+$C$3+B2", "=R[-1]C[-1]+R3C3+RC"},
		{coord.CellRef{Row: 2, Col: 0}, "=SUM(A1:A2)", "=SUM(R[-2]C:R[-1]C)"},
		{b2, "=$A2+B$1", "=R[0]C1+R1C"},
		{b2, `=Sheet2!A1+'Sales Q1'!$B$3+"A1 R1C1"`, `=Sheet2!R[-1]C[-1]+'Sales Q1'!R3C2+"A1 R1C1"`},
		{b2, "=LOG10(A1)", "=LOG10(R[-1]C[-1])"},
	}

	// Verify A1 -> R1C1 (normalizing zero offset [0] -> R/C)
	got1 := FormulaA1ToR1C1(cases[0].a1, cases[0].base)
	if got1 != cases[0].r1c1 {
		t.Fatalf("A1->R1C1[0] = %q, want %q", got1, cases[0].r1c1)
	}
	if back := FormulaR1C1ToA1(got1, cases[0].base); back != cases[0].a1 {
		t.Fatalf("R1C1->A1[0] = %q, want %q", back, cases[0].a1)
	}

	got2 := FormulaA1ToR1C1(cases[1].a1, cases[1].base)
	if got2 != cases[1].r1c1 {
		t.Fatalf("A1->R1C1[1] = %q, want %q", got2, cases[1].r1c1)
	}
	if back := FormulaR1C1ToA1(got2, cases[1].base); back != cases[1].a1 {
		t.Fatalf("R1C1->A1[1] = %q, want %q", back, cases[1].a1)
	}

	// Mixed $A2+B$1: R1C1 format is RC1+R1C
	if gotMix := FormulaA1ToR1C1("=$A2+B$1", b2); gotMix != "=RC1+R1C" {
		t.Fatalf("mixed A1->R1C1 = %q, want =RC1+R1C", gotMix)
	} else if back := FormulaR1C1ToA1(gotMix, b2); back != "=$A2+B$1" {
		t.Fatalf("mixed R1C1->A1 = %q, want =$A2+B$1", back)
	}

	if gotSh := FormulaA1ToR1C1(cases[3].a1, cases[3].base); gotSh != cases[3].r1c1 {
		t.Fatalf("sheet A1->R1C1 = %q, want %q", gotSh, cases[3].r1c1)
	} else if back := FormulaR1C1ToA1(gotSh, cases[3].base); back != cases[3].a1 {
		t.Fatalf("sheet R1C1->A1 = %q, want %q", back, cases[3].a1)
	}

	if gotFn := FormulaA1ToR1C1(cases[4].a1, cases[4].base); gotFn != cases[4].r1c1 {
		t.Fatalf("func A1->R1C1 = %q, want %q", gotFn, cases[4].r1c1)
	}

	// Structured references, 3D sheet ranges, and whole-row/whole-column ranges.
	extraCases := []struct {
		name string
		base coord.CellRef
		a1   string
		r1c1 string
	}{
		{"structured_ref", b2, "=SUM(Sales[Q1])+Sales[RC]", "=SUM(Sales[Q1])+Sales[RC]"},
		{"nested_structured_ref", b2, "=SUM(Sales[[#Headers],[Q1]])", "=SUM(Sales[[#Headers],[Q1]])"},
		{"3d_sheet_ref", b2, "=SUM(Q1:Q4!A1)", "=SUM(Q1:Q4!R[-1]C[-1])"},
		{"whole_row_abs", b2, "=SUM($1:$5)", "=SUM(R1:R5)"},
		{"whole_row_rel", b2, "=SUM(1:3)", "=SUM(R[-1]:R[1])"},
		{"whole_col_abs", b2, "=SUM($A:$C)", "=SUM(C1:C3)"},
		{"whole_col_rel", b2, "=SUM(A:B)", "=SUM(C[-1]:C)"},
	}
	for _, tc := range extraCases {
		gotR1C1 := FormulaA1ToR1C1(tc.a1, tc.base)
		if gotR1C1 != tc.r1c1 {
			t.Errorf("%s A1->R1C1(%q) = %q, want %q", tc.name, tc.a1, gotR1C1, tc.r1c1)
		}
		gotA1 := FormulaR1C1ToA1(tc.r1c1, tc.base)
		if gotA1 != tc.a1 {
			t.Errorf("%s R1C1->A1(%q) = %q, want %q", tc.name, tc.r1c1, gotA1, tc.a1)
		}
	}
}
