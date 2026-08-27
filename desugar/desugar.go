package desugar

import (
	"fmt"

	"contin/ast"
)

var gensym int

func fresh(prefix string) string {
	gensym++
	return fmt.Sprintf("_%s%d", prefix, gensym)
}

func ident(at int, name string) *ast.Ident {
	return &ast.Ident{At: at, Name: name}
}

func fn(at int, params []string, body []ast.Stmt) *ast.FnExpr {
	return &ast.FnExpr{At: at, Params: params, Body: body}
}

func stmtCall(e ast.Expr) ast.Stmt {
	return &ast.ExprStmt{At: e.Pos(), X: e}
}

func Program(p *ast.Program) *ast.Program {
	gensym = 0
	return &ast.Program{Body: block(p.Body, nil)}
}

func sugarFn(params []string, body []ast.Stmt) ([]string, []ast.Stmt) {
	if hasReturn(body) {
		var kname string
		params, kname = ensureK(params)
		body = rewriteReturns(body, kname)
	}
	return params, block(body, nil)
}

func ensureK(params []string) ([]string, string) {
	for _, p := range params {
		if p == "k" {
			return params, "k"
		}
	}
	return append(append([]string{}, params...), "k"), "k"
}

func hasReturn(stmts []ast.Stmt) bool {
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.BlockStmt:
			if hasReturn(n.Body) {
				return true
			}
		case *ast.VarStmt:
			if hasReturn(n.ElseBody) {
				return true
			}
		case *ast.FnDecl:
			// nested function owns its own returns
		case *ast.ExportStmt:
			if hasReturn([]ast.Stmt{n.Inner}) {
				return true
			}
		case *ast.IfStmt:
			if hasReturn(flattenStmt(n.Then)) || hasReturn(flattenStmt(n.Else)) {
				return true
			}
		case *ast.WhileStmt:
			if hasReturn(flattenStmt(n.Body)) {
				return true
			}
		case *ast.ForStmt:
			if hasReturn(flattenStmt(n.Init)) || hasReturn(flattenStmt(n.Step)) || hasReturn(flattenStmt(n.Body)) {
				return true
			}
		}
	}
	return false
}

func flattenStmt(s ast.Stmt) []ast.Stmt {
	if s == nil {
		return nil
	}
	if b, ok := s.(*ast.BlockStmt); ok {
		return b.Body
	}
	return []ast.Stmt{s}
}

func rewriteReturns(stmts []ast.Stmt, kname string) []ast.Stmt {
	var out []ast.Stmt
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.ReturnStmt:
			out = append(out, returnToStmts(n, kname)...)
		case *ast.BlockStmt:
			n.Body = rewriteReturns(n.Body, kname)
			out = append(out, n)
		case *ast.VarStmt:
			if n.ElseBody != nil {
				n.ElseBody = rewriteReturns(n.ElseBody, kname)
			}
			out = append(out, n)
		case *ast.IfStmt:
			n.Then = rewriteStmt(n.Then, kname)
			n.Else = rewriteStmt(n.Else, kname)
			out = append(out, n)
		case *ast.WhileStmt:
			n.Body = rewriteStmt(n.Body, kname)
			out = append(out, n)
		case *ast.ForStmt:
			n.Init = rewriteStmt(n.Init, kname)
			n.Step = rewriteStmt(n.Step, kname)
			n.Body = rewriteStmt(n.Body, kname)
			out = append(out, n)
		case *ast.ExportStmt:
			n.Inner = rewriteStmt(n.Inner, kname)
			out = append(out, n)
		default:
			out = append(out, n)
		}
	}
	return out
}

func rewriteStmt(s ast.Stmt, kname string) ast.Stmt {
	if s == nil {
		return nil
	}
	rewritten := rewriteReturns([]ast.Stmt{s}, kname)
	if len(rewritten) == 1 {
		return rewritten[0]
	}
	return &ast.BlockStmt{Body: rewritten}
}

func armDone(body []ast.Stmt) bool {
	if len(body) == 0 {
		return false
	}
	switch n := body[len(body)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		c, ok := n.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		id, ok := c.Callee.(*ast.Ident)
		return ok && id.Name == "k"
	case *ast.IfStmt:
		return armDone(flattenStmt(n.Then)) && n.Else != nil && armDone(flattenStmt(n.Else))
	case *ast.BlockStmt:
		return armDone(n.Body)
	default:
		return false
	}
}

func returnToStmts(n *ast.ReturnStmt, kname string) []ast.Stmt {
	at := n.At
	if n.Value == nil {
		return []ast.Stmt{stmtCall(&ast.CallExpr{
			At:     at,
			Callee: ident(at, kname),
			Args:   []ast.Expr{&ast.NullLit{At: at}},
		})}
	}
	switch v := n.Value.(type) {
	case *ast.CallExpr:
		args := make([]ast.Expr, len(v.Args)+1)
		copy(args, v.Args)
		args[len(v.Args)] = ident(at, kname)
		return []ast.Stmt{stmtCall(&ast.CallExpr{At: v.At, Callee: v.Callee, Args: args})}
	case *ast.PipeExpr:
		tmp := fresh("r")
		return lowerPipe(v, []string{tmp}, []ast.Stmt{stmtCall(&ast.CallExpr{
			At:     at,
			Callee: ident(at, kname),
			Args:   []ast.Expr{ident(at, tmp)},
		})}, "", nil)
	default:
		return []ast.Stmt{stmtCall(&ast.CallExpr{
			At:     at,
			Callee: ident(at, kname),
			Args:   []ast.Expr{n.Value},
		})}
	}
}

func block(stmts []ast.Stmt, after []ast.Stmt) []ast.Stmt {
	if len(stmts) == 0 {
		return after
	}
	s := stmts[0]
	rest := stmts[1:]
	switch n := s.(type) {
	case *ast.FnDecl:
		n.Params, n.Body = sugarFn(n.Params, n.Body)
		return append([]ast.Stmt{n}, block(rest, after)...)
	case *ast.ExportStmt:
		inner := block([]ast.Stmt{n.Inner}, nil)
		if len(inner) == 0 {
			return block(rest, after)
		}
		n.Inner = inner[0]
		if len(inner) > 1 {
			return append(append([]ast.Stmt{n}, inner[1:]...), block(rest, after)...)
		}
		return append([]ast.Stmt{n}, block(rest, after)...)
	case *ast.ImportStmt:
		return append([]ast.Stmt{n}, block(rest, after)...)
	case *ast.BlockStmt:
		return block(append(append([]ast.Stmt{}, n.Body...), rest...), after)
	case *ast.VarStmt:
		if !n.Bind {
			n.Init = lowerPure(n.Init)
			return append([]ast.Stmt{n}, block(rest, after)...)
		}
		return lowerBind(n, block(rest, after))
	case *ast.AssignStmt:
		n.Place = lowerPure(n.Place)
		n.Value = lowerPure(n.Value)
		return append([]ast.Stmt{n}, block(rest, after)...)
	case *ast.IfStmt:
		thenFn := fn(n.At, nil, flattenStmt(n.Then))
		elseBody := flattenStmt(n.Else)
		elseFn := fn(n.At, nil, elseBody)
		c := &ast.CallExpr{
			At:     n.At,
			Callee: ident(n.At, "if"),
			Args:   []ast.Expr{n.Cond, thenFn, elseFn},
		}
		return block(append([]ast.Stmt{stmtCall(c)}, rest...), after)
	case *ast.WhileStmt:
		ck := fresh("ck")
		test := fn(n.At, []string{ck}, []ast.Stmt{stmtCall(&ast.CallExpr{
			At:     n.At,
			Callee: ident(n.At, ck),
			Args:   []ast.Expr{n.Cond},
		})})
		done := fresh("done")
		bodyStmts := flattenStmt(n.Body)
		doneCall := stmtCall(&ast.CallExpr{At: n.At, Callee: ident(n.At, done)})
		var wrapped []ast.Stmt
		if armDone(bodyStmts) {
			wrapped = block(bodyStmts, nil)
		} else {
			wrapped = block(bodyStmts, []ast.Stmt{doneCall})
		}
		bodyFn := fn(n.At, []string{done}, wrapped)
		c := &ast.CallExpr{
			At:     n.At,
			Callee: ident(n.At, "while"),
			Args:   []ast.Expr{test, bodyFn},
		}
		return block(append([]ast.Stmt{stmtCall(c)}, rest...), after)
	case *ast.ForStmt:
		if n.Each != "" {
			nxt := "next"
			bodyStmts := flattenStmt(n.Body)
			nextCall := stmtCall(&ast.CallExpr{At: n.At, Callee: ident(n.At, nxt)})
			var wrapped []ast.Stmt
			if armDone(bodyStmts) {
				wrapped = block(bodyStmts, nil)
			} else {
				wrapped = block(bodyStmts, []ast.Stmt{nextCall})
			}
			bodyFn := fn(n.At, []string{n.Each, nxt}, wrapped)
			c := &ast.CallExpr{
				At:     n.At,
				Callee: ident(n.At, "foreach"),
				Args:   []ast.Expr{n.Iter, bodyFn},
			}
			return block(append([]ast.Stmt{stmtCall(c)}, rest...), after)
		}
		cond := n.Cond
		if cond == nil {
			cond = &ast.BoolLit{At: n.At, Value: true}
		}
		loopBody := flattenStmt(n.Body)
		if n.Step != nil {
			loopBody = append(append([]ast.Stmt{}, loopBody...), n.Step)
		}
		seq := []ast.Stmt{&ast.WhileStmt{At: n.At, Cond: cond, Body: &ast.BlockStmt{At: n.At, Body: loopBody}}}
		if n.Init != nil {
			seq = append([]ast.Stmt{n.Init}, seq...)
		}
		return block(append(seq, rest...), after)
	case *ast.ExprStmt:
		if c, ok := n.X.(*ast.CallExpr); ok {
			if id, ok := c.Callee.(*ast.Ident); ok && id.Name == "if" && (len(rest) > 0 || len(after) > 0) {
				tail := block(rest, after)
				spliceRest(c, tail)
				return []ast.Stmt{stmtCall(lowerPure(c).(*ast.CallExpr))}
			}
		}
		if len(rest) == 0 && len(after) == 0 {
			return []ast.Stmt{tailCall(n.X)}
		}
		if _, ok := n.X.(*ast.CallExpr); ok {
			dummy := fresh("d")
			return bindCall(n.X, []string{dummy}, block(rest, after), "", nil)
		}
		return append([]ast.Stmt{&ast.ExprStmt{At: n.At, X: lowerPure(n.X)}}, block(rest, after)...)
	default:
		return append([]ast.Stmt{s}, block(rest, after)...)
	}
}

func spliceRest(c *ast.CallExpr, tail []ast.Stmt) {
	if len(c.Args) < 2 {
		return
	}
	c.Args[1] = wrapIfArm(c.Args[1], tail)
	if len(c.Args) >= 3 {
		c.Args[2] = wrapIfArm(c.Args[2], tail)
	}
}

func wrapIfArm(e ast.Expr, tail []ast.Stmt) ast.Expr {
	if t, ok := e.(*ast.FnExpr); ok {
		if armDone(t.Body) {
			t.Body = block(t.Body, nil)
		} else {
			t.Body = block(t.Body, clone(tail))
		}
		return t
	}
	cont := fn(e.Pos(), nil, block(nil, clone(tail)))
	call := &ast.CallExpr{At: e.Pos(), Callee: e, Args: []ast.Expr{cont}}
	return fn(e.Pos(), nil, []ast.Stmt{stmtCall(call)})
}

func clone(s []ast.Stmt) []ast.Stmt {
	out := make([]ast.Stmt, len(s))
	copy(out, s)
	return out
}

func lowerBind(n *ast.VarStmt, contBody []ast.Stmt) []ast.Stmt {
	names := n.Names
	if len(names) == 0 {
		names = []string{fresh("v")}
	}
	if p, ok := n.Init.(*ast.PipeExpr); ok {
		return lowerPipe(p, names, contBody, n.ElseParam, n.ElseBody)
	}
	return bindCall(n.Init, names, contBody, n.ElseParam, n.ElseBody)
}

func bindCall(e ast.Expr, names []string, body []ast.Stmt, elseParam string, elseBody []ast.Stmt) []ast.Stmt {
	callE := asCall(e)
	okFn := fn(e.Pos(), names, body)
	args := make([]ast.Expr, 0, len(callE.Args)+2)
	for _, a := range callE.Args {
		args = append(args, lowerPure(a))
	}
	args = append(args, okFn)
	if elseBody != nil {
		if elseParam == "" {
			elseParam = fresh("e")
		}
		args = append(args, fn(e.Pos(), []string{elseParam}, block(elseBody, nil)))
	}
	return []ast.Stmt{stmtCall(&ast.CallExpr{
		At:     callE.At,
		Callee: lowerPure(callE.Callee),
		Args:   args,
	})}
}

func lowerPipe(e *ast.PipeExpr, names []string, body []ast.Stmt, elseParam string, elseBody []ast.Stmt) []ast.Stmt {
	chain := flattenPipe(e)
	seed := chain[0]
	var calls []*ast.CallExpr
	for i := 1; i < len(chain); i++ {
		c, ok := chain[i].(*ast.CallExpr)
		if !ok {
			c = asCall(chain[i])
		}
		calls = append(calls, c)
	}
	if len(calls) == 0 {
		return bindCall(seed, names, body, elseParam, elseBody)
	}
	var build func(int, ast.Expr) []ast.Stmt
	build = func(i int, input ast.Expr) []ast.Stmt {
		c := calls[i]
		args := []ast.Expr{lowerPure(input)}
		for _, a := range c.Args {
			args = append(args, lowerPure(a))
		}
		if i == len(calls)-1 {
			args = append(args, fn(c.At, names, body))
			if elseBody != nil {
				ep := elseParam
				if ep == "" {
					ep = fresh("e")
				}
				args = append(args, fn(c.At, []string{ep}, block(elseBody, nil)))
			}
			return []ast.Stmt{stmtCall(&ast.CallExpr{At: c.At, Callee: lowerPure(c.Callee), Args: args})}
		}
		tmp := fresh("p")
		next := build(i+1, ident(c.At, tmp))
		args = append(args, fn(c.At, []string{tmp}, next))
		return []ast.Stmt{stmtCall(&ast.CallExpr{At: c.At, Callee: lowerPure(c.Callee), Args: args})}
	}
	return build(0, seed)
}

func flattenPipe(e ast.Expr) []ast.Expr {
	if p, ok := e.(*ast.PipeExpr); ok {
		return append(flattenPipe(p.Left), p.Right)
	}
	return []ast.Expr{e}
}

func tailCall(e ast.Expr) ast.Stmt {
	if c, ok := e.(*ast.CallExpr); ok {
		args := make([]ast.Expr, len(c.Args))
		for i, a := range c.Args {
			args[i] = lowerPure(a)
		}
		return stmtCall(&ast.CallExpr{At: c.At, Callee: lowerPure(c.Callee), Args: args})
	}
	return &ast.ExprStmt{At: e.Pos(), X: lowerPure(e)}
}

func asCall(e ast.Expr) *ast.CallExpr {
	if c, ok := e.(*ast.CallExpr); ok {
		return c
	}
	if b, ok := e.(*ast.BinaryExpr); ok {
		return &ast.CallExpr{At: b.At, Callee: ident(b.At, opBuiltin(b.Op)), Args: []ast.Expr{b.Left, b.Right}}
	}
	if u, ok := e.(*ast.UnaryExpr); ok {
		name := "neg"
		if u.Op == "!" {
			name = "not"
		}
		return &ast.CallExpr{At: u.At, Callee: ident(u.At, name), Args: []ast.Expr{u.X}}
	}
	return &ast.CallExpr{At: e.Pos(), Callee: ident(e.Pos(), "id"), Args: []ast.Expr{e}}
}

func opBuiltin(op string) string {
	switch op {
	case "+":
		return "add"
	case "-":
		return "sub"
	case "*":
		return "mul"
	case "/":
		return "div"
	case "%":
		return "mod"
	case "==", "===":
		return "eq"
	case "!=", "!==":
		return "ne"
	case "<":
		return "lt"
	case ">":
		return "gt"
	case "<=":
		return "le"
	case ">=":
		return "ge"
	case "&&":
		return "and"
	case "||":
		return "or"
	default:
		return "id"
	}
}

func lowerPure(e ast.Expr) ast.Expr {
	if e == nil {
		return e
	}
	switch n := e.(type) {
	case *ast.FnExpr:
		n.Params, n.Body = sugarFn(n.Params, n.Body)
		return n
	case *ast.ArrayLit:
		for i, el := range n.Elems {
			n.Elems[i] = lowerPure(el)
		}
		return n
	case *ast.ObjectLit:
		for i, v := range n.Values {
			n.Values[i] = lowerPure(v)
		}
		return n
	case *ast.BinaryExpr:
		n.Left, n.Right = lowerPure(n.Left), lowerPure(n.Right)
		return n
	case *ast.UnaryExpr:
		n.X = lowerPure(n.X)
		return n
	case *ast.IndexExpr:
		n.X, n.Index = lowerPure(n.X), lowerPure(n.Index)
		return n
	case *ast.MemberExpr:
		n.X = lowerPure(n.X)
		return n
	case *ast.CallExpr:
		n.Callee = lowerPure(n.Callee)
		for i, a := range n.Args {
			n.Args[i] = lowerPure(a)
		}
		return n
	default:
		return e
	}
}
