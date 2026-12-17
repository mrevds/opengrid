package app

import "testing"

func TestPreviewNumberFormat(t *testing.T) {
	a := &App{}
	cases := []struct{ code, raw, want string }{
		{"$#,##0.00", "1234.5", "$1,234.50"},
		{"0.00%", "0.256", "25.60%"},
		{"General", "2.25", "2.25"},
		{"@", "abc", "abc"},
		{"", "7", "7"},
	}
	for _, c := range cases {
		if got := a.PreviewNumberFormat(c.code, c.raw); got != c.want {
			t.Errorf("PreviewNumberFormat(%q,%q) = %q, want %q", c.code, c.raw, got, c.want)
		}
	}
}
