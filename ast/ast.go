package ast

type Node interface {
	Pos() int
}

type Program struct {
	Body []Stmt
}

func (p *Program) Pos() int { return 0 }

type Stmt interface {
	Node
	stmt()
}

type Expr interface {
	Node
	expr()
}

type FnDecl struct {
	At     int
	Name   string
	Params []string
	Body   []Stmt
}

func (n *FnDecl) Pos() int { return n.At }
func (*FnDecl) stmt()      {}

type VarStmt struct {
	At        int
	Names     []string
	Bind      bool
	Const     bool
	Init      Expr
	ElseParam string
	ElseBody  []Stmt
}

func (n *VarStmt) Pos() int { return n.At }
func (*VarStmt) stmt()      {}

type ExprStmt struct {
	At int
	X  Expr
}

func (n *ExprStmt) Pos() int { return n.At }
func (*ExprStmt) stmt()      {}

type BlockStmt struct {
	At   int
	Body []Stmt
}

func (n *BlockStmt) Pos() int { return n.At }
func (*BlockStmt) stmt()      {}

type AssignStmt struct {
	At    int
	Place Expr // ident, member, or index
	Value Expr
}

func (n *AssignStmt) Pos() int { return n.At }
func (*AssignStmt) stmt()      {}

type ReturnStmt struct {
	At    int
	Value Expr // nil means return;
}

func (n *ReturnStmt) Pos() int { return n.At }
func (*ReturnStmt) stmt()      {}

type IfStmt struct {
	At   int
	Cond Expr
	Then Stmt
	Else Stmt // nil if omitted
}

func (n *IfStmt) Pos() int { return n.At }
func (*IfStmt) stmt()      {}

type WhileStmt struct {
	At   int
	Cond Expr
	Body Stmt
}

func (n *WhileStmt) Pos() int { return n.At }
func (*WhileStmt) stmt()      {}

type ForStmt struct {
	At   int
	Each string // for (x of iter)
	Iter Expr
	Init Stmt // c-style; may be nil
	Cond Expr // nil → true
	Step Stmt // may be nil
	Body Stmt
}

func (n *ForStmt) Pos() int { return n.At }
func (*ForStmt) stmt()      {}

type ImportStmt struct {
	At     int
	Path   string
	Names  []string // empty + !Alias + !Star → all exports
	Alias  string   // import "p" as m  /  import * as m from "p"
	Star   bool
	FromOK bool // import { a } from "p"
}

func (n *ImportStmt) Pos() int { return n.At }
func (*ImportStmt) stmt()      {}

type ExportStmt struct {
	At    int
	Inner Stmt // FnDecl or VarStmt
}

func (n *ExportStmt) Pos() int { return n.At }
func (*ExportStmt) stmt()      {}

type Ident struct {
	At   int
	Name string
}

func (n *Ident) Pos() int { return n.At }
func (*Ident) expr()      {}

type NumberLit struct {
	At    int
	Value float64
}

func (n *NumberLit) Pos() int { return n.At }
func (*NumberLit) expr()      {}

type StringLit struct {
	At    int
	Value string
}

func (n *StringLit) Pos() int { return n.At }
func (*StringLit) expr()      {}

type BoolLit struct {
	At    int
	Value bool
}

func (n *BoolLit) Pos() int { return n.At }
func (*BoolLit) expr()      {}

type NullLit struct {
	At int
}

func (n *NullLit) Pos() int { return n.At }
func (*NullLit) expr()      {}

type FnExpr struct {
	At     int
	Params []string
	Body   []Stmt
}

func (n *FnExpr) Pos() int { return n.At }
func (*FnExpr) expr()      {}

type CallExpr struct {
	At     int
	Callee Expr
	Args   []Expr
}

func (n *CallExpr) Pos() int { return n.At }
func (*CallExpr) expr()      {}

type BinaryExpr struct {
	At    int
	Op    string
	Left  Expr
	Right Expr
}

func (n *BinaryExpr) Pos() int { return n.At }
func (*BinaryExpr) expr()      {}

type UnaryExpr struct {
	At int
	Op string
	X  Expr
}

func (n *UnaryExpr) Pos() int { return n.At }
func (*UnaryExpr) expr()      {}

type ArrayLit struct {
	At    int
	Elems []Expr
}

func (n *ArrayLit) Pos() int { return n.At }
func (*ArrayLit) expr()      {}

type ObjectLit struct {
	At     int
	Keys   []string
	Values []Expr
}

func (n *ObjectLit) Pos() int { return n.At }
func (*ObjectLit) expr()      {}

type IndexExpr struct {
	At    int
	X     Expr
	Index Expr
}

func (n *IndexExpr) Pos() int { return n.At }
func (*IndexExpr) expr()      {}

type MemberExpr struct {
	At   int
	X    Expr
	Name string
}

func (n *MemberExpr) Pos() int { return n.At }
func (*MemberExpr) expr()      {}

type PipeExpr struct {
	At    int
	Left  Expr
	Right *CallExpr
}

func (n *PipeExpr) Pos() int { return n.At }
func (*PipeExpr) expr()      {}
