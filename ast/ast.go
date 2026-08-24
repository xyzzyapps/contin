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

type GeneratorDecl struct {
	At     int
	Name   string
	Params []string
	Body   []Stmt
}

func (n *GeneratorDecl) Pos() int { return n.At }
func (*GeneratorDecl) stmt()      {}

type VarStmt struct {
	At        int
	Names     []string
	Bind      bool
	Init      Expr
	ElseParam string
	ElseBody  []Stmt
}

func (n *VarStmt) Pos() int { return n.At }
func (*VarStmt) stmt()      {}

type UsingStmt struct {
	At   int
	Name string
	Init Expr
}

func (n *UsingStmt) Pos() int { return n.At }
func (*UsingStmt) stmt()      {}

type ExprStmt struct {
	At int
	X  Expr
}

func (n *ExprStmt) Pos() int { return n.At }
func (*ExprStmt) stmt()      {}

type IfStmt struct {
	At   int
	Cond Expr
	Then []Stmt
	Else []Stmt
}

func (n *IfStmt) Pos() int { return n.At }
func (*IfStmt) stmt()      {}

type WhileStmt struct {
	At   int
	Cond Expr
	Body []Stmt
}

func (n *WhileStmt) Pos() int { return n.At }
func (*WhileStmt) stmt()      {}

type BlockStmt struct {
	At   int
	Body []Stmt
}

func (n *BlockStmt) Pos() int { return n.At }
func (*BlockStmt) stmt()      {}

type LabelStmt struct {
	At   int
	Name string
	Body []Stmt
}

func (n *LabelStmt) Pos() int { return n.At }
func (*LabelStmt) stmt()      {}

type BreakStmt struct {
	At    int
	Label string
	Arg   Expr
}

func (n *BreakStmt) Pos() int { return n.At }
func (*BreakStmt) stmt()      {}

type ReturnStmt struct {
	At  int
	Arg Expr
}

func (n *ReturnStmt) Pos() int { return n.At }
func (*ReturnStmt) stmt()      {}

type YieldStmt struct {
	At  int
	Arg Expr
}

func (n *YieldStmt) Pos() int { return n.At }
func (*YieldStmt) stmt()      {}

type GuardStmt struct {
	At   int
	Cond Expr
}

func (n *GuardStmt) Pos() int { return n.At }
func (*GuardStmt) stmt()      {}

type FailStmt struct {
	At int
}

func (n *FailStmt) Pos() int { return n.At }
func (*FailStmt) stmt()      {}

type AssignStmt struct {
	At    int
	Name  string
	Index Expr
	Field string
	Value Expr
}

func (n *AssignStmt) Pos() int { return n.At }
func (*AssignStmt) stmt()      {}

type HandleStmt struct {
	At       int
	Body     []Stmt
	Handlers []Handler
}

func (n *HandleStmt) Pos() int { return n.At }
func (*HandleStmt) stmt()      {}

type Handler struct {
	Tag    string
	Params []string
	Body   []Stmt
}

type ForEachStmt struct {
	At   int
	Name string
	Gen  Expr
	Body []Stmt
}

func (n *ForEachStmt) Pos() int { return n.At }
func (*ForEachStmt) stmt()      {}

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

type PerformExpr struct {
	At   int
	Tag  string
	Args []Expr
}

func (n *PerformExpr) Pos() int { return n.At }
func (*PerformExpr) expr()      {}

type JoinExpr struct {
	At       int
	Branches []Expr
}

func (n *JoinExpr) Pos() int { return n.At }
func (*JoinExpr) expr()      {}

type MatchExpr struct {
	At    int
	Topic Expr
	Arms  []MatchArm
}

func (n *MatchExpr) Pos() int { return n.At }
func (*MatchExpr) expr()      {}

type MatchArm struct {
	Wild  bool
	Tag   string
	Bind  string
	Guard Expr
	Body  Expr
}

type SuperviseExpr struct {
	At         int
	Policy     Expr
	MaxRetries Expr
	Body       []Stmt
}

func (n *SuperviseExpr) Pos() int { return n.At }
func (*SuperviseExpr) expr()      {}

type DeliberateExpr struct {
	At        int
	Agents    Expr
	Threshold Expr
	AgentVar  string
	Invoke    Expr
}

func (n *DeliberateExpr) Pos() int { return n.At }
func (*DeliberateExpr) expr()      {}

type BackpressureExpr struct {
	At         int
	MaxUnacked Expr
	Source     Expr
}

func (n *BackpressureExpr) Pos() int { return n.At }
func (*BackpressureExpr) expr()      {}

type WatchdogExpr struct {
	At      int
	Timeout Expr
	Call    Expr
}

func (n *WatchdogExpr) Pos() int { return n.At }
func (*WatchdogExpr) expr()      {}

type StateDecl struct {
	At     int
	Name   string
	Enter  *StateHandler
	Exit   *StateHandler
	Events []StateHandler
}

func (n *StateDecl) Pos() int { return n.At }
func (*StateDecl) stmt()      {}

type StateHandler struct {
	Name   string
	Params []string
	Body   []Stmt
}

type TransitionStmt struct {
	At     int
	Target string
	Args   []Expr
}

func (n *TransitionStmt) Pos() int { return n.At }
func (*TransitionStmt) stmt()      {}

type StreamStmt struct {
	At   int
	Name string
	Init Expr
}

func (n *StreamStmt) Pos() int { return n.At }
func (*StreamStmt) stmt()      {}

type TypeValStmt struct {
	At   int
	Name string
	Init Expr
}

func (n *TypeValStmt) Pos() int { return n.At }
func (*TypeValStmt) stmt()      {}

type TypeAppExpr struct {
	At     int
	Callee Expr
	Args   []Expr
}

func (n *TypeAppExpr) Pos() int { return n.At }
func (*TypeAppExpr) expr()      {}

type PipeStageExpr struct {
	At     int
	Stages []*CallExpr
}

func (n *PipeStageExpr) Pos() int { return n.At }
func (*PipeStageExpr) expr()      {}

type ClockBoundaryExpr struct {
	At   int
	Call Expr
}

func (n *ClockBoundaryExpr) Pos() int { return n.At }
func (*ClockBoundaryExpr) expr()      {}

type ReversibleExpr struct {
	At   int
	Call Expr
}

func (n *ReversibleExpr) Pos() int { return n.At }
func (*ReversibleExpr) expr()      {}

type MPCShareExpr struct {
	At   int
	Expr Expr
}

func (n *MPCShareExpr) Pos() int { return n.At }
func (*MPCShareExpr) expr()      {}
