package analysis

import (
	"reflect"
	"testing"
)

func TestSplitFields(t *testing.T) {
	cases := []struct {
		raw    string
		delims string
		consec bool
		q      rune
		want   []string
	}{
		{"a,b,c", ",", false, '"', []string{"a", "b", "c"}},
		{"a, b;c", ",;", false, '"', []string{"a", " b", "c"}},
		{"a  b", " ", true, '"', []string{"a", "b"}},
		{"a  b", " ", false, '"', []string{"a", "", "b"}},
		{`"x,y",z`, ",", false, '"', []string{"x,y", "z"}},
		{`"he said ""hi""",z`, ",", false, '"', []string{`he said "hi"`, "z"}},
		{`'x,y',z`, ",", false, 0, []string{"'x", "y'", "z"}},
	}
	for _, c := range cases {
		got := splitFields(c.raw, []rune(c.delims), c.consec, c.q)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitFields(%q,%q,%v) = %q, want %q", c.raw, c.delims, c.consec, got, c.want)
		}
	}
}
