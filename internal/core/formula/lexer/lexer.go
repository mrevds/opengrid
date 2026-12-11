// Package lexer tokenizes Excel formula strings while preserving source byte spans.
package lexer

import (
	"fmt"
	"strings"
)

// Kind identifies the syntactic category of a formula token.
type Kind uint8

// Formula token kinds emitted by Tokenize.
const (
	TokenEOF Kind = iota
	TokenNumber
	TokenString
	TokenIdent        // function name, TRUE/FALSE, A1, $A$1, Sheet1
	TokenQuotedSheet  // 'Sheet Name' (quotes stripped in Text)
	TokenError        // #DIV/0!, #REF!, #N/A, etc.
	TokenPlus         // +
	TokenMinus        // -
	TokenStar         // *
	TokenSlash        // /
	TokenCaret        // ^
	TokenAmp          // &
	TokenPercent      // %
	TokenEq           // =
	TokenNeq          // <>
	TokenLt           // <
	TokenLte          // <=
	TokenGt           // >
	TokenGte          // >=
	TokenLParen       // (
	TokenRParen       // )
	TokenLBrace       // {
	TokenRBrace       // }
	TokenLBracket     // [
	TokenRBracket     // ]
	TokenAt           // @ (structured table this-row operator)
	TokenComma        // ,
	TokenSemicolon    // ; (array row separator or EU arg separator)
	TokenColon        // :
	TokenTrimLeading  // .: (Excel 365 trim leading blanks)
	TokenTrimTrailing // :. (Excel 365 trim trailing blanks)
	TokenTrimBoth     // .:. (Excel 365 trim leading and trailing blanks)
	TokenBang         // !
	TokenHash         // # (spill range operator, e.g. D2#)
)

// Token represents a single lexical unit in a formula.
type Token struct {
	Kind  Kind
	Text  string
	Start int
	End   int
}

// Tokenize converts a formula string (with or without leading '=') into a token slice ending in TokenEOF.
func Tokenize(input string) ([]Token, error) {
	s := input
	offset := 0
	if strings.HasPrefix(s, "=") {
		s = s[1:]
		offset = 1
	}

	tokens := make([]Token, 0, 16)
	i := 0
	n := len(s)

	// Detect whether ';' is used as an argument separator outside quotes and array literals {...}.
	// When true (RU/EU formulas like =ROUND(1,005;2)), ',' between digits is a decimal point.
	hasArgSemicolon := false
	{
		inStr, inQuote := false, false
		bDepth := 0
		for k := 0; k < n; k++ {
			c := s[k]
			if inStr {
				if c == '"' {
					if k+1 < n && s[k+1] == '"' {
						k++
					} else {
						inStr = false
					}
				}
				continue
			}
			if inQuote {
				if c == '\'' {
					if k+1 < n && s[k+1] == '\'' {
						k++
					} else {
						inQuote = false
					}
				}
				continue
			}
			switch c {
			case '"':
				inStr = true
			case '\'':
				inQuote = true
			case '{':
				bDepth++
			case '}':
				if bDepth > 0 {
					bDepth--
				}
			case ';':
				if bDepth == 0 {
					hasArgSemicolon = true
				}
			}
		}
	}

	parenDepth := 0
	braceDepth := 0

	for i < n {
		ch := s[i]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			i++
			continue
		}

		start := i
		switch ch {
		case '+':
			tokens = append(tokens, Token{Kind: TokenPlus, Text: "+", Start: offset + start, End: offset + i + 1})
			i++
		case '-':
			tokens = append(tokens, Token{Kind: TokenMinus, Text: "-", Start: offset + start, End: offset + i + 1})
			i++
		case '*':
			tokens = append(tokens, Token{Kind: TokenStar, Text: "*", Start: offset + start, End: offset + i + 1})
			i++
		case '/':
			tokens = append(tokens, Token{Kind: TokenSlash, Text: "/", Start: offset + start, End: offset + i + 1})
			i++
		case '^':
			tokens = append(tokens, Token{Kind: TokenCaret, Text: "^", Start: offset + start, End: offset + i + 1})
			i++
		case '&':
			tokens = append(tokens, Token{Kind: TokenAmp, Text: "&", Start: offset + start, End: offset + i + 1})
			i++
		case '%':
			tokens = append(tokens, Token{Kind: TokenPercent, Text: "%", Start: offset + start, End: offset + i + 1})
			i++
		case '(':
			parenDepth++
			tokens = append(tokens, Token{Kind: TokenLParen, Text: "(", Start: offset + start, End: offset + i + 1})
			i++
		case ')':
			if parenDepth > 0 {
				parenDepth--
			}
			tokens = append(tokens, Token{Kind: TokenRParen, Text: ")", Start: offset + start, End: offset + i + 1})
			i++
		case '{':
			braceDepth++
			tokens = append(tokens, Token{Kind: TokenLBrace, Text: "{", Start: offset + start, End: offset + i + 1})
			i++
		case '}':
			if braceDepth > 0 {
				braceDepth--
			}
			tokens = append(tokens, Token{Kind: TokenRBrace, Text: "}", Start: offset + start, End: offset + i + 1})
			i++
		case '[':
			tokens = append(tokens, Token{Kind: TokenLBracket, Text: "[", Start: offset + start, End: offset + i + 1})
			i++
		case ']':
			tokens = append(tokens, Token{Kind: TokenRBracket, Text: "]", Start: offset + start, End: offset + i + 1})
			i++
		case '@':
			tokens = append(tokens, Token{Kind: TokenAt, Text: "@", Start: offset + start, End: offset + i + 1})
			i++
		case ',':
			tokens = append(tokens, Token{Kind: TokenComma, Text: ",", Start: offset + start, End: offset + i + 1})
			i++
		case ';':
			tokens = append(tokens, Token{Kind: TokenSemicolon, Text: ";", Start: offset + start, End: offset + i + 1})
			i++
		case ':':
			if i+1 < n && s[i+1] == '.' {
				tokens = append(tokens, Token{Kind: TokenTrimTrailing, Text: ":.", Start: offset + start, End: offset + i + 2})
				i += 2
			} else {
				tokens = append(tokens, Token{Kind: TokenColon, Text: ":", Start: offset + start, End: offset + i + 1})
				i++
			}
		case '!':
			tokens = append(tokens, Token{Kind: TokenBang, Text: "!", Start: offset + start, End: offset + i + 1})
			i++
		case '=':
			tokens = append(tokens, Token{Kind: TokenEq, Text: "=", Start: offset + start, End: offset + i + 1})
			i++
		case '<':
			switch {
			case i+1 < n && s[i+1] == '=':
				tokens = append(tokens, Token{Kind: TokenLte, Text: "<=", Start: offset + start, End: offset + i + 2})
				i += 2
			case i+1 < n && s[i+1] == '>':
				tokens = append(tokens, Token{Kind: TokenNeq, Text: "<>", Start: offset + start, End: offset + i + 2})
				i += 2
			default:
				tokens = append(tokens, Token{Kind: TokenLt, Text: "<", Start: offset + start, End: offset + i + 1})
				i++
			}
		case '>':
			if i+1 < n && s[i+1] == '=' {
				tokens = append(tokens, Token{Kind: TokenGte, Text: ">=", Start: offset + start, End: offset + i + 2})
				i += 2
			} else {
				tokens = append(tokens, Token{Kind: TokenGt, Text: ">", Start: offset + start, End: offset + i + 1})
				i++
			}
		case '"':
			// String literal with Excel "" escaping.
			i++
			var sb strings.Builder
			closed := false
			for i < n {
				if s[i] == '"' {
					if i+1 < n && s[i+1] == '"' {
						sb.WriteByte('"')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				sb.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("lexer: unterminated string at pos %d", offset+start)
			}
			tokens = append(tokens, Token{Kind: TokenString, Text: sb.String(), Start: offset + start, End: offset + i})
		case '\'':
			// Quoted sheet name: 'Sales ''26'!A1
			i++
			var sb strings.Builder
			closed := false
			for i < n {
				if s[i] == '\'' {
					if i+1 < n && s[i+1] == '\'' {
						sb.WriteByte('\'')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				sb.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("lexer: unterminated sheet quote at pos %d", offset+start)
			}
			tokens = append(tokens, Token{Kind: TokenQuotedSheet, Text: sb.String(), Start: offset + start, End: offset + i})
		case '#':
			if i+1 < n && isAlpha(s[i+1]) {
				i++
				for i < n && (isAlphaNum(s[i]) || s[i] == '/' || s[i] == '!' || s[i] == '?') {
					endChar := s[i] == '!' || s[i] == '?'
					i++
					if endChar {
						break
					}
				}
				tokens = append(tokens, Token{Kind: TokenError, Text: s[start:i], Start: offset + start, End: offset + i})
			} else {
				tokens = append(tokens, Token{Kind: TokenHash, Text: "#", Start: offset + start, End: offset + i + 1})
				i++
			}
		default:
			switch {
			case ch == '.' && i+1 < n && s[i+1] == ':':
				if i+2 < n && s[i+2] == '.' {
					tokens = append(tokens, Token{Kind: TokenTrimBoth, Text: ".:.", Start: offset + start, End: offset + i + 3})
					i += 3
				} else {
					tokens = append(tokens, Token{Kind: TokenTrimLeading, Text: ".:", Start: offset + start, End: offset + i + 2})
					i += 2
				}
			case isDigit(ch) || (ch == '.' && i+1 < n && isDigit(s[i+1])):
				for i < n && isDigit(s[i]) {
					i++
				}
				if i < n && s[i] == '.' && (i+1 >= n || s[i+1] != ':') {
					i++
					for i < n && isDigit(s[i]) {
						i++
					}
				} else if i < n && s[i] == ',' && i+1 < n && isDigit(s[i+1]) && braceDepth == 0 && (hasArgSemicolon || parenDepth == 0) {
					// Support RU/EU decimal comma in formulas (e.g. =A1*1,5 or =ROUND(1,005;2)).
					i++
					for i < n && isDigit(s[i]) {
						i++
					}
				}
				if i < n && (s[i] == 'e' || s[i] == 'E') {
					expPos := i
					i++
					if i < n && (s[i] == '+' || s[i] == '-') {
						i++
					}
					if i < n && isDigit(s[i]) {
						for i < n && isDigit(s[i]) {
							i++
						}
					} else {
						i = expPos
					}
				}
				numText := strings.Replace(s[start:i], ",", ".", 1)
				tokens = append(tokens, Token{Kind: TokenNumber, Text: numText, Start: offset + start, End: offset + i})
			case isIdentStart(ch):
				for i < n && isIdentPart(s[i]) {
					// Do not consume the dot of a trim-range operator (.: or .:.) into a cell/column ref.
					if s[i] == '.' && i+1 < n && s[i+1] == ':' {
						break
					}
					i++
				}
				tokens = append(tokens, Token{Kind: TokenIdent, Text: s[start:i], Start: offset + start, End: offset + i})
			default:
				return nil, fmt.Errorf("lexer: unexpected character %q at pos %d", ch, offset+start)
			}
		}
	}

	tokens = append(tokens, Token{Kind: TokenEOF, Start: offset + n, End: offset + n})
	return tokens, nil
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isAlphaNum(b byte) bool {
	return isAlpha(b) || isDigit(b)
}

func isIdentStart(b byte) bool {
	return isAlpha(b) || b == '_' || b == '$' || b >= 0x80
}

func isIdentPart(b byte) bool {
	return isAlphaNum(b) || b == '_' || b == '$' || b == '.' || b >= 0x80
}
