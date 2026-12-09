package coord

import (
	"errors"
	"testing"
)

func TestColNameRoundTrip(t *testing.T) {
	cases := []struct {
		col  int32
		name string
	}{
		{0, "A"},
		{1, "B"},
		{25, "Z"},
		{26, "AA"},
		{27, "AB"},
		{51, "AZ"},
		{52, "BA"},
		{701, "ZZ"},
		{702, "AAA"},
		{MaxCols - 1, "XFD"},
	}

	for _, tc := range cases {
		if got := ColToName(tc.col); got != tc.name {
			t.Errorf("ColToName(%d) = %q, want %q", tc.col, got, tc.name)
		}
		gotCol, err := NameToCol(tc.name)
		if err != nil {
			t.Errorf("NameToCol(%q) unexpected error: %v", tc.name, err)
		}
		if gotCol != tc.col {
			t.Errorf("NameToCol(%q) = %d, want %d", tc.name, gotCol, tc.col)
		}
	}
}

func TestParseA1(t *testing.T) {
	valid := []struct {
		in   string
		want CellRef
	}{
		{"A1", CellRef{Row: 0, Col: 0}},
		{"a1", CellRef{Row: 0, Col: 0}},
		{"$B$5", CellRef{Row: 4, Col: 1}},
		{"XFD1048576", CellRef{Row: MaxRows - 1, Col: MaxCols - 1}},
	}
	for _, tc := range valid {
		got, err := ParseA1(tc.in)
		if err != nil {
			t.Errorf("ParseA1(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ParseA1(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}

	invalid := []struct {
		in      string
		wantErr error
	}{
		{"", ErrInvalidRef},
		{"A0", ErrInvalidRef},
		{"A01", ErrInvalidRef},
		{"123", ErrInvalidRef},
		{"ABC", ErrInvalidRef},
		{"XFE1", ErrOutOfBounds},
		{"A1048577", ErrOutOfBounds},
		{"Sheet1!A1", ErrInvalidRef},
	}
	for _, tc := range invalid {
		_, err := ParseA1(tc.in)
		if !errors.Is(err, tc.wantErr) {
			t.Errorf("ParseA1(%q) err = %v, want %v", tc.in, err, tc.wantErr)
		}
	}
}

func TestParseAbsA1AndShift(t *testing.T) {
	ref, err := ParseAbsA1("'My Sheet'!$B3")
	if err != nil {
		t.Fatalf("ParseAbsA1 error: %v", err)
	}
	if ref.Sheet != "My Sheet" || !ref.AbsCol || ref.AbsRow || ref.Ref != (CellRef{Row: 2, Col: 1}) {
		t.Fatalf("unexpected parsed ref: %+v", ref)
	}
	if got, want := ref.String(), "'My Sheet'!$B3"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}

	shifted, ok := ref.Shift(5, 3)
	if !ok {
		t.Fatal("Shift failed unexpectedly")
	}
	if shifted.Ref != (CellRef{Row: 7, Col: 1}) {
		t.Errorf("Shift anchored col failed: got %+v", shifted.Ref)
	}
}

func TestRangeRefOps(t *testing.T) {
	rg, err := ParseRangeA1("C5:A2")
	if err != nil {
		t.Fatalf("ParseRangeA1 error: %v", err)
	}
	if got, want := rg.String(), "A2:C5"; got != want {
		t.Errorf("normalized String() = %q, want %q", got, want)
	}
	if rg.Area() != 12 {
		t.Errorf("Area() = %d, want 12", rg.Area())
	}
	if !rg.Contains(CellRef{Row: 2, Col: 1}) {
		t.Error("expected B3 inside A2:C5")
	}
	if rg.Contains(CellRef{Row: 0, Col: 0}) {
		t.Error("expected A1 outside A2:C5")
	}
	other, _ := ParseRangeA1("B4:D6")
	if !rg.Intersects(other) {
		t.Error("expected A2:C5 and B4:D6 to intersect")
	}
}

func BenchmarkParseA1(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = ParseA1("$XFD$1048576")
	}
}
