package lexer

import "testing"

func TestTokenizeFormula(t *testing.T) {
	toks, err := Tokenize(`=SUM('Лист 1'!$A$1:B10, "hi ""ok""") + 2.5e-2% <> #N/A`)
	if err != nil {
		t.Fatalf("Tokenize error: %v", err)
	}

	wantKinds := []Kind{
		TokenIdent,       // SUM
		TokenLParen,      // (
		TokenQuotedSheet, // Лист 1
		TokenBang,        // !
		TokenIdent,       // $A$1
		TokenColon,       // :
		TokenIdent,       // B10
		TokenComma,       // ,
		TokenString,      // hi "ok"
		TokenRParen,      // )
		TokenPlus,        // +
		TokenNumber,      // 2.5e-2
		TokenPercent,     // %
		TokenNeq,         // <>
		TokenError,       // #N/A
		TokenEOF,
	}

	if len(toks) != len(wantKinds) {
		t.Fatalf("token count = %d, want %d: %+v", len(toks), len(wantKinds), toks)
	}
	for i, wk := range wantKinds {
		if toks[i].Kind != wk {
			t.Errorf("tok[%d] kind = %v (%q), want %v", i, toks[i].Kind, toks[i].Text, wk)
		}
	}
	if toks[2].Text != "Лист 1" {
		t.Errorf("quoted sheet text = %q, want 'Лист 1'", toks[2].Text)
	}
	if toks[8].Text != `hi "ok"` {
		t.Errorf("escaped string = %q, want hi \"ok\"", toks[8].Text)
	}
}

func TestTokenizeTrimRangeOperators(t *testing.T) {
	cases := []struct {
		formula string
		want    []struct {
			kind Kind
			text string
		}
	}{
		{
			formula: "=A1:.B10",
			want: []struct {
				kind Kind
				text string
			}{
				{TokenIdent, "A1"},
				{TokenTrimTrailing, ":."},
				{TokenIdent, "B10"},
				{TokenEOF, ""},
			},
		},
		{
			formula: "=A1.:B10",
			want: []struct {
				kind Kind
				text string
			}{
				{TokenIdent, "A1"},
				{TokenTrimLeading, ".:"},
				{TokenIdent, "B10"},
				{TokenEOF, ""},
			},
		},
		{
			formula: "=A1.:.B10",
			want: []struct {
				kind Kind
				text string
			}{
				{TokenIdent, "A1"},
				{TokenTrimBoth, ".:."},
				{TokenIdent, "B10"},
				{TokenEOF, ""},
			},
		},
		{
			formula: "=A:.A+A.:A+A.:.A",
			want: []struct {
				kind Kind
				text string
			}{
				{TokenIdent, "A"}, {TokenTrimTrailing, ":."}, {TokenIdent, "A"}, {TokenPlus, "+"},
				{TokenIdent, "A"}, {TokenTrimLeading, ".:"}, {TokenIdent, "A"}, {TokenPlus, "+"},
				{TokenIdent, "A"}, {TokenTrimBoth, ".:."}, {TokenIdent, "A"}, {TokenEOF, ""},
			},
		},
		{
			formula: "=1.:10+1:.10+1.:.10",
			want: []struct {
				kind Kind
				text string
			}{
				{TokenNumber, "1"}, {TokenTrimLeading, ".:"}, {TokenNumber, "10"}, {TokenPlus, "+"},
				{TokenNumber, "1"}, {TokenTrimTrailing, ":."}, {TokenNumber, "10"}, {TokenPlus, "+"},
				{TokenNumber, "1"}, {TokenTrimBoth, ".:."}, {TokenNumber, "10"}, {TokenEOF, ""},
			},
		},
		{
			formula: "=T.DIST(1.5, .25, TRUE)",
			want: []struct {
				kind Kind
				text string
			}{
				{TokenIdent, "T.DIST"},
				{TokenLParen, "("},
				{TokenNumber, "1.5"},
				{TokenComma, ","},
				{TokenNumber, ".25"},
				{TokenComma, ","},
				{TokenIdent, "TRUE"},
				{TokenRParen, ")"},
				{TokenEOF, ""},
			},
		},
	}

	for _, tc := range cases {
		toks, err := Tokenize(tc.formula)
		if err != nil {
			t.Fatalf("Tokenize(%q) error: %v", tc.formula, err)
		}
		if len(toks) != len(tc.want) {
			t.Fatalf("Tokenize(%q) got %d tokens (%+v), want %d", tc.formula, len(toks), toks, len(tc.want))
		}
		for i, w := range tc.want {
			if toks[i].Kind != w.kind || toks[i].Text != w.text {
				t.Errorf("Tokenize(%q)[%d] = (%v, %q), want (%v, %q)", tc.formula, i, toks[i].Kind, toks[i].Text, w.kind, w.text)
			}
		}
	}
}
