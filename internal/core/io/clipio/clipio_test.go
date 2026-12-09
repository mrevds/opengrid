package clipio

import (
	"reflect"
	"testing"
)

func TestTSVRoundTrip(t *testing.T) {
	in := [][]string{
		{"Name", "Note", "Amount"},
		{"Alpha", "line1\nline2", "100"},
		{"Beta", `say "hi"`, "200.5"},
	}
	encoded := EncodeTSV(in)
	decoded := DecodeTSV(encoded)
	if !reflect.DeepEqual(decoded, in) {
		t.Fatalf("round-trip mismatch:\ngot:  %#v\nwant: %#v", decoded, in)
	}
}
