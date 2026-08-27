// Package macro implements Sweet.js-style rule macros inside Contin.
// Expansion runs on the token stream before the kernel parser.
package macro

import (
	_ "embed"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed prelude.cont
var preludeSrc string

type tok struct {
	kind string
	lit  string
	cls  string
	open string
	clsE string
	inner []tok
}

type rule struct {
	pattern  []tok
	template []tok
}

type macdef struct {
	rules []rule
	fnSrc string // Sweet.js syntax m = function(ctx, k) { k("…"); }
	infix bool
}

var hygienicN int

// EvalSyntax runs a compile-time transformer. fnSrc is a Contin function
// expression (ctx, k) => k(sourceString). input is the consumed argument text.
type EvalSyntax func(fnSrc, input string) (string, error)

type env struct {
	bind map[string][]tok
	reps map[string][]env
}

func newEnv() env {
	return env{bind: map[string][]tok{}, reps: map[string][]env{}}
}

func (e env) clone() env {
	out := newEnv()
	for k, v := range e.bind {
		out.bind[k] = cloneToks(v)
	}
	for k, v := range e.reps {
		cp := make([]env, len(v))
		for i := range v {
			cp[i] = v[i].clone()
		}
		out.reps[k] = cp
	}
	return out
}

func mergeEnv(dst *env, src env) {
	for k, v := range src.bind {
		dst.bind[k] = v
	}
	for k, v := range src.reps {
		dst.reps[k] = v
	}
}

// Expand applies macro definitions in src and returns Contin source.
func Expand(src string) (string, error) {
	return ExpandEval(src, nil)
}

// ExpandEval is Expand with optional procedural syntax transformers.
func ExpandEval(src string, eval EvalSyntax) (string, error) {
	hygienicN = 0
	macros := map[string]*macdef{}
	ops := map[string]*macdef{}
	preToks, err := tokenize(preludeSrc)
	if err != nil {
		return "", fmt.Errorf("prelude: %w", err)
	}
	preM, preOps, _, err := parseMacros(preToks)
	if err != nil {
		return "", fmt.Errorf("prelude: %w", err)
	}
	for k, v := range preM {
		macros[k] = v
	}
	for k, v := range preOps {
		ops[k] = v
	}
	toks, err := tokenize(src)
	if err != nil {
		return "", err
	}
	userM, userOps, body, err := parseMacros(toks)
	if err != nil {
		return "", err
	}
	for k, v := range userM {
		macros[k] = v
	}
	for k, v := range userOps {
		ops[k] = v
	}
	out, err := expandToks(body, macros, ops, eval, 0)
	if err != nil {
		return "", err
	}
	return stringify(out), nil
}

func tokenize(src string) ([]tok, error) {
	var toks []tok
	i := 0
	n := len(src)
	for i < n {
		r, w := utf8.DecodeRuneInString(src[i:])
		if unicode.IsSpace(r) {
			i += w
			continue
		}
		if r == '/' && i+1 < n && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if r == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 >= n {
				return nil, fmt.Errorf("unterminated block comment")
			}
			i += 2
			continue
		}
		start := i
		if r == '"' {
			i++
			var b strings.Builder
			for i < n {
				c := src[i]
				if c == '"' {
					i++
					toks = append(toks, tok{kind: "STRING", lit: b.String()})
					break
				}
				if c == '\\' {
					i++
					if i >= n {
						return nil, fmt.Errorf("unterminated string")
					}
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case '"':
						b.WriteByte('"')
					case '\\':
						b.WriteByte('\\')
					default:
						b.WriteByte(src[i])
					}
					i++
					continue
				}
				b.WriteByte(c)
				i++
			}
			continue
		}
		if r == '$' {
			i++
			for i < n {
				rr, ww := utf8.DecodeRuneInString(src[i:])
				if unicode.IsLetter(rr) || unicode.IsDigit(rr) || rr == '_' {
					i += ww
					continue
				}
				break
			}
			name := src[start+1 : i]
			cls := ""
			if i < n && src[i] == ':' {
				i++
				cs := i
				for i < n {
					rr, ww := utf8.DecodeRuneInString(src[i:])
					if unicode.IsLetter(rr) || unicode.IsDigit(rr) || rr == '_' {
						i += ww
						continue
					}
					break
				}
				cls = src[cs:i]
			}
			toks = append(toks, tok{kind: "PVAR", lit: name, cls: cls})
			continue
		}
		if strings.HasPrefix(src[i:], "...") {
			toks = append(toks, tok{kind: "ELLIPSIS", lit: "..."})
			i += 3
			continue
		}
		if i+2 < n {
			three := src[i : i+3]
			if three == "===" || three == "!==" {
				toks = append(toks, tok{kind: "OP", lit: three})
				i += 3
				continue
			}
		}
		if r == '#' {
			toks = append(toks, tok{kind: "OP", lit: "#"})
			i++
			continue
		}
		if i+1 < n {
			two := src[i : i+2]
			switch two {
			case "=>", "<-", "|>", "==", "!=", "<=", ">=", "&&", "||":
				toks = append(toks, tok{kind: "OP", lit: two})
				i += 2
				continue
			}
		}
		switch r {
		case '(':
			toks = append(toks, tok{kind: "LPAREN", lit: "("})
			i++
			continue
		case ')':
			toks = append(toks, tok{kind: "RPAREN", lit: ")"})
			i++
			continue
		case '{':
			toks = append(toks, tok{kind: "LBRACE", lit: "{"})
			i++
			continue
		case '}':
			toks = append(toks, tok{kind: "RBRACE", lit: "}"})
			i++
			continue
		case '[':
			toks = append(toks, tok{kind: "LBRACK", lit: "["})
			i++
			continue
		case ']':
			toks = append(toks, tok{kind: "RBRACK", lit: "]"})
			i++
			continue
		case ',':
			toks = append(toks, tok{kind: "COMMA", lit: ","})
			i++
			continue
		case ';':
			toks = append(toks, tok{kind: "SEMI", lit: ";"})
			i++
			continue
		case '.':
			toks = append(toks, tok{kind: "DOT", lit: "."})
			i++
			continue
		case ':':
			toks = append(toks, tok{kind: "COLON", lit: ":"})
			i++
			continue
		}
		if strings.ContainsRune("+-*/%<>=!|&", r) {
			toks = append(toks, tok{kind: "OP", lit: string(r)})
			i++
			continue
		}
		if unicode.IsDigit(r) {
			for i < n && (src[i] >= '0' && src[i] <= '9' || src[i] == '.') {
				i++
			}
			toks = append(toks, tok{kind: "NUMBER", lit: src[start:i]})
			continue
		}
		if unicode.IsLetter(r) || r == '_' {
			for i < n {
				rr, ww := utf8.DecodeRuneInString(src[i:])
				if unicode.IsLetter(rr) || unicode.IsDigit(rr) || rr == '_' {
					i += ww
					continue
				}
				break
			}
			toks = append(toks, tok{kind: "IDENT", lit: src[start:i]})
			continue
		}
		return nil, fmt.Errorf("pos %d: unexpected %q", start, r)
	}
	return toks, nil
}

func closeOf(open string) string {
	switch open {
	case "LPAREN":
		return "RPAREN"
	case "LBRACE":
		return "RBRACE"
	case "LBRACK":
		return "RBRACK"
	}
	return ""
}

func openLit(k string) string {
	switch k {
	case "LPAREN":
		return "("
	case "LBRACE":
		return "{"
	case "LBRACK":
		return "["
	}
	return ""
}

func closeLit(k string) string {
	switch k {
	case "RPAREN":
		return ")"
	case "RBRACE":
		return "}"
	case "RBRACK":
		return "]"
	}
	return ""
}

func takeGroup(toks []tok, i int) (group tok, next int, ok bool) {
	if i >= len(toks) {
		return tok{}, i, false
	}
	open := toks[i].kind
	cl := closeOf(open)
	if cl == "" {
		return tok{}, i, false
	}
	inner := []tok{}
	depth := 1
	i++
	for i < len(toks) && depth > 0 {
		if toks[i].kind == open {
			depth++
		} else if toks[i].kind == cl {
			depth--
			if depth == 0 {
				break
			}
		}
		inner = append(inner, toks[i])
		i++
	}
	return tok{kind: "GROUP", open: open, clsE: cl, inner: inner}, i + 1, true
}

func stringify(toks []tok) string {
	var b strings.Builder
	for _, t := range toks {
		piece := t.lit
		if t.kind == "GROUP" {
			piece = openLit(t.open) + stringify(t.inner) + closeLit(t.clsE)
		}
		if t.kind == "STRING" {
			piece = `"` + escape(t.lit) + `"`
		}
		if t.kind != "STRING" && t.kind != "GROUP" && t.lit != "" {
			piece = t.lit
		}
		out := b.String()
		needSpace := len(out) > 0 && !strings.HasSuffix(out, "(") && !strings.HasSuffix(out, "[") &&
			!strings.HasSuffix(out, "{") && !strings.HasSuffix(out, " ") &&
			!strings.HasPrefix(piece, ")") && !strings.HasPrefix(piece, "]") &&
			!strings.HasPrefix(piece, ",") && !strings.HasPrefix(piece, ";") &&
			!strings.HasPrefix(piece, ".") && !strings.HasPrefix(piece, "(") &&
			!strings.HasPrefix(piece, "[")
		if len(out) > 0 {
			last, _ := utf8.DecodeLastRuneInString(out)
			first, _ := utf8.DecodeRuneInString(piece)
			if unicode.IsLetter(last) || unicode.IsDigit(last) || last == '_' {
				if unicode.IsLetter(first) || unicode.IsDigit(first) || first == '_' {
					needSpace = true
				}
			}
		}
		if needSpace && !strings.HasPrefix(piece, "{") {
			b.WriteByte(' ')
		}
		if strings.HasPrefix(piece, "{") && len(out) > 0 && !strings.HasSuffix(out, " ") && !strings.HasSuffix(out, "(") {
			b.WriteByte(' ')
		}
		b.WriteString(piece)
	}
	return b.String()
}

func escape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\t", `\t`)
	return s
}

func cloneToks(t []tok) []tok {
	out := make([]tok, len(t))
	for i, x := range t {
		y := x
		if len(x.inner) > 0 {
			y.inner = cloneToks(x.inner)
		}
		out[i] = y
	}
	return out
}

func exprStop(t tok, depth int, first bool) bool {
	if depth != 0 || first {
		return false
	}
	switch t.kind {
	case "COMMA", "SEMI", "RPAREN", "RBRACE", "RBRACK":
		return true
	}
	if t.kind == "IDENT" && t.lit == "else" {
		return true
	}
	return false
}

func takeExpr(toks []tok, i int) (got []tok, next int, ok bool) {
	return takeExprStop(toks, i, exprStop)
}

func takeExprStop(toks []tok, i int, stop func(tok, int, bool) bool) ([]tok, int, bool) {
	if i >= len(toks) {
		return nil, i, false
	}
	start := i
	depth := 0
	first := true
	for i < len(toks) {
		t := toks[i]
		if stop(t, depth, first) {
			return toks[start:i], i, true
		}
		switch t.kind {
		case "LPAREN", "LBRACE", "LBRACK":
			depth++
		case "RPAREN", "RBRACE", "RBRACK":
			if depth == 0 {
				return toks[start:i], i, i > start
			}
			depth--
		}
		first = false
		i++
	}
	if i == start {
		return nil, start, false
	}
	return toks[start:i], i, true
}

func matchOne(p tok, toks []tok, ti int, e env) (env, int, bool) {
	if p.kind == "PVAR" {
		if ti >= len(toks) {
			return e, ti, false
		}
		switch p.cls {
		case "ident":
			if toks[ti].kind != "IDENT" {
				return e, ti, false
			}
			e.bind[p.lit] = []tok{toks[ti]}
			return e, ti + 1, true
		case "lit":
			if toks[ti].kind != "NUMBER" && toks[ti].kind != "STRING" {
				return e, ti, false
			}
			e.bind[p.lit] = []tok{toks[ti]}
			return e, ti + 1, true
		case "expr":
			got, next, ok := takeExpr(toks, ti)
			if !ok {
				return e, ti, false
			}
			e.bind[p.lit] = got
			return e, next, true
		}
		if toks[ti].kind == "LPAREN" || toks[ti].kind == "LBRACE" || toks[ti].kind == "LBRACK" {
			g, next, ok := takeGroup(toks, ti)
			if !ok {
				return e, ti, false
			}
			e.bind[p.lit] = []tok{g}
			return e, next, true
		}
		e.bind[p.lit] = []tok{toks[ti]}
		return e, ti + 1, true
	}
	if ti >= len(toks) {
		return e, ti, false
	}
	if p.kind == toks[ti].kind && (p.lit == "" || p.lit == toks[ti].lit) {
		return e, ti + 1, true
	}
	return e, ti, false
}

func matchPatAt(pat []tok, pi int, toks []tok, ti int, e env) (env, int, bool) {
	for pi < len(pat) {
		p := pat[pi]
		if pi+1 < len(pat) && pat[pi+1].kind == "ELLIPSIS" {
			var repeated []env
			for {
				one := newEnv()
				_, next, ok := matchPatAt([]tok{p}, 0, toks, ti, one)
				if !ok {
					break
				}
				repeated = append(repeated, one)
				ti = next
				if p.kind == "PVAR" && p.cls == "ident" && ti < len(toks) && toks[ti].kind == "COMMA" {
					ti++
				}
			}
			if p.kind == "PVAR" {
				e.reps[p.lit] = repeated
			}
			pi += 2
			continue
		}
		if p.kind == "LBRACE" || p.kind == "LPAREN" || p.kind == "LBRACK" {
			g, next, ok := takeGroup(toks, ti)
			if !ok || g.open != p.kind {
				return e, ti, false
			}
			cl := closeOf(p.kind)
			end := pi + 1
			depth := 1
			for end < len(pat) && depth > 0 {
				if pat[end].kind == p.kind {
					depth++
				}
				if pat[end].kind == cl {
					depth--
					if depth == 0 {
						break
					}
				}
				if depth > 0 {
					end++
				}
			}
			innerPat := pat[pi+1 : end]
			ie, inext, ok := matchPatAt(innerPat, 0, g.inner, 0, e)
			if !ok {
				return e, ti, false
			}
			_ = inext
			e = ie
			ti = next
			pi = end + 1
			continue
		}
		ne, next, ok := matchOne(p, toks, ti, e)
		if !ok {
			return e, ti, false
		}
		e = ne
		ti = next
		pi++
	}
	return e, ti, true
}

func hygienize(template []tok) []tok {
	t := cloneToks(template)
	intro := map[string]string{}
	bindIntro := func(name string) {
		if name == "" {
			return
		}
		if _, ok := intro[name]; ok {
			return
		}
		hygienicN++
		intro[name] = fmt.Sprintf("%s__h%d", name, hygienicN)
	}
	for i := 0; i < len(t); i++ {
		if t[i].kind != "IDENT" {
			continue
		}
		switch t[i].lit {
		case "let", "var", "const":
			if i+1 < len(t) && t[i+1].kind == "IDENT" {
				bindIntro(t[i+1].lit)
			}
		case "fn", "function":
			j := i + 1
			if j < len(t) && t[j].kind == "IDENT" {
				bindIntro(t[j].lit)
				j++
			}
			if j < len(t) && t[j].kind == "LPAREN" {
				j++
				for j < len(t) && t[j].kind != "RPAREN" {
					if t[j].kind == "IDENT" {
						bindIntro(t[j].lit)
					}
					j++
				}
			}
		}
	}
	if len(intro) == 0 {
		return t
	}
	for i := range t {
		if t[i].kind == "IDENT" {
			if n, ok := intro[t[i].lit]; ok {
				t[i].lit = n
			}
		}
	}
	return t
}

func subst(template []tok, e env) []tok {
	var out []tok
	for i := 0; i < len(template); i++ {
		t := template[i]
		if t.kind == "PVAR" && i+1 < len(template) && template[i+1].kind == "ELLIPSIS" {
			reps := e.reps[t.lit]
			for _, re := range reps {
				out = append(out, subst([]tok{{kind: "PVAR", lit: t.lit, cls: t.cls}}, re)...)
			}
			i++
			continue
		}
		if t.kind == "PVAR" {
			if b, ok := e.bind[t.lit]; ok {
				out = append(out, cloneToks(b)...)
			} else {
				out = append(out, t)
			}
			continue
		}
		out = append(out, t)
	}
	return out
}

func parseMacros(toks []tok) (map[string]*macdef, map[string]*macdef, []tok, error) {
	macros := map[string]*macdef{}
	ops := map[string]*macdef{}
	var body []tok
	i := 0
	for i < len(toks) {
		if toks[i].kind == "IDENT" && toks[i].lit == "operator" && i+1 < len(toks) {
			i++
			name := toks[i].lit
			i++
			if i < len(toks) && toks[i].kind == "IDENT" && (toks[i].lit == "left" || toks[i].lit == "right") {
				i++
			}
			if i >= len(toks) || toks[i].kind != "LBRACE" {
				return nil, nil, nil, fmt.Errorf("operator %s: expected {", name)
			}
			g, next, ok := takeGroup(toks, i)
			if !ok {
				return nil, nil, nil, fmt.Errorf("operator %s: unclosed {", name)
			}
			rs, err := parseRules(g.inner)
			if err != nil {
				return nil, nil, nil, err
			}
			ops[name] = &macdef{rules: rs, infix: true}
			i = next
			continue
		}
		if toks[i].kind == "IDENT" && (toks[i].lit == "macro" || toks[i].lit == "syntax") && i+1 < len(toks) && toks[i+1].kind == "IDENT" {
			name := toks[i+1].lit
			i += 2
			if i < len(toks) && toks[i].kind == "OP" && toks[i].lit == "=" {
				i++
				fnToks, next, ok := takeFunctionExpr(toks, i)
				if !ok {
					return nil, nil, nil, fmt.Errorf("syntax %s: expected function", name)
				}
				if next < len(toks) && toks[next].kind == "SEMI" {
					next++
				}
				macros[name] = &macdef{fnSrc: stringify(fnToks)}
				i = next
				continue
			}
			if i >= len(toks) || toks[i].kind != "LBRACE" {
				return nil, nil, nil, fmt.Errorf("macro %s: expected {", name)
			}
			g, next, ok := takeGroup(toks, i)
			if !ok {
				return nil, nil, nil, fmt.Errorf("macro %s: unclosed {", name)
			}
			rs, err := parseRules(g.inner)
			if err != nil {
				return nil, nil, nil, err
			}
			macros[name] = &macdef{rules: rs}
			i = next
			continue
		}
		body = append(body, toks[i])
		i++
	}
	return macros, ops, body, nil
}

func takeFunctionExpr(toks []tok, i int) ([]tok, int, bool) {
	if i >= len(toks) || toks[i].kind != "IDENT" {
		return nil, i, false
	}
	if toks[i].lit != "function" && toks[i].lit != "fn" {
		return nil, i, false
	}
	start := i
	i++
	if i < len(toks) && toks[i].kind == "IDENT" {
		i++
	}
	if i >= len(toks) || toks[i].kind != "LPAREN" {
		return nil, start, false
	}
	_, i, ok := takeGroup(toks, i)
	if !ok {
		return nil, start, false
	}
	if i >= len(toks) || toks[i].kind != "LBRACE" {
		return nil, start, false
	}
	_, i, ok = takeGroup(toks, i)
	if !ok {
		return nil, start, false
	}
	return toks[start:i], i, true
}

func parseRules(toks []tok) ([]rule, error) {
	var rules []rule
	i := 0
	for i < len(toks) {
		if !(toks[i].kind == "IDENT" && (toks[i].lit == "rule" || toks[i].lit == "case")) {
			i++
			continue
		}
		i++
		if i < len(toks) && toks[i].kind == "OP" && toks[i].lit == "#" {
			i++
		}
		if i >= len(toks) || toks[i].kind != "LBRACE" {
			return nil, fmt.Errorf("rule: expected { pattern }")
		}
		patG, next, ok := takeGroup(toks, i)
		if !ok {
			return nil, fmt.Errorf("rule: unclosed pattern")
		}
		i = next
		if i >= len(toks) || toks[i].kind != "OP" || toks[i].lit != "=>" {
			return nil, fmt.Errorf("rule: expected =>")
		}
		i++
		if i < len(toks) && toks[i].kind == "OP" && toks[i].lit == "#" {
			i++
		}
		if i >= len(toks) || toks[i].kind != "LBRACE" {
			return nil, fmt.Errorf("rule: expected { template }")
		}
		tmplG, next2, ok := takeGroup(toks, i)
		if !ok {
			return nil, fmt.Errorf("rule: unclosed template")
		}
		i = next2
		rules = append(rules, rule{pattern: patG.inner, template: tmplG.inner})
	}
	return rules, nil
}

func expandToks(toks []tok, macros, ops map[string]*macdef, eval EvalSyntax, depth int) ([]tok, error) {
	if depth > 32 {
		return nil, fmt.Errorf("macro expansion too deep")
	}
	var out []tok
	i := 0
	for i < len(toks) {
		t := toks[i]
		if t.kind == "IDENT" {
			if def, ok := macros[t.lit]; ok {
				if def.fnSrc != "" {
					if eval == nil {
						return nil, fmt.Errorf("syntax %s: procedural transformer requires compile-time eval", t.lit)
					}
					arg, next := takeCallArgs(toks, i+1)
					srcOut, err := eval(def.fnSrc, stringify(arg))
					if err != nil {
						return nil, err
					}
					more, err := tokenize(srcOut)
					if err != nil {
						return nil, err
					}
					exp, err := expandToks(more, macros, ops, eval, depth+1)
					if err != nil {
						return nil, err
					}
					out = append(out, exp...)
					i = next
					continue
				}
				matched := false
				for _, r := range def.rules {
					e, next, ok := matchPatAt(r.pattern, 0, toks, i+1, newEnv())
					if !ok {
						continue
					}
					filled := subst(hygienize(r.template), e)
					exp, err := expandToks(filled, macros, ops, eval, depth+1)
					if err != nil {
						return nil, err
					}
					out = append(out, exp...)
					i = next
					if i < len(toks) && toks[i].kind == "SEMI" {
						i++
					}
					matched = true
					break
				}
				if matched {
					continue
				}
			}
		}
		if t.kind == "LPAREN" || t.kind == "LBRACE" || t.kind == "LBRACK" {
			g, next, ok := takeGroup(toks, i)
			if ok {
				inner, err := expandToks(g.inner, macros, ops, eval, depth)
				if err != nil {
					return nil, err
				}
				out = append(out, tok{kind: g.open, lit: openLit(g.open)})
				out = append(out, inner...)
				out = append(out, tok{kind: g.clsE, lit: closeLit(g.clsE)})
				i = next
				continue
			}
		}
		out = append(out, t)
		i++
	}
	out = rewriteArrows(out)
	out = rewriteOps(out, ops)
	return out, nil
}

func splitLeft(out []tok) (head, left []tok) {
	if len(out) == 0 {
		return nil, nil
	}
	depth := 0
	for i := len(out) - 1; i >= 0; i-- {
		t := out[i]
		switch t.kind {
		case "RPAREN", "RBRACE", "RBRACK":
			depth++
		case "LPAREN", "LBRACE", "LBRACK":
			if depth == 0 {
				return out[:i+1], out[i+1:]
			}
			depth--
		}
		if depth != 0 {
			continue
		}
		if t.kind == "COMMA" || t.kind == "SEMI" || t.kind == "COLON" {
			return out[:i+1], out[i+1:]
		}
		if t.kind == "OP" && (t.lit == "=" || t.lit == "<-" || t.lit == "=>" || t.lit == "&&" || t.lit == "||") {
			return out[:i+1], out[i+1:]
		}
		if t.kind == "IDENT" && (t.lit == "return" || t.lit == "var" || t.lit == "let" || t.lit == "const" || t.lit == "if" || t.lit == "while" || t.lit == "for" || t.lit == "fn" || t.lit == "function") {
			return out[:i+1], out[i+1:]
		}
	}
	return nil, out
}

func paramsFromLeft(left []tok) []tok {
	if len(left) == 1 && left[0].kind == "IDENT" {
		return []tok{{kind: "LPAREN", lit: "("}, left[0], {kind: "RPAREN", lit: ")"}}
	}
	return left
}

func rewriteArrows(toks []tok) []tok {
	var out []tok
	i := 0
	for i < len(toks) {
		if toks[i].kind == "OP" && toks[i].lit == "=>" {
			head, left := splitLeft(out)
			left = cloneToks(left)
			out = append([]tok{}, head...)
			params := paramsFromLeft(left)
			i++
			var body []tok
			if i < len(toks) && toks[i].kind == "LBRACE" {
				g, next, ok := takeGroup(toks, i)
				if ok {
					body = rewriteArrows(g.inner)
					i = next
				}
			} else {
				expr, next, ok := takeExpr(toks, i)
				if ok {
					expr = rewriteArrows(expr)
					body = append([]tok{{kind: "IDENT", lit: "return"}}, expr...)
					body = append(body, tok{kind: "SEMI", lit: ";"})
					i = next
				}
			}
			out = append(out, tok{kind: "IDENT", lit: "function"})
			out = append(out, params...)
			out = append(out, tok{kind: "LBRACE", lit: "{"})
			out = append(out, body...)
			out = append(out, tok{kind: "RBRACE", lit: "}"})
			continue
		}
		out = append(out, toks[i])
		i++
	}
	return out
}

func rewriteOps(toks []tok, ops map[string]*macdef) []tok {
	if len(ops) == 0 {
		return toks
	}
	for hop := 0; hop < 64; hop++ {
		next, did := rewriteOpsOnce(toks, ops)
		if !did {
			return next
		}
		toks = next
	}
	return toks
}

func rewriteOpsOnce(toks []tok, ops map[string]*macdef) ([]tok, bool) {
	var out []tok
	i := 0
	did := false
	for i < len(toks) {
		if !did && toks[i].kind == "OP" {
			if def, ok := ops[toks[i].lit]; ok && len(def.rules) > 0 {
				head, left := splitLeft(out)
				if len(left) > 0 {
					e := newEnv()
					e.bind["left"] = cloneToks(left)
					opLit := toks[i].lit
					right, rnext, rok := takeExprStop(toks, i+1, func(t tok, depth int, first bool) bool {
						if exprStop(t, depth, first) {
							return true
						}
						if depth == 0 && !first && t.kind == "OP" {
							if t.lit == opLit || t.lit == "&&" || t.lit == "||" || ops[t.lit] != nil {
								return true
							}
						}
						return false
					})
					if rok && len(def.rules[0].pattern) == 1 && def.rules[0].pattern[0].kind == "PVAR" {
						pv := def.rules[0].pattern[0]
						e.bind[pv.lit] = cloneToks(right)
						e.bind["left"] = cloneToks(left)
						out = append([]tok{}, head...)
						out = append(out, subst(def.rules[0].template, e)...)
						i = rnext
						did = true
						continue
					}
					ne, next, ok := matchPatAt(def.rules[0].pattern, 0, toks, i+1, e)
					if ok {
						out = append([]tok{}, head...)
						out = append(out, subst(def.rules[0].template, ne)...)
						i = next
						did = true
						continue
					}
				}
			}
		}
		out = append(out, toks[i])
		i++
	}
	return out, did
}

func takeCallArgs(toks []tok, i int) ([]tok, int) {
	if i < len(toks) && (toks[i].kind == "LPAREN" || toks[i].kind == "LBRACE") {
		g, next, ok := takeGroup(toks, i)
		if ok {
			if next < len(toks) && toks[next].kind == "SEMI" {
				next++
			}
			return []tok{g}, next
		}
	}
	start := i
	depth := 0
	for i < len(toks) {
		switch toks[i].kind {
		case "LPAREN", "LBRACE", "LBRACK":
			depth++
		case "RPAREN", "RBRACE", "RBRACK":
			if depth == 0 {
				return toks[start:i], i
			}
			depth--
		case "SEMI":
			if depth == 0 {
				return toks[start:i], i + 1
			}
		}
		i++
	}
	return toks[start:i], i
}
