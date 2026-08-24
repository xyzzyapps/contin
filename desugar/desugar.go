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
	return &ast.Program{Body: block(p.Body, nil)}
}

func block(stmts []ast.Stmt, after []ast.Stmt) []ast.Stmt {
	if len(stmts) == 0 {
		return after
	}
	s := stmts[0]
	rest := stmts[1:]
	switch n := s.(type) {
	case *ast.FnDecl:
		n.Body = block(n.Body, nil)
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
		n.Value = lowerPure(n.Value)
		return append([]ast.Stmt{n}, block(rest, after)...)
	case *ast.IfStmt:
		tail := block(rest, after)
		thenB := block(n.Then, clone(tail))
		elseB := block(n.Else, clone(tail))
		return []ast.Stmt{&ast.IfStmt{At: n.At, Cond: lowerPure(n.Cond), Then: thenB, Else: elseB}}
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
	if t, ok := c.Args[1].(*ast.FnExpr); ok {
		t.Body = block(t.Body, clone(tail))
	}
	if len(c.Args) >= 3 {
		if e, ok := c.Args[2].(*ast.FnExpr); ok {
			e.Body = block(e.Body, clone(tail))
		}
	}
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
	case "==":
		return "eq"
	case "!=":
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

func isPure(e ast.Expr) bool {
	switch n := e.(type) {
	case *ast.Ident, *ast.NumberLit, *ast.StringLit, *ast.BoolLit, *ast.NullLit, *ast.FnExpr:
		return true
	case *ast.ArrayLit:
		for _, el := range n.Elems {
			if !isPure(el) {
				return false
			}
		}
		return true
	case *ast.ObjectLit:
		for _, v := range n.Values {
			if !isPure(v) {
				return false
			}
		}
		return true
	case *ast.BinaryExpr:
		return isPure(n.Left) && isPure(n.Right)
	case *ast.UnaryExpr:
		return isPure(n.X)
	case *ast.IndexExpr:
		return isPure(n.X) && isPure(n.Index)
	case *ast.MemberExpr:
		return isPure(n.X)
	default:
		return false
	}
}

func lowerPure(e ast.Expr) ast.Expr {
	if e == nil {
		return e
	}
	switch n := e.(type) {
	case *ast.FnExpr:
		n.Body = block(n.Body, nil)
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
