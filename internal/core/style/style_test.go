package style

import "testing"

func TestStyleTableDeduplication(t *testing.T) {
	tbl := NewTable()
	if tbl.Len() != 1 {
		t.Fatalf("initial Len() = %d, want 1", tbl.Len())
	}

	bold := Style{Font: Font{Bold: true, Color: "#112233"}, FillColor: "#ffeeaa"}
	id1 := tbl.Intern(bold)
	id2 := tbl.Intern(bold)
	if id1 == DefaultStyleID {
		t.Fatal("expected non-default id for bold style")
	}
	if id1 != id2 {
		t.Errorf("Intern not deduplicated: %d != %d", id1, id2)
	}
	if tbl.Get(id1) != bold {
		t.Errorf("Get(%d) mismatch", id1)
	}
	if tbl.Get(9999) != (Style{}) {
		t.Error("expected out-of-range Get to return default style")
	}
}
