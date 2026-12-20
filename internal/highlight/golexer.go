package highlight

import (
	"go/scanner"
	"go/token"
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// goFastLexer implements chroma.Lexer using Go's standard go/scanner so that
// large Go files (5,000+ lines) tokenize in a few milliseconds while emitting
// standard chroma.TokenType values styled by the active chroma.Style.
type goFastLexer struct {
	config *chroma.Config
}

func newGoFastLexer(base chroma.Lexer) chroma.Lexer {
	return &goFastLexer{config: base.Config()}
}

func (l *goFastLexer) Config() *chroma.Config { return l.config }
func (l *goFastLexer) SetRegistry(*chroma.LexerRegistry) chroma.Lexer {
	return l
}
func (l *goFastLexer) SetAnalyser(func(string) float32) chroma.Lexer {
	return l
}
func (l *goFastLexer) AnalyseText(string) float32 { return 0 }

var goBuiltinTypes = map[string]struct{}{
	"any": {}, "bool": {}, "byte": {}, "comparable": {},
	"complex64": {}, "complex128": {}, "error": {},
	"float32": {}, "float64": {},
	"int": {}, "int8": {}, "int16": {}, "int32": {}, "int64": {},
	"rune": {}, "string": {},
	"uint": {}, "uint8": {}, "uint16": {}, "uint32": {}, "uint64": {}, "uintptr": {},
}

var goBuiltinFuncs = map[string]struct{}{
	"append": {}, "cap": {}, "clear": {}, "close": {}, "complex": {},
	"copy": {}, "delete": {}, "imag": {}, "len": {}, "make": {},
	"max": {}, "min": {}, "new": {}, "panic": {}, "print": {},
	"println": {}, "real": {}, "recover": {},
}

var goBuiltinConsts = map[string]struct{}{
	"true": {}, "false": {}, "iota": {}, "nil": {},
}

func (l *goFastLexer) Tokenise(_ *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	fset := token.NewFileSet()
	src := []byte(text)
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, scanner.ScanComments)

	base := file.Base()
	n := len(text)
	posIdx := 0
	pendingType := chroma.None
	pendingVal := ""
	hasPending := false
	eof := false

	return func() chroma.Token {
		if hasPending {
			hasPending = false
			return chroma.Token{Type: pendingType, Value: pendingVal}
		}
		if eof {
			return chroma.EOF
		}

		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				eof = true
				if posIdx < n {
					rest := text[posIdx:]
					posIdx = n
					return chroma.Token{Type: chroma.Text, Value: rest}
				}
				return chroma.EOF
			}

			off := int(pos) - base
			if off < posIdx {
				off = posIdx
			}
			if off > n {
				off = n
			}

			// Determine exact byte length in source.
			var val string
			if tok == token.SEMICOLON && lit == "\n" {
				// Synthetic newline semicolon inserted by go/scanner; keep scanning
				// so the newline is preserved in the whitespace gap before the next token.
				continue
			}
			if lit != "" {
				end := off + len(lit)
				if end > n {
					end = n
				}
				val = text[off:end]
			} else {
				sym := tok.String()
				end := off + len(sym)
				if end > n {
					end = n
				}
				val = text[off:end]
			}

			tt := mapGoToken(tok, val)
			if off > posIdx {
				gap := text[posIdx:off]
				posIdx = off + len(val)
				pendingType = tt
				pendingVal = val
				hasPending = true
				return chroma.Token{Type: chroma.Text, Value: gap}
			}

			posIdx = off + len(val)
			return chroma.Token{Type: tt, Value: val}
		}
	}, nil
}

func mapGoToken(tok token.Token, val string) chroma.TokenType {
	switch tok {
	case token.COMMENT:
		if strings.HasPrefix(val, "/*") {
			return chroma.CommentMultiline
		}
		return chroma.CommentSingle

	case token.IDENT:
		if _, ok := goBuiltinConsts[val]; ok {
			return chroma.KeywordConstant
		}
		if _, ok := goBuiltinTypes[val]; ok {
			return chroma.KeywordType
		}
		if _, ok := goBuiltinFuncs[val]; ok {
			return chroma.NameBuiltin
		}
		return chroma.NameOther

	case token.INT:
		return chroma.LiteralNumberInteger
	case token.FLOAT:
		return chroma.LiteralNumberFloat
	case token.IMAG:
		return chroma.LiteralNumber
	case token.CHAR:
		return chroma.LiteralStringChar
	case token.STRING:
		return chroma.LiteralString

	case token.PACKAGE, token.IMPORT:
		return chroma.KeywordNamespace
	case token.FUNC, token.TYPE, token.VAR, token.CONST, token.STRUCT, token.INTERFACE, token.MAP, token.CHAN:
		return chroma.KeywordDeclaration
	case token.BREAK, token.CASE, token.CONTINUE, token.DEFAULT, token.DEFER,
		token.ELSE, token.FALLTHROUGH, token.FOR, token.GO, token.GOTO,
		token.IF, token.RANGE, token.RETURN, token.SELECT, token.SWITCH:
		return chroma.Keyword

	case token.ADD, token.SUB, token.MUL, token.QUO, token.REM,
		token.AND, token.OR, token.XOR, token.SHL, token.SHR, token.AND_NOT,
		token.ADD_ASSIGN, token.SUB_ASSIGN, token.MUL_ASSIGN, token.QUO_ASSIGN, token.REM_ASSIGN,
		token.AND_ASSIGN, token.OR_ASSIGN, token.XOR_ASSIGN, token.SHL_ASSIGN, token.SHR_ASSIGN, token.AND_NOT_ASSIGN,
		token.LAND, token.LOR, token.ARROW, token.INC, token.DEC,
		token.EQL, token.LSS, token.GTR, token.ASSIGN, token.NOT,
		token.NEQ, token.LEQ, token.GEQ, token.DEFINE, token.ELLIPSIS, token.TILDE:
		return chroma.Operator

	case token.LPAREN, token.LBRACK, token.LBRACE, token.COMMA, token.PERIOD,
		token.RPAREN, token.RBRACK, token.RBRACE, token.SEMICOLON, token.COLON:
		return chroma.Punctuation

	default:
		return chroma.Text
	}
}
