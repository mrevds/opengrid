package numfmt

import (
	"testing"

	"opengrid/internal/core/value"
)

func TestHomeTabNumberFormats(t *testing.T) {
	cases := []struct {
		v    value.Value
		code string
		want string
	}{
		{value.Number(12), "@", "12"},
		{value.String("007"), "@", "007"},
		{value.Number(1.5), "# ?/?", "1 1/2"},
		{value.Number(46000), "[$-419]d mmmm yyyy", "9 декабря 2025"},
		{value.Number(0.5), "h:mm:ss", "12:00:00"},
	}
	for _, c := range cases {
		if got := Format(c.v, c.code); got != c.want {
			t.Errorf("Format(%v, %q) = %q, want %q", c.v, c.code, got, c.want)
		}
	}
}
