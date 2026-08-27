package lexer

import (
	"fmt"
	"unicode"
	"unicode/utf8"
)

type Kind int

const (
	EOF Kind = iota
	IDENT
	NUMBER
	STRING
	FUNCTION
	VAR
	LET
	CONST
	RETURN
	IF
	ELSE
	WHILE
	FOR
	OF
	AWAIT
	IMPORT
	EXPORT
	TRUE
	FALSE
	NULL
	LPAREN
	RPAREN
	LBRACE
	RBRACE
	LBRACK
	RBRACK
	COMMA
	SEMI
	DOT
	COLON
	ASSIGN
	ARROW
	BIND
	PIPE
	PLUS
	MINUS
	STAR
	SLASH
	PERCENT
	EQ
	NE
	LT
	GT
	LE
	GE
	NOT
	AND
	OR
)

var kindNames = map[Kind]string{
	EOF: "EOF", IDENT: "ident", NUMBER: "number", STRING: "string",
	FUNCTION: "function", VAR: "var", LET: "let", CONST: "const", RETURN: "return",
	IF: "if", ELSE: "else", WHILE: "while", FOR: "for", OF: "of", AWAIT: "await",
	IMPORT: "import", EXPORT: "export",
	TRUE: "true", FALSE: "false", NULL: "null",
	LPAREN: "(", RPAREN: ")", LBRACE: "{", RBRACE: "}",
	LBRACK: "[", RBRACK: "]", COMMA: ",", SEMI: ";", DOT: ".", COLON: ":",
	ASSIGN: "=", ARROW: "=>", BIND: "<-", PIPE: "|>", PLUS: "+", MINUS: "-", STAR: "*",
	SLASH: "/", PERCENT: "%", EQ: "==", NE: "!=", LT: "<", GT: ">",
	LE: "<=", GE: ">=", NOT: "!", AND: "&&", OR: "||",
}

func (k Kind) String() string {
	if s, ok := kindNames[k]; ok {
		return s
	}
	return fmt.Sprintf("kind(%d)", k)
}

type Token struct {
	Kind Kind
	Lit  string
	Pos  int
}

var keywords = map[string]Kind{
	"function": FUNCTION,
	"fn":       FUNCTION,
	"var":      VAR,
	"let":      LET,
	"const":    CONST,
	"return":   RETURN,
	"if":       IF,
	"else":     ELSE,
	"while":    WHILE,
	"for":      FOR,
	"of":       OF,
	"await":    AWAIT,
	"import":   IMPORT,
	"export":   EXPORT,
	"true":     TRUE,
	"false":    FALSE,
	"null":     NULL,
}

type Lexer struct {
	src string
	i   int
}

func New(src string) *Lexer { return &Lexer{src: src} }

func (l *Lexer) Tell() int  { return l.i }
func (l *Lexer) Seek(i int) { l.i = i }

func (l *Lexer) Next() (Token, error) {
	l.skip()
	if l.i >= len(l.src) {
		return Token{Kind: EOF, Pos: l.i}, nil
	}
	pos := l.i
	r, w := utf8.DecodeRuneInString(l.src[l.i:])

	switch r {
	case '(':
		l.i += w
		return Token{LPAREN, "(", pos}, nil
	case ')':
		l.i += w
		return Token{RPAREN, ")", pos}, nil
	case '{':
		l.i += w
		return Token{LBRACE, "{", pos}, nil
	case '}':
		l.i += w
		return Token{RBRACE, "}", pos}, nil
	case '[':
		l.i += w
		return Token{LBRACK, "[", pos}, nil
	case ']':
		l.i += w
		return Token{RBRACK, "]", pos}, nil
	case ',':
		l.i += w
		return Token{COMMA, ",", pos}, nil
	case ';':
		l.i += w
		return Token{SEMI, ";", pos}, nil
	case '.':
		l.i += w
		return Token{DOT, ".", pos}, nil
	case ':':
		l.i += w
		return Token{COLON, ":", pos}, nil
	case '+':
		l.i += w
		return Token{PLUS, "+", pos}, nil
	case '*':
		l.i += w
		return Token{STAR, "*", pos}, nil
	case '%':
		l.i += w
		return Token{PERCENT, "%", pos}, nil
	case '"':
		return l.string(pos)
	}

	if r == '-' {
		l.i += w
		return Token{MINUS, "-", pos}, nil
	}
	if r == '/' {
		if l.peek() == '/' {
			l.lineComment()
			return l.Next()
		}
		if l.peek() == '*' {
			if err := l.blockComment(); err != nil {
				return Token{}, err
			}
			return l.Next()
		}
		l.i += w
		return Token{SLASH, "/", pos}, nil
	}
	if r == '<' {
		if l.peek() == '-' {
			l.i += 2
			return Token{BIND, "<-", pos}, nil
		}
		if l.peek() == '=' {
			l.i += 2
			return Token{LE, "<=", pos}, nil
		}
		l.i += w
		return Token{LT, "<", pos}, nil
	}
	if r == '>' {
		if l.peek() == '=' {
			l.i += 2
			return Token{GE, ">=", pos}, nil
		}
		l.i += w
		return Token{GT, ">", pos}, nil
	}
	if r == '=' {
		if l.peek() == '=' {
			if l.i+2 < len(l.src) && l.src[l.i+2] == '=' {
				l.i += 3
				return Token{EQ, "===", pos}, nil
			}
			l.i += 2
			return Token{EQ, "==", pos}, nil
		}
		if l.peek() == '>' {
			l.i += 2
			return Token{ARROW, "=>", pos}, nil
		}
		l.i += w
		return Token{ASSIGN, "=", pos}, nil
	}
	if r == '!' {
		if l.peek() == '=' {
			if l.i+2 < len(l.src) && l.src[l.i+2] == '=' {
				l.i += 3
				return Token{NE, "!==", pos}, nil
			}
			l.i += 2
			return Token{NE, "!=", pos}, nil
		}
		l.i += w
		return Token{NOT, "!", pos}, nil
	}
	if r == '&' && l.peek() == '&' {
		l.i += 2
		return Token{AND, "&&", pos}, nil
	}
	if r == '|' {
		if l.peek() == '|' {
			l.i += 2
			return Token{OR, "||", pos}, nil
		}
		if l.peek() == '>' {
			l.i += 2
			return Token{PIPE, "|>", pos}, nil
		}
		return Token{}, fmt.Errorf("pos %d: unexpected %q", pos, r)
	}

	if unicode.IsLetter(r) || r == '_' {
		return l.ident(pos)
	}
	if unicode.IsDigit(r) {
		return l.number(pos)
	}
	return Token{}, fmt.Errorf("pos %d: unexpected character %q", pos, r)
}

func (l *Lexer) skip() {
	for l.i < len(l.src) {
		r, w := utf8.DecodeRuneInString(l.src[l.i:])
		if unicode.IsSpace(r) {
			l.i += w
			continue
		}
		break
	}
}

func (l *Lexer) peek() byte {
	if l.i+1 >= len(l.src) {
		return 0
	}
	return l.src[l.i+1]
}

func (l *Lexer) lineComment() {
	l.i += 2
	for l.i < len(l.src) && l.src[l.i] != '\n' {
		l.i++
	}
}

func (l *Lexer) blockComment() error {
	l.i += 2
	for l.i+1 < len(l.src) {
		if l.src[l.i] == '*' && l.src[l.i+1] == '/' {
			l.i += 2
			return nil
		}
		l.i++
	}
	return fmt.Errorf("unterminated block comment")
}

func (l *Lexer) ident(pos int) (Token, error) {
	start := l.i
	for l.i < len(l.src) {
		r, w := utf8.DecodeRuneInString(l.src[l.i:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			l.i += w
			continue
		}
		break
	}
	lit := l.src[start:l.i]
	if k, ok := keywords[lit]; ok {
		return Token{Kind: k, Lit: lit, Pos: pos}, nil
	}
	return Token{Kind: IDENT, Lit: lit, Pos: pos}, nil
}

func (l *Lexer) number(pos int) (Token, error) {
	start := l.i
	for l.i < len(l.src) && l.src[l.i] >= '0' && l.src[l.i] <= '9' {
		l.i++
	}
	if l.i < len(l.src) && l.src[l.i] == '.' {
		l.i++
		for l.i < len(l.src) && l.src[l.i] >= '0' && l.src[l.i] <= '9' {
			l.i++
		}
	}
	return Token{Kind: NUMBER, Lit: l.src[start:l.i], Pos: pos}, nil
}

func (l *Lexer) string(pos int) (Token, error) {
	l.i++
	var b []byte
	for l.i < len(l.src) {
		c := l.src[l.i]
		if c == '"' {
			l.i++
			return Token{Kind: STRING, Lit: string(b), Pos: pos}, nil
		}
		if c == '\\' {
			l.i++
			if l.i >= len(l.src) {
				return Token{}, fmt.Errorf("pos %d: unterminated string", pos)
			}
			switch l.src[l.i] {
			case 'n':
				b = append(b, '\n')
			case 't':
				b = append(b, '\t')
			case '"':
				b = append(b, '"')
			case '\\':
				b = append(b, '\\')
			default:
				b = append(b, l.src[l.i])
			}
			l.i++
			continue
		}
		b = append(b, c)
		l.i++
	}
	return Token{}, fmt.Errorf("pos %d: unterminated string", pos)
}
