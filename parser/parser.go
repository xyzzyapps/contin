package parser

import (
	"fmt"
	"strconv"

	"contin/ast"
	"contin/desugar"
	"contin/interp"
	"contin/lexer"
	"contin/macro"
)

type Parser struct {
	lx  *lexer.Lexer
	tok lexer.Token
}

type snap struct {
	i   int
	tok lexer.Token
}

func (p *Parser) mark() snap { return snap{i: p.lx.Tell(), tok: p.tok} }

func (p *Parser) reset(s snap) {
	p.lx.Seek(s.i)
	p.tok = s.tok
}

func init() {
	interp.DefaultCompile = func(src string) (*ast.Program, error) {
		prog, err := Parse(src)
		if err != nil {
			return nil, err
		}
		return desugar.Program(prog), nil
	}
}

func Parse(src string) (*ast.Program, error) {
	expanded, err := macro.ExpandEval(src, evalSyntax)
	if err != nil {
		return nil, err
	}
	return parseKernel(expanded)
}

func parseKernel(src string) (*ast.Program, error) {
	p := &Parser{lx: lexer.New(src)}
	if err := p.next(); err != nil {
		return nil, err
	}
	var body []ast.Stmt
	for p.tok.Kind != lexer.EOF {
		s, err := p.stmt()
		if err != nil {
			return nil, err
		}
		body = append(body, s)
	}
	return &ast.Program{Body: body}, nil
}

func evalSyntax(fnSrc, input string) (string, error) {
	wrap := fmt.Sprintf("(%s)(%s, function(r) { __emit(r); halt(); });", fnSrc, strconv.Quote(input))
	prog, err := parseKernel(wrap)
	if err != nil {
		return "", fmt.Errorf("syntax transformer: %w", err)
	}
	prog = desugar.Program(prog)
	var captured string
	vm := interp.New()
	vm.Plugin(func(h *interp.Host) {
		h.Def("__emit", func(args []interp.Value) interp.Thunk {
			if len(args) > 0 {
				captured = interp.AsStr(args[0])
			}
			k := args[len(args)-1]
			return h.Cont(k, interp.Null{})
		})
	})
	if err := vm.Run(prog); err != nil {
		return "", fmt.Errorf("syntax transformer: %w", err)
	}
	return captured, nil
}

func (p *Parser) next() error {
	t, err := p.lx.Next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func (p *Parser) expect(k lexer.Kind) error {
	if p.tok.Kind != k {
		return fmt.Errorf("pos %d: expected %s, got %s", p.tok.Pos, k, p.tok.Kind)
	}
	return p.next()
}

func (p *Parser) semi() error {
	if p.tok.Kind == lexer.SEMI {
		return p.next()
	}
	return nil
}

func (p *Parser) stmt() (ast.Stmt, error) {
	switch p.tok.Kind {
	case lexer.FUNCTION:
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.IDENT {
			name := p.tok.Lit
			if err := p.next(); err != nil {
				return nil, err
			}
			params, body, err := p.fnRest()
			if err != nil {
				return nil, err
			}
			return &ast.FnDecl{At: pos, Name: name, Params: params, Body: body}, nil
		}
		params, body, err := p.fnRest()
		if err != nil {
			return nil, err
		}
		x, err := p.postfixOn(&ast.FnExpr{At: pos, Params: params, Body: body})
		if err != nil {
			return nil, err
		}
		if err := p.semi(); err != nil {
			return nil, err
		}
		return &ast.ExprStmt{At: pos, X: x}, nil
	case lexer.VAR, lexer.LET, lexer.CONST:
		return p.varStmt()
	case lexer.RETURN:
		return p.returnStmt()
	case lexer.IF:
		return p.ifStmt()
	case lexer.WHILE:
		return p.whileStmt()
	case lexer.FOR:
		return p.forStmt()
	case lexer.AWAIT:
		return p.awaitStmt()
	case lexer.IMPORT:
		return p.importStmt()
	case lexer.EXPORT:
		return p.exportStmt()
	case lexer.LBRACE:
		return p.block()
	default:
		if p.tok.Kind == lexer.IDENT {
			ident := p.tok
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.tok.Kind == lexer.ARROW {
				fn, err := p.finishArrow(ident.Pos, []string{ident.Lit})
				if err != nil {
					return nil, err
				}
				x, err := p.postfixOn(fn)
				if err != nil {
					return nil, err
				}
				x, err = p.pipeOn(x)
				if err != nil {
					return nil, err
				}
				if err := p.semi(); err != nil {
					return nil, err
				}
				return &ast.ExprStmt{At: ident.Pos, X: x}, nil
			}
			x, err := p.postfixOn(&ast.Ident{At: ident.Pos, Name: ident.Lit})
			if err != nil {
				return nil, err
			}
			if p.tok.Kind == lexer.ASSIGN {
				if err := p.next(); err != nil {
					return nil, err
				}
				v, err := p.expr()
				if err != nil {
					return nil, err
				}
				if err := p.semi(); err != nil {
					return nil, err
				}
				return &ast.AssignStmt{At: ident.Pos, Place: x, Value: v}, nil
			}
			x, err = p.pipeOn(x)
			if err != nil {
				return nil, err
			}
			if err := p.semi(); err != nil {
				return nil, err
			}
			return &ast.ExprStmt{At: ident.Pos, X: x}, nil
		}
		e, err := p.expr()
		if err != nil {
			return nil, err
		}
		if err := p.semi(); err != nil {
			return nil, err
		}
		return &ast.ExprStmt{At: e.Pos(), X: e}, nil
	}
}

func (p *Parser) awaitStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	init, err := p.expr()
	if err != nil {
		return nil, err
	}
	if err := p.semi(); err != nil {
		return nil, err
	}
	return &ast.VarStmt{At: pos, Names: []string{"_"}, Bind: true, Init: init}, nil
}

func (p *Parser) importStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	st := &ast.ImportStmt{At: pos}
	if p.tok.Kind == lexer.STRING {
		st.Path = p.tok.Lit
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.IDENT && p.tok.Lit == "as" {
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.tok.Kind != lexer.IDENT {
				return nil, fmt.Errorf("pos %d: expected name after as", p.tok.Pos)
			}
			st.Alias = p.tok.Lit
			if err := p.next(); err != nil {
				return nil, err
			}
		}
		if err := p.semi(); err != nil {
			return nil, err
		}
		return st, nil
	}
	if p.tok.Kind == lexer.STAR {
		st.Star = true
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind != lexer.IDENT || p.tok.Lit != "as" {
			return nil, fmt.Errorf("pos %d: expected as", p.tok.Pos)
		}
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind != lexer.IDENT {
			return nil, fmt.Errorf("pos %d: expected namespace name", p.tok.Pos)
		}
		st.Alias = p.tok.Lit
		if err := p.next(); err != nil {
			return nil, err
		}
	} else if p.tok.Kind == lexer.LBRACE {
		if err := p.next(); err != nil {
			return nil, err
		}
		names, err := p.identList(lexer.RBRACE)
		if err != nil {
			return nil, err
		}
		st.Names = names
		if err := p.expect(lexer.RBRACE); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("pos %d: expected import path or { names }", p.tok.Pos)
	}
	if p.tok.Kind != lexer.IDENT || p.tok.Lit != "from" {
		return nil, fmt.Errorf("pos %d: expected from", p.tok.Pos)
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	if p.tok.Kind != lexer.STRING {
		return nil, fmt.Errorf("pos %d: expected module path string", p.tok.Pos)
	}
	st.Path = p.tok.Lit
	st.FromOK = true
	if err := p.next(); err != nil {
		return nil, err
	}
	if err := p.semi(); err != nil {
		return nil, err
	}
	return st, nil
}

func (p *Parser) exportStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	switch p.tok.Kind {
	case lexer.FUNCTION, lexer.VAR, lexer.LET, lexer.CONST:
		inner, err := p.stmt()
		if err != nil {
			return nil, err
		}
		return &ast.ExportStmt{At: pos, Inner: inner}, nil
	default:
		return nil, fmt.Errorf("pos %d: export requires fn/var/let/const", p.tok.Pos)
	}
}

func (p *Parser) ifStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	name := "if"
	if err := p.next(); err != nil {
		return nil, err
	}
	if err := p.expect(lexer.LPAREN); err != nil {
		return nil, err
	}
	cond, err := p.expr()
	if err != nil {
		return nil, err
	}
	if p.tok.Kind == lexer.COMMA {
		return p.finishKeywordCall(pos, name, cond)
	}
	if err := p.expect(lexer.RPAREN); err != nil {
		return nil, err
	}
	then, err := p.stmt()
	if err != nil {
		return nil, err
	}
	var els ast.Stmt
	if p.tok.Kind == lexer.ELSE {
		if err := p.next(); err != nil {
			return nil, err
		}
		els, err = p.stmt()
		if err != nil {
			return nil, err
		}
	}
	return &ast.IfStmt{At: pos, Cond: cond, Then: then, Else: els}, nil
}

func (p *Parser) whileStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if err := p.expect(lexer.LPAREN); err != nil {
		return nil, err
	}
	cond, err := p.expr()
	if err != nil {
		return nil, err
	}
	if p.tok.Kind == lexer.COMMA {
		return p.finishKeywordCall(pos, "while", cond)
	}
	if err := p.expect(lexer.RPAREN); err != nil {
		return nil, err
	}
	body, err := p.stmt()
	if err != nil {
		return nil, err
	}
	return &ast.WhileStmt{At: pos, Cond: cond, Body: body}, nil
}

func (p *Parser) forStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if err := p.expect(lexer.LPAREN); err != nil {
		return nil, err
	}
	if p.tok.Kind == lexer.IDENT {
		saved := p.mark()
		each := p.tok.Lit
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.OF {
			if err := p.next(); err != nil {
				return nil, err
			}
			iter, err := p.expr()
			if err != nil {
				return nil, err
			}
			if err := p.expect(lexer.RPAREN); err != nil {
				return nil, err
			}
			body, err := p.stmt()
			if err != nil {
				return nil, err
			}
			return &ast.ForStmt{At: pos, Each: each, Iter: iter, Body: body}, nil
		}
		p.reset(saved)
	}
	var init ast.Stmt
	if p.tok.Kind != lexer.SEMI {
		var err error
		init, err = p.stmt()
		if err != nil {
			return nil, err
		}
	} else if err := p.next(); err != nil {
		return nil, err
	}
	var cond ast.Expr
	if p.tok.Kind != lexer.SEMI {
		var err error
		cond, err = p.expr()
		if err != nil {
			return nil, err
		}
	}
	if err := p.expect(lexer.SEMI); err != nil {
		return nil, err
	}
	var step ast.Stmt
	if p.tok.Kind != lexer.RPAREN {
		var err error
		step, err = p.stmt()
		if err != nil {
			return nil, err
		}
	}
	if err := p.expect(lexer.RPAREN); err != nil {
		return nil, err
	}
	body, err := p.stmt()
	if err != nil {
		return nil, err
	}
	return &ast.ForStmt{At: pos, Init: init, Cond: cond, Step: step, Body: body}, nil
}

func (p *Parser) finishKeywordCall(pos int, name string, first ast.Expr) (ast.Stmt, error) {
	args := []ast.Expr{first}
	for p.tok.Kind == lexer.COMMA {
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.RPAREN {
			break
		}
		a, err := p.expr()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
	}
	if err := p.expect(lexer.RPAREN); err != nil {
		return nil, err
	}
	if err := p.semi(); err != nil {
		return nil, err
	}
	return &ast.ExprStmt{At: pos, X: &ast.CallExpr{
		At:     pos,
		Callee: &ast.Ident{At: pos, Name: name},
		Args:   args,
	}}, nil
}

func (p *Parser) fnRest() ([]string, []ast.Stmt, error) {
	if err := p.expect(lexer.LPAREN); err != nil {
		return nil, nil, err
	}
	params, err := p.identList(lexer.RPAREN)
	if err != nil {
		return nil, nil, err
	}
	if err := p.expect(lexer.RPAREN); err != nil {
		return nil, nil, err
	}
	blk, err := p.block()
	if err != nil {
		return nil, nil, err
	}
	return params, blk.(*ast.BlockStmt).Body, nil
}

func (p *Parser) identList(stop lexer.Kind) ([]string, error) {
	var params []string
	for p.tok.Kind != stop {
		if p.tok.Kind != lexer.IDENT {
			return nil, fmt.Errorf("pos %d: expected name", p.tok.Pos)
		}
		params = append(params, p.tok.Lit)
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.COMMA {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		break
	}
	return params, nil
}

func (p *Parser) returnStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if p.tok.Kind == lexer.SEMI || p.tok.Kind == lexer.RBRACE || p.tok.Kind == lexer.EOF {
		if err := p.semi(); err != nil {
			return nil, err
		}
		return &ast.ReturnStmt{At: pos}, nil
	}
	v, err := p.expr()
	if err != nil {
		return nil, err
	}
	if err := p.semi(); err != nil {
		return nil, err
	}
	return &ast.ReturnStmt{At: pos, Value: v}, nil
}

func (p *Parser) varStmt() (ast.Stmt, error) {
	pos := p.tok.Pos
	isConst := p.tok.Kind == lexer.CONST
	if err := p.next(); err != nil {
		return nil, err
	}
	var names []string
	if p.tok.Kind == lexer.LPAREN {
		if err := p.next(); err != nil {
			return nil, err
		}
		var err error
		names, err = p.identList(lexer.RPAREN)
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.RPAREN); err != nil {
			return nil, err
		}
	} else if p.tok.Kind == lexer.IDENT {
		names = []string{p.tok.Lit}
		if err := p.next(); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("pos %d: expected variable name", p.tok.Pos)
	}
	bind := false
	switch p.tok.Kind {
	case lexer.BIND:
		bind = true
		if err := p.next(); err != nil {
			return nil, err
		}
	case lexer.ASSIGN:
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.AWAIT {
			bind = true
			if err := p.next(); err != nil {
				return nil, err
			}
		}
	case lexer.AWAIT:
		bind = true
		if err := p.next(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("pos %d: expected =, <-, or await", p.tok.Pos)
	}
	init, err := p.expr()
	if err != nil {
		return nil, err
	}
	st := &ast.VarStmt{At: pos, Names: names, Bind: bind, Const: isConst, Init: init}
	if bind && p.tok.Kind == lexer.ELSE {
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.LPAREN {
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.tok.Kind != lexer.IDENT {
				return nil, fmt.Errorf("pos %d: expected error parameter", p.tok.Pos)
			}
			st.ElseParam = p.tok.Lit
			if err := p.next(); err != nil {
				return nil, err
			}
			if err := p.expect(lexer.RPAREN); err != nil {
				return nil, err
			}
		} else {
			st.ElseParam = "_err"
		}
		b, err := p.stmt()
		if err != nil {
			return nil, err
		}
		st.ElseBody = flatten(b)
	}
	if err := p.semi(); err != nil {
		return nil, err
	}
	return st, nil
}

func flatten(s ast.Stmt) []ast.Stmt {
	if b, ok := s.(*ast.BlockStmt); ok {
		return b.Body
	}
	return []ast.Stmt{s}
}

func (p *Parser) block() (ast.Stmt, error) {
	pos := p.tok.Pos
	if err := p.expect(lexer.LBRACE); err != nil {
		return nil, err
	}
	var body []ast.Stmt
	for p.tok.Kind != lexer.RBRACE && p.tok.Kind != lexer.EOF {
		s, err := p.stmt()
		if err != nil {
			return nil, err
		}
		body = append(body, s)
	}
	if err := p.expect(lexer.RBRACE); err != nil {
		return nil, err
	}
	return &ast.BlockStmt{At: pos, Body: body}, nil
}

func (p *Parser) expr() (ast.Expr, error) {
	x, err := p.or()
	if err != nil {
		return nil, err
	}
	return p.pipeOn(x)
}

func (p *Parser) pipeOn(left ast.Expr) (ast.Expr, error) {
	for p.tok.Kind == lexer.PIPE {
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.postfix()
		if err != nil {
			return nil, err
		}
		call, ok := right.(*ast.CallExpr)
		if !ok {
			if id, ok := right.(*ast.Ident); ok {
				call = &ast.CallExpr{At: id.At, Callee: id}
			} else {
				return nil, fmt.Errorf("pos %d: pipeline right-hand side must be a call", pos)
			}
		}
		left = &ast.PipeExpr{At: pos, Left: left, Right: call}
	}
	return left, nil
}

func (p *Parser) or() (ast.Expr, error) {
	left, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.tok.Kind == lexer.OR {
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.and()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{At: pos, Op: "||", Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) and() (ast.Expr, error) {
	left, err := p.eq()
	if err != nil {
		return nil, err
	}
	for p.tok.Kind == lexer.AND {
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.eq()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{At: pos, Op: "&&", Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) eq() (ast.Expr, error) {
	left, err := p.rel()
	if err != nil {
		return nil, err
	}
	for p.tok.Kind == lexer.EQ || p.tok.Kind == lexer.NE {
		op := p.tok.Lit
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.rel()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{At: pos, Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) rel() (ast.Expr, error) {
	left, err := p.add()
	if err != nil {
		return nil, err
	}
	for p.tok.Kind == lexer.LT || p.tok.Kind == lexer.GT || p.tok.Kind == lexer.LE || p.tok.Kind == lexer.GE {
		op := p.tok.Lit
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.add()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{At: pos, Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) add() (ast.Expr, error) {
	left, err := p.mul()
	if err != nil {
		return nil, err
	}
	for p.tok.Kind == lexer.PLUS || p.tok.Kind == lexer.MINUS {
		op := p.tok.Lit
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.mul()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{At: pos, Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) mul() (ast.Expr, error) {
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.tok.Kind == lexer.STAR || p.tok.Kind == lexer.SLASH || p.tok.Kind == lexer.PERCENT {
		op := p.tok.Lit
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.unary()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{At: pos, Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) unary() (ast.Expr, error) {
	if p.tok.Kind == lexer.NOT || p.tok.Kind == lexer.MINUS {
		op := p.tok.Lit
		pos := p.tok.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{At: pos, Op: op, X: x}, nil
	}
	return p.postfix()
}

func (p *Parser) postfix() (ast.Expr, error) {
	x, err := p.primary()
	if err != nil {
		return nil, err
	}
	return p.postfixOn(x)
}

func (p *Parser) postfixOn(x ast.Expr) (ast.Expr, error) {
	for {
		switch p.tok.Kind {
		case lexer.LPAREN:
			pos := p.tok.Pos
			if err := p.next(); err != nil {
				return nil, err
			}
			args, err := p.exprList(lexer.RPAREN)
			if err != nil {
				return nil, err
			}
			if err := p.expect(lexer.RPAREN); err != nil {
				return nil, err
			}
			x = &ast.CallExpr{At: pos, Callee: x, Args: args}
		case lexer.LBRACK:
			pos := p.tok.Pos
			if err := p.next(); err != nil {
				return nil, err
			}
			idx, err := p.expr()
			if err != nil {
				return nil, err
			}
			if err := p.expect(lexer.RBRACK); err != nil {
				return nil, err
			}
			x = &ast.IndexExpr{At: pos, X: x, Index: idx}
		case lexer.DOT:
			pos := p.tok.Pos
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.tok.Kind != lexer.IDENT {
				return nil, fmt.Errorf("pos %d: expected property name", p.tok.Pos)
			}
			name := p.tok.Lit
			if err := p.next(); err != nil {
				return nil, err
			}
			x = &ast.MemberExpr{At: pos, X: x, Name: name}
		default:
			return x, nil
		}
	}
}

func (p *Parser) exprList(stop lexer.Kind) ([]ast.Expr, error) {
	var args []ast.Expr
	for p.tok.Kind != stop {
		a, err := p.expr()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
		if p.tok.Kind == lexer.COMMA {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		break
	}
	return args, nil
}

func (p *Parser) primary() (ast.Expr, error) {
	t := p.tok
	switch t.Kind {
	case lexer.IDENT:
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.ARROW {
			return p.finishArrow(t.Pos, []string{t.Lit})
		}
		return &ast.Ident{At: t.Pos, Name: t.Lit}, nil
	case lexer.NUMBER:
		v, err := strconv.ParseFloat(t.Lit, 64)
		if err != nil {
			return nil, fmt.Errorf("pos %d: bad number", t.Pos)
		}
		if err := p.next(); err != nil {
			return nil, err
		}
		return &ast.NumberLit{At: t.Pos, Value: v}, nil
	case lexer.STRING:
		if err := p.next(); err != nil {
			return nil, err
		}
		return &ast.StringLit{At: t.Pos, Value: t.Lit}, nil
	case lexer.TRUE:
		if err := p.next(); err != nil {
			return nil, err
		}
		return &ast.BoolLit{At: t.Pos, Value: true}, nil
	case lexer.FALSE:
		if err := p.next(); err != nil {
			return nil, err
		}
		return &ast.BoolLit{At: t.Pos, Value: false}, nil
	case lexer.NULL:
		if err := p.next(); err != nil {
			return nil, err
		}
		return &ast.NullLit{At: t.Pos}, nil
	case lexer.FUNCTION:
		pos := t.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		params, body, err := p.fnRest()
		if err != nil {
			return nil, err
		}
		return &ast.FnExpr{At: pos, Params: params, Body: body}, nil
	case lexer.LPAREN:
		saved := p.mark()
		if err := p.next(); err != nil {
			return nil, err
		}
		params, ok := p.arrowParams()
		if ok && p.tok.Kind == lexer.RPAREN {
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.tok.Kind == lexer.ARROW {
				return p.finishArrow(t.Pos, params)
			}
		}
		p.reset(saved)
		if err := p.next(); err != nil {
			return nil, err
		}
		e, err := p.expr()
		if err != nil {
			return nil, err
		}
		if p.tok.Kind == lexer.COMMA {
			elems := []ast.Expr{e}
			for p.tok.Kind == lexer.COMMA {
				if err := p.next(); err != nil {
					return nil, err
				}
				if p.tok.Kind == lexer.RPAREN {
					break
				}
				n, err := p.expr()
				if err != nil {
					return nil, err
				}
				elems = append(elems, n)
			}
			if err := p.expect(lexer.RPAREN); err != nil {
				return nil, err
			}
			return &ast.ArrayLit{At: t.Pos, Elems: elems}, nil
		}
		if err := p.expect(lexer.RPAREN); err != nil {
			return nil, err
		}
		return e, nil
	case lexer.LBRACK:
		pos := t.Pos
		if err := p.next(); err != nil {
			return nil, err
		}
		elems, err := p.exprList(lexer.RBRACK)
		if err != nil {
			return nil, err
		}
		if err := p.expect(lexer.RBRACK); err != nil {
			return nil, err
		}
		return &ast.ArrayLit{At: pos, Elems: elems}, nil
	case lexer.LBRACE:
		return p.objectLit()
	default:
		return nil, fmt.Errorf("pos %d: unexpected token %s", t.Pos, t.Kind)
	}
}

func (p *Parser) objectLit() (ast.Expr, error) {
	pos := p.tok.Pos
	if err := p.next(); err != nil {
		return nil, err
	}
	var keys []string
	var vals []ast.Expr
	for p.tok.Kind != lexer.RBRACE {
		var key string
		switch p.tok.Kind {
		case lexer.IDENT, lexer.STRING:
			key = p.tok.Lit
			if err := p.next(); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("pos %d: expected object key", p.tok.Pos)
		}
		if err := p.expect(lexer.COLON); err != nil {
			return nil, err
		}
		v, err := p.expr()
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
		vals = append(vals, v)
		if p.tok.Kind == lexer.COMMA {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		break
	}
	if err := p.expect(lexer.RBRACE); err != nil {
		return nil, err
	}
	return &ast.ObjectLit{At: pos, Keys: keys, Values: vals}, nil
}

func (p *Parser) arrowParams() ([]string, bool) {
	if p.tok.Kind == lexer.RPAREN {
		return nil, true
	}
	var params []string
	for {
		if p.tok.Kind != lexer.IDENT {
			return nil, false
		}
		params = append(params, p.tok.Lit)
		if err := p.next(); err != nil {
			return nil, false
		}
		if p.tok.Kind == lexer.COMMA {
			if err := p.next(); err != nil {
				return nil, false
			}
			continue
		}
		break
	}
	return params, true
}

func (p *Parser) finishArrow(pos int, params []string) (ast.Expr, error) {
	if err := p.expect(lexer.ARROW); err != nil {
		return nil, err
	}
	if p.tok.Kind == lexer.LBRACE {
		blk, err := p.block()
		if err != nil {
			return nil, err
		}
		return &ast.FnExpr{At: pos, Params: params, Body: blk.(*ast.BlockStmt).Body}, nil
	}
	e, err := p.expr()
	if err != nil {
		return nil, err
	}
	if _, ok := e.(*ast.CallExpr); ok {
		return &ast.FnExpr{At: pos, Params: params, Body: []ast.Stmt{&ast.ExprStmt{At: e.Pos(), X: e}}}, nil
	}
	return &ast.FnExpr{At: pos, Params: params, Body: []ast.Stmt{&ast.ReturnStmt{At: pos, Value: e}}}, nil
}
