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
