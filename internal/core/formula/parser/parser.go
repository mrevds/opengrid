// Package parser compiles tokenized Excel formulas into an AST with exact Excel operator precedence,
// whole-column/whole-row ranges (A:D, 1:10), array literals ({1,2;3,4}), 3D refs, and RU/EN syntax.
package parser

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/lexer"
	"opengrid/internal/core/value"
)

const maxParseDepth = 128

// ErrDepthExceeded is returned when formula nesting exceeds maxParseDepth.
var ErrDepthExceeded = errors.New("parser: maximum nesting depth exceeded")

// Parse tokenizes and parses a formula string into an ast.Expr.
func Parse(formula string) (ast.Expr, error) {
	tokens, err := lexer.Tokenize(formula)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	expr, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	if p.peek().Kind != lexer.TokenEOF {
		return nil, fmt.Errorf("parser: unexpected token %q at pos %d", p.peek().Text, p.peek().Start)
	}
	return expr, nil
}

type parser struct {
	tokens []lexer.Token
	pos    int
	depth  int
}

func (p *parser) peek() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Kind: lexer.TokenEOF}
	}
	return p.tokens[p.pos]
}

func (p *parser) peekAt(offset int) lexer.Token {
	idx := p.pos + offset
	if idx >= len(p.tokens) || idx < 0 {
		return lexer.Token{Kind: lexer.TokenEOF}
	}
	return p.tokens[idx]
}

func (p *parser) next() lexer.Token {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *parser) enter() error {
	p.depth++
	if p.depth > maxParseDepth {
		return ErrDepthExceeded
	}
	return nil
}

func (p *parser) leave() { p.depth-- }

func (p *parser) isArgSep(k lexer.Kind) bool {
	return k == lexer.TokenComma || k == lexer.TokenSemicolon
}

func (p *parser) parseComparison() (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	left, err := p.parseConcat()
	if err != nil {
		return nil, err
	}
	for {
		k := p.peek().Kind
		if k != lexer.TokenEq && k != lexer.TokenNeq &&
			k != lexer.TokenLt && k != lexer.TokenLte &&
			k != lexer.TokenGt && k != lexer.TokenGte {
			break
		}
		op := p.next().Text
		right, err := p.parseConcat()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseConcat() (ast.Expr, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokenAmp {
		op := p.next().Text
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseAdditive() (ast.Expr, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokenPlus || p.peek().Kind == lexer.TokenMinus {
		op := p.next().Text
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseMultiplicative() (ast.Expr, error) {
	left, err := p.parsePower()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokenStar || p.peek().Kind == lexer.TokenSlash {
		op := p.next().Text
		right, err := p.parsePower()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parsePower() (ast.Expr, error) {
	left, err := p.parsePostfix()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokenCaret {
		op := p.next().Text
		right, err := p.parsePostfix()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parsePostfix() (ast.Expr, error) {
	expr, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		if p.peek().Kind == lexer.TokenPercent {
			p.next()
			expr = &ast.UnaryExpr{Op: "%", Postfix: true, Operand: expr}
			continue
		}
		// Immediately-invoked closure call: LAMBDA(a,a+1)(2)
		if p.peek().Kind == lexer.TokenLParen {
			args, err := p.parseArgList()
			if err != nil {
				return nil, err
			}
			expr = &ast.InvokeExpr{Callee: expr, Args: args}
			continue
		}
		// Range intersection operator (whitespace between two cell/range references, e.g. A1:A2 A1:B1)
		if isRefExpr(expr) && p.pos > 0 && p.peek().Start > p.tokens[p.pos-1].End && p.startsRef() {
			right, err := p.parsePrimary()
			if err != nil {
				return nil, err
			}
			expr = &ast.BinaryExpr{Op: " ", Left: expr, Right: right}
			continue
		}
		break
	}
	return expr, nil
}

func isRefExpr(e ast.Expr) bool {
	switch e.(type) {
	case *ast.CellRefExpr, *ast.RangeExpr, *ast.SpillRefExpr:
		return true
	default:
		return false
	}
}

func (p *parser) startsRef() bool {
	tok := p.peek()
	if tok.Kind == lexer.TokenQuotedSheet {
		return true
	}
	if tok.Kind == lexer.TokenIdent && p.peekAt(1).Kind != lexer.TokenLParen {
		u := strings.ToUpper(tok.Text)
		if u == "TRUE" || u == "FALSE" || u == "ИСТИНА" || u == "ЛОЖЬ" {
			return false
		}
		return true
	}
	return false
}

func (p *parser) parseUnary() (ast.Expr, error) {
	if p.peek().Kind == lexer.TokenPlus || p.peek().Kind == lexer.TokenMinus {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		op := p.next().Text
		operand, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Op: op, Operand: operand}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (ast.Expr, error) {
	tok := p.peek()
	switch tok.Kind {
	case lexer.TokenNumber:
		// Check for whole-row range like 1:10, 1:.10, 1.:10, 1.:.10
		if _, ok := rangeTrimMode(p.peekAt(1).Kind); ok && (p.peekAt(2).Kind == lexer.TokenNumber || p.peekAt(2).Kind == lexer.TokenIdent) {
			return p.parseWholeRowRange("")
		}
		p.next()
		f, err := strconv.ParseFloat(tok.Text, 64)
		if err != nil {
			return nil, fmt.Errorf("parser: invalid number %q: %w", tok.Text, err)
		}
		return &ast.NumberLit{Val: f}, nil

	case lexer.TokenString:
		p.next()
		return &ast.StringLit{Val: tok.Text}, nil

	case lexer.TokenError:
		p.next()
		code, ok := value.ParseErrorCode(tok.Text)
		if !ok {
			return nil, fmt.Errorf("parser: unknown error literal %q", tok.Text)
		}
		return &ast.ErrorLit{Code: code}, nil

	case lexer.TokenLParen:
		p.next()
		inner, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		// Reference union syntax: (A1,B1) or (A1:A3,C1:C3)
		if p.peek().Kind == lexer.TokenComma && isRefExpr(inner) {
			parts := []ast.Expr{inner}
			for p.peek().Kind == lexer.TokenComma {
				p.next()
				part, err := p.parseComparison()
				if err != nil {
					return nil, err
				}
				parts = append(parts, part)
			}
			if p.peek().Kind != lexer.TokenRParen {
				return nil, fmt.Errorf("parser: expected ')' after union at pos %d", p.peek().Start)
			}
			p.next()
			return &ast.UnionExpr{Parts: parts}, nil
		}
		if p.peek().Kind != lexer.TokenRParen {
			return nil, fmt.Errorf("parser: expected ')' at pos %d", p.peek().Start)
		}
		p.next()
		return &ast.ParenExpr{Inner: inner}, nil

	case lexer.TokenLBrace:
		return p.parseArrayLiteral()

	case lexer.TokenLBracket:
		// Unqualified structured table reference inside a table: [@Price] or [Amount]
		return p.parseStructuredRef("")

	case lexer.TokenQuotedSheet:
		return p.parseSheetQualifiedRef()

	case lexer.TokenIdent:
		if p.peekAt(1).Kind == lexer.TokenLParen {
			return p.parseCall()
		}
		if p.peekAt(1).Kind == lexer.TokenLBracket {
			tblName := p.next().Text
			return p.parseStructuredRef(tblName)
		}
		// 3D sheet range: Sheet1:Sheet3!A1
		if p.peekAt(1).Kind == lexer.TokenColon && p.peekAt(2).Kind == lexer.TokenIdent && p.peekAt(3).Kind == lexer.TokenBang {
			return p.parse3DRef()
		}
		// Unquoted sheet-qualified reference: Sheet2!A1, Sheet2!A:D, Sheet2!1:5
		if p.peekAt(1).Kind == lexer.TokenBang {
			return p.parseSheetQualifiedRef()
		}
		switch strings.ToUpper(tok.Text) {
		case "TRUE", "ИСТИНА":
			p.next()
			return &ast.BoolLit{Val: true}, nil
		case "FALSE", "ЛОЖЬ":
			p.next()
			return &ast.BoolLit{Val: false}, nil
		}
		return p.parseCellOrRange("")

	default:
		return nil, fmt.Errorf("parser: unexpected token %q at pos %d", tok.Text, tok.Start)
	}
}

func (p *parser) parseArrayLiteral() (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	p.next() // consume '{'
	var rows [][]ast.Expr
	var curRow []ast.Expr

	if p.peek().Kind != lexer.TokenRBrace {
		for {
			el, err := p.parseComparison()
			if err != nil {
				return nil, err
			}
			curRow = append(curRow, el)
			if p.peek().Kind == lexer.TokenComma {
				p.next()
				continue
			}
			if p.peek().Kind == lexer.TokenSemicolon {
				rows = append(rows, curRow)
				curRow = nil
				p.next()
				continue
			}
			break
		}
	}
	if len(curRow) > 0 {
		rows = append(rows, curRow)
	}
	if p.peek().Kind != lexer.TokenRBrace {
		return nil, fmt.Errorf("parser: expected '}' at pos %d", p.peek().Start)
	}
	p.next()
	return &ast.ArrayLitExpr{Rows: rows}, nil
}

func (p *parser) parseStructuredRef(tableName string) (ast.Expr, error) {
	p.next() // consume '['
	ref := &ast.StructuredRefExpr{TableName: tableName}

	// Read inner tokens until matching ']' (handling optional nested [[#Totals],[Col]]).
	depth := 1
	var parts []string
	var cur strings.Builder
	flush := func() {
		s := strings.TrimSpace(cur.String())
		if s != "" {
			parts = append(parts, s)
		}
		cur.Reset()
	}

	for p.peek().Kind != lexer.TokenEOF && depth > 0 {
		tok := p.next()
		switch tok.Kind {
		case lexer.TokenLBracket:
			depth++
		case lexer.TokenRBracket:
			depth--
			if depth == 1 || depth == 0 {
				flush()
			}
		case lexer.TokenComma:
			if depth == 1 {
				flush()
			} else {
				cur.WriteString(tok.Text)
			}
		case lexer.TokenAt:
			ref.ThisRow = true
		default:
			if cur.Len() > 0 && tok.Kind == lexer.TokenIdent {
				cur.WriteByte(' ')
			}
			cur.WriteString(tok.Text)
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("parser: unterminated structured reference %q", tableName)
	}

	for _, part := range parts {
		u := strings.ToUpper(part)
		if strings.HasPrefix(u, "#") {
			ref.Section = u
		} else {
			ref.Column = part
		}
	}
	return ref, nil
}

func (p *parser) parseCall() (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	nameTok := p.next()
	args, err := p.parseArgList()
	if err != nil {
		return nil, err
	}
	return &ast.CallExpr{Name: strings.ToUpper(nameTok.Text), Args: args}, nil
}

func (p *parser) parseArgList() ([]ast.Expr, error) {
	p.next() // consume '('
	var args []ast.Expr
	if p.peek().Kind != lexer.TokenRParen {
		for {
			if p.isArgSep(p.peek().Kind) {
				args = append(args, nil)
				p.next()
				continue
			}
			if p.peek().Kind == lexer.TokenRParen {
				args = append(args, nil)
				break
			}
			arg, err := p.parseComparison()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
			if p.isArgSep(p.peek().Kind) {
				p.next()
				continue
			}
			break
		}
	}
	if p.peek().Kind != lexer.TokenRParen {
		return nil, fmt.Errorf("parser: expected ')' at pos %d", p.peek().Start)
	}
	p.next()
	return args, nil
}

func (p *parser) parse3DRef() (ast.Expr, error) {
	startSheet := p.next().Text
	p.next() // consume ':'
	endSheet := p.next().Text
	p.next() // consume '!'
	inner, err := p.parseCellOrRange("")
	if err != nil {
		return nil, err
	}
	var rg coord.RangeRef
	switch e := inner.(type) {
	case *ast.CellRefExpr:
		rg = coord.RangeRef{Start: e.Ref.Ref, End: e.Ref.Ref}
	case *ast.RangeExpr:
		rg = coord.RangeRef{Start: e.Start.Ref, End: e.End.Ref}.Normalize()
	default:
		return &ast.ErrorLit{Code: value.ErrRef}, nil
	}
	return &ast.Ref3DExpr{StartSheet: startSheet, EndSheet: endSheet, Range: rg}, nil
}

func (p *parser) parseSheetQualifiedRef() (ast.Expr, error) {
	sheetTok := p.next()
	if p.peek().Kind != lexer.TokenBang {
		return nil, fmt.Errorf("parser: expected '!' after sheet %q", sheetTok.Text)
	}
	p.next() // consume '!'

	// Handle quoted 3D ref like 'Jan:Dec'!B5
	if sheetTok.Kind == lexer.TokenQuotedSheet && strings.Contains(sheetTok.Text, ":") {
		s1, s2, _ := strings.Cut(sheetTok.Text, ":")
		inner, err := p.parseCellOrRange("")
		if err != nil {
			return nil, err
		}
		var rg coord.RangeRef
		switch e := inner.(type) {
		case *ast.CellRefExpr:
			rg = coord.RangeRef{Start: e.Ref.Ref, End: e.Ref.Ref}
		case *ast.RangeExpr:
			rg = coord.RangeRef{Start: e.Start.Ref, End: e.End.Ref}.Normalize()
		default:
			return &ast.ErrorLit{Code: value.ErrRef}, nil
		}
		return &ast.Ref3DExpr{StartSheet: s1, EndSheet: s2, Range: rg}, nil
	}

	if p.peek().Kind == lexer.TokenNumber {
		if _, ok := rangeTrimMode(p.peekAt(1).Kind); ok {
			return p.parseWholeRowRange(sheetTok.Text)
		}
	}
	return p.parseCellOrRange(sheetTok.Text)
}

func (p *parser) parseWholeRowRange(sheet string) (ast.Expr, error) {
	sTok := p.next()
	opTok := p.next() // consume ':' / '.:' / ':.' / '.:.'
	trimMode, _ := rangeTrimMode(opTok.Kind)
	eTok := p.next()
	r1, err1 := parseRowToken(sTok.Text)
	r2, err2 := parseRowToken(eTok.Text)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("parser: invalid row range %s%s%s", sTok.Text, opTok.Text, eTok.Text)
	}
	return &ast.RangeExpr{
		Sheet:    sheet,
		Start:    coord.AbsCellRef{Sheet: sheet, Ref: coord.CellRef{Row: r1, Col: 0}, AbsRow: strings.HasPrefix(sTok.Text, "$")},
		End:      coord.AbsCellRef{Sheet: sheet, Ref: coord.CellRef{Row: r2, Col: coord.MaxCols - 1}, AbsRow: strings.HasPrefix(eTok.Text, "$")},
		TrimMode: trimMode,
	}, nil
}

func (p *parser) parseCellOrRange(sheet string) (ast.Expr, error) {
	startTok := p.next()
	if startTok.Kind != lexer.TokenIdent {
		return nil, fmt.Errorf("parser: expected cell reference, got %q", startTok.Text)
	}

	// Whole-column range: A:A, A:.A, A.:A, A.:.A, $A:$D
	if trimMode, ok := rangeTrimMode(p.peek().Kind); ok && (p.peekAt(1).Kind == lexer.TokenIdent || p.peekAt(1).Kind == lexer.TokenNumber) {
		if p.peekAt(1).Kind == lexer.TokenIdent {
			if c1, abs1, ok1 := parseColOnly(startTok.Text); ok1 {
				if c2, abs2, ok2 := parseColOnly(p.peekAt(1).Text); ok2 {
					p.next() // consume range operator
					p.next() // consume end col
					return &ast.RangeExpr{
						Sheet:    sheet,
						Start:    coord.AbsCellRef{Sheet: sheet, Ref: coord.CellRef{Row: 0, Col: c1}, AbsCol: abs1},
						End:      coord.AbsCellRef{Sheet: sheet, Ref: coord.CellRef{Row: coord.MaxRows - 1, Col: c2}, AbsCol: abs2},
						TrimMode: trimMode,
					}, nil
				}
			}
		}
		// Anchored whole-row range: $1:$10, $1:.$10, $1:.10
		if r1, err1 := parseRowToken(startTok.Text); err1 == nil {
			if r2, err2 := parseRowToken(p.peekAt(1).Text); err2 == nil {
				p.next()
				endTok := p.next()
				return &ast.RangeExpr{
					Sheet:    sheet,
					Start:    coord.AbsCellRef{Sheet: sheet, Ref: coord.CellRef{Row: r1, Col: 0}, AbsRow: strings.HasPrefix(startTok.Text, "$")},
					End:      coord.AbsCellRef{Sheet: sheet, Ref: coord.CellRef{Row: r2, Col: coord.MaxCols - 1}, AbsRow: strings.HasPrefix(endTok.Text, "$")},
					TrimMode: trimMode,
				}, nil
			}
		}
	}

	startRef, err := coord.ParseAbsA1(startTok.Text)
	if err != nil {
		if sheet == "" {
			return &ast.NameRefExpr{Name: startTok.Text}, nil
		}
		return &ast.ErrorLit{Code: value.ErrName}, nil
	}
	startRef.Sheet = sheet

	if p.peek().Kind == lexer.TokenHash {
		p.next()
		return &ast.SpillRefExpr{Ref: startRef}, nil
	}

	if trimMode, ok := rangeTrimMode(p.peek().Kind); ok {
		p.next() // consume ':' / '.:' / ':.' / '.:.'
		endTok := p.next()
		if endTok.Kind != lexer.TokenIdent {
			return nil, fmt.Errorf("parser: expected range end reference, got %q", endTok.Text)
		}
		endRef, err := coord.ParseAbsA1(endTok.Text)
		if err != nil {
			return nil, fmt.Errorf("parser: invalid range end %q: %w", endTok.Text, err)
		}
		endRef.Sheet = sheet
		return &ast.RangeExpr{
			Sheet:    sheet,
			Start:    startRef,
			End:      endRef,
			TrimMode: trimMode,
		}, nil
	}

	return &ast.CellRefExpr{Ref: startRef}, nil
}

func rangeTrimMode(k lexer.Kind) (uint8, bool) {
	switch k {
	case lexer.TokenColon:
		return 0, true
	case lexer.TokenTrimLeading:
		return 1, true
	case lexer.TokenTrimTrailing:
		return 2, true
	case lexer.TokenTrimBoth:
		return 3, true
	default:
		return 0, false
	}
}

func parseColOnly(raw string) (int32, bool, bool) {
	s := raw
	abs := false
	if strings.HasPrefix(s, "$") {
		abs = true
		s = s[1:]
	}
	if len(s) == 0 || len(s) > 3 {
		return 0, false, false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch < 'A' || ch > 'Z') && (ch < 'a' || ch > 'z') {
			return 0, false, false
		}
	}
	c, err := coord.NameToCol(s)
	if err != nil {
		return 0, false, false
	}
	return c, abs, true
}

func parseRowToken(raw string) (int32, error) {
	s := strings.TrimPrefix(raw, "$")
	r, err := strconv.Atoi(s)
	if err != nil || r < 1 || int32(r) > coord.MaxRows {
		return 0, coord.ErrOutOfBounds
	}
	return int32(r - 1), nil
}
