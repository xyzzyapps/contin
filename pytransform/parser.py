from __future__ import annotations

from . import surface as S
from .lexer import Lexer, Tok


class Parser:
    def __init__(self, src: str) -> None:
        self.lx = Lexer(src)
        self.tok = self.lx.next()

    def parse(self) -> S.Program:
        body: list[S.Node] = []
        while self.tok.kind != "EOF":
            body.append(self.stmt())
        return S.Program(body)

    def _next(self) -> Tok:
        self.tok = self.lx.next()
        return self.tok

    def _expect(self, kind: str) -> Tok:
        if self.tok.kind != kind:
            raise SyntaxError(f"pos {self.tok.pos}: expected {kind}, got {self.tok.kind}")
        t = self.tok
        self._next()
        return t

    def _semi(self) -> None:
        if self.tok.kind == "SEMI":
            self._next()

    def stmt(self) -> S.Node:
        k = self.tok.kind
        if k == "FUNCTION":
            return self.fn_decl()
        if k == "GENERATOR":
            return self.gen_decl()
        if k == "VAR":
            return self.var_stmt()
        if k == "USING":
            return self.using_stmt()
        if k == "IF":
            return self.if_stmt()
        if k == "WHILE":
            return self.while_stmt()
        if k == "LABEL":
            return self.label_stmt()
        if k == "BREAK":
            return self.break_stmt()
        if k == "YIELD":
            return self.yield_stmt()
        if k == "FOREACH":
            return self.foreach_stmt()
        if k == "STATE":
            return self.state_decl()
        if k == "STREAM":
            return self.stream_stmt()
        if k == "TRANSITION_TO":
            return self.transition_stmt()
        if k == "LBRACE":
            return S.LabelStmt("", self.block())  # unused; block via flatten
        if k == "IDENT":
            name = self.tok.lit
            self._next()
            if self.tok.kind == "ASSIGN":
                self._next()
                v = self.expr()
                self._semi()
                return S.AssignStmt(name, v)
            x = self._postfix(S.Ident(name))
            x = self._pipe(x)
            self._semi()
            return S.ExprStmt(x)
        e = self.expr()
        self._semi()
        return S.ExprStmt(e)

    def fn_decl(self) -> S.FnDecl:
        self._next()
        name = self._expect("IDENT").lit
        params, body = self._fn_rest()
        return S.FnDecl(name, params, body)

    def gen_decl(self) -> S.GenDecl:
        self._next()
        name = self._expect("IDENT").lit
        params, body = self._fn_rest()
        return S.GenDecl(name, params, body)

    def _fn_rest(self) -> tuple[list[str], list[S.Node]]:
        self._expect("LPAREN")
        params = self._idents("RPAREN")
        self._expect("RPAREN")
        return params, self.block()

    def _idents(self, stop: str) -> list[str]:
        names: list[str] = []
        while self.tok.kind != stop:
            names.append(self._expect("IDENT").lit)
            if self.tok.kind == "COMMA":
                self._next()
                continue
            break
        return names

    def var_stmt(self) -> S.VarStmt:
        self._next()
        names: list[str]
        if self.tok.kind == "LPAREN":
            self._next()
            names = self._idents("RPAREN")
            self._expect("RPAREN")
        else:
            names = [self._expect("IDENT").lit]
        bind = self.tok.kind == "BIND"
        if self.tok.kind not in ("BIND", "ASSIGN"):
            raise SyntaxError("expected = or <-")
        self._next()
        init = self.expr()
        else_param = ""
        else_body = None
        if bind and self.tok.kind == "ELSE":
            self._next()
            if self.tok.kind == "LPAREN":
                self._next()
                else_param = self._expect("IDENT").lit
                self._expect("RPAREN")
            else_body = self._flatten(self.stmt())
        self._semi()
        return S.VarStmt(names, bind, init, else_param, else_body)

    def using_stmt(self) -> S.UsingStmt:
        self._next()
        name = self._expect("IDENT").lit
        if self.tok.kind not in ("BIND", "ASSIGN"):
            raise SyntaxError("expected <- after using")
        self._next()
        init = self.expr()
        self._semi()
        return S.UsingStmt(name, init)

    def if_stmt(self) -> S.IfStmt:
        self._next()
        self._expect("LPAREN")
        cond = self.expr()
        self._expect("RPAREN")
        then = self._flatten(self.stmt())
        orelse: list[S.Node] = []
        if self.tok.kind == "ELSE":
            self._next()
            orelse = self._flatten(self.stmt())
        return S.IfStmt(cond, then, orelse)

    def while_stmt(self) -> S.WhileStmt:
        self._next()
        self._expect("LPAREN")
        cond = self.expr()
        self._expect("RPAREN")
        return S.WhileStmt(cond, self._flatten(self.stmt()))

    def label_stmt(self) -> S.LabelStmt:
        self._next()
        name = self._expect("IDENT").lit
        return S.LabelStmt(name, self.block())

    def break_stmt(self) -> S.BreakStmt:
        self._next()
        lab = self._expect("IDENT").lit
        arg: S.Node | None = None
        if self.tok.kind == "LPAREN":
            self._next()
            arg = self.expr()
            self._expect("RPAREN")
        self._semi()
        return S.BreakStmt(lab, arg)

    def yield_stmt(self) -> S.YieldStmt:
        self._next()
        arg = self.expr()
        self._semi()
        return S.YieldStmt(arg)

    def foreach_stmt(self) -> S.ForEachStmt:
        self._next()
        self._expect("LPAREN")
        name = self._expect("IDENT").lit
        self._expect("BIND")
        gen = self.expr()
        self._expect("RPAREN")
        return S.ForEachStmt(name, gen, self._flatten(self.stmt()))

    def block(self) -> list[S.Node]:
        self._expect("LBRACE")
        body: list[S.Node] = []
        while self.tok.kind not in ("RBRACE", "EOF"):
            if self.tok.kind == "LBRACE":
                # raw block as statements
                self._next()
                nested: list[S.Node] = []
                while self.tok.kind not in ("RBRACE", "EOF"):
                    nested.append(self.stmt())
                self._expect("RBRACE")
                body.extend(nested)
                continue
            body.append(self.stmt())
        self._expect("RBRACE")
        return body

    def _flatten(self, s: S.Node) -> list[S.Node]:
        if isinstance(s, S.LabelStmt) and s.name == "":
            return s.body
        return [s]

    def expr(self) -> S.Node:
        return self._pipe(self._or())

    def _pipe(self, left: S.Node) -> S.Node:
        while self.tok.kind == "PIPE":
            self._next()
            right = self._postfix(self.primary())
            if isinstance(right, S.Ident):
                right = S.Call(right, [])
            if not isinstance(right, S.Call):
                raise SyntaxError("pipeline rhs must be a call")
            left = S.Pipe(left, right)
        return left

    def _or(self) -> S.Node:
        left = self._and()
        while self.tok.kind == "OR":
            self._next()
            left = S.BinOp("||", left, self._and())
        return left

    def _and(self) -> S.Node:
        left = self._eq()
        while self.tok.kind == "AND":
            self._next()
            left = S.BinOp("&&", left, self._eq())
        return left

    def _eq(self) -> S.Node:
        left = self._rel()
        while self.tok.kind in ("EQ", "NE"):
            op = self.tok.lit
            self._next()
            left = S.BinOp(op, left, self._rel())
        return left

    def _rel(self) -> S.Node:
        left = self._add()
        while self.tok.kind in ("LT", "GT", "LE", "GE"):
            op = self.tok.lit
            self._next()
            left = S.BinOp(op, left, self._add())
        return left

    def _add(self) -> S.Node:
        left = self._mul()
        while self.tok.kind in ("PLUS", "MINUS"):
            op = self.tok.lit
            self._next()
            left = S.BinOp(op, left, self._mul())
        return left

    def _mul(self) -> S.Node:
        left = self.unary()
        while self.tok.kind in ("STAR", "SLASH", "PERCENT"):
            op = self.tok.lit
            self._next()
            left = S.BinOp(op, left, self.unary())
        return left

    def unary(self) -> S.Node:
        if self.tok.kind in ("NOT", "MINUS"):
            op = self.tok.lit
            self._next()
            return S.BinOp(op, S.Lit(0), self.unary()) if op == "-" else S.Call(S.Ident("not"), [self.unary()])
        return self._postfix(self.primary())

    def _postfix(self, x: S.Node) -> S.Node:
        while True:
            if self.tok.kind == "LPAREN":
                self._next()
                args = self._expr_list("RPAREN")
                self._expect("RPAREN")
                x = S.Call(x, args)
            elif self.tok.kind == "DOT":
                self._next()
                x = S.Member(x, self._expect("IDENT").lit)
            else:
                return x

    def _expr_list(self, stop: str) -> list[S.Node]:
        out: list[S.Node] = []
        while self.tok.kind != stop:
            out.append(self.expr())
            if self.tok.kind == "COMMA":
                self._next()
                continue
            break
        return out

    def primary(self) -> S.Node:
        t = self.tok
        if t.kind == "SUPERVISE":
            return self.supervise_expr()
        if t.kind == "DELIBERATE":
            return self.deliberate_expr()
        if t.kind == "BACKPRESSURE":
            return self.backpressure_expr()
        if t.kind == "WATCHDOG":
            return self.watchdog_expr()
        if t.kind == "MATCH":
            return self.match_expr()
        if t.kind in ("IDENT", "PANIC"):
            self._next()
            name = t.lit if t.kind == "IDENT" else "panic"
            return S.Ident(name)
        if t.kind == "NUMBER":
            self._next()
            v: object = float(t.lit) if "." in t.lit else int(t.lit)
            if self.tok.kind == "IDENT" and self.tok.lit in ("s", "ms"):
                if self.tok.lit == "ms":
                    v = float(v) / 1000.0
                self._next()
            return S.Lit(v)
        if t.kind == "STRING":
            self._next()
            return S.Lit(t.lit)
        if t.kind == "TRUE":
            self._next()
            return S.Lit(True)
        if t.kind == "FALSE":
            self._next()
            return S.Lit(False)
        if t.kind == "NULL":
            self._next()
            return S.Lit(None)
        if t.kind == "FUNCTION":
            self._next()
            params, body = self._fn_rest()
            return S.FnExpr(params, body)
        if t.kind == "LPAREN":
            self._next()
            e = self.expr()
            self._expect("RPAREN")
            return e
        if t.kind == "LBRACK":
            self._next()
            elems = self._expr_list("RBRACK")
            self._expect("RBRACK")
            return S.ArrLit(elems)
        if t.kind == "LBRACE":
            return self.object_lit()
        raise SyntaxError(f"pos {t.pos}: unexpected {t.kind}")

    def match_expr(self) -> S.Match:
        self._next()
        topic = self._or()
        self._expect("LBRACE")
        arms: list[S.MatchArm] = []
        while self.tok.kind not in ("RBRACE", "EOF"):
            arms.append(self.match_arm())
            if self.tok.kind == "COMMA":
                self._next()
        self._expect("RBRACE")
        return S.Match(topic, arms)

    def match_arm(self) -> S.MatchArm:
        arm = S.MatchArm()
        if self.tok.kind == "IDENT" and self.tok.lit == "_":
            arm.wild = True
            self._next()
        else:
            arm.tag = self._expect("IDENT").lit
            if self.tok.kind == "LPAREN":
                self._next()
                if self.tok.kind == "IDENT":
                    arm.bind = self.tok.lit
                    self._next()
                self._expect("RPAREN")
        if self.tok.kind == "IF":
            self._next()
            arm.guard = self._or()
        self._expect("ARROW")
        arm.body = self._or()
        return arm

    def object_lit(self) -> S.ObjLit:
        self._next()
        fields: list[tuple[str, S.Node]] = []
        while self.tok.kind != "RBRACE":
            if self.tok.kind in ("IDENT", "STRING"):
                key = self.tok.lit
                self._next()
            else:
                raise SyntaxError("expected object key")
            self._expect("COLON")
            fields.append((key, self.expr()))
            if self.tok.kind == "COMMA":
                self._next()
                continue
            break
        self._expect("RBRACE")
        return S.ObjLit(fields)

    def option_map(self) -> dict[str, S.Node]:
        opts: dict[str, S.Node] = {}
        self._expect("LPAREN")
        while self.tok.kind != "RPAREN":
            key = self._expect("IDENT").lit
            self._expect("ASSIGN")
            opts[key] = self.expr()
            if self.tok.kind == "COMMA":
                self._next()
                continue
            break
        self._expect("RPAREN")
        return opts

    def supervise_expr(self) -> S.Supervise:
        self._next()
        opts = self.option_map()
        body = self.block()
        return S.Supervise(
            opts.get("policy", S.Lit("OneForOne")),
            opts.get("max_retries", S.Lit(3)),
            body,
        )

    def deliberate_expr(self) -> S.Deliberate:
        self._next()
        opts = self.option_map()
        self._expect("LBRACE")
        agent = self._expect("IDENT").lit
        self._expect("ARROW")
        invoke = self.expr()
        self._expect("RBRACE")
        return S.Deliberate(
            opts.get("agents", S.ArrLit([])),
            opts.get("threshold", S.Lit(0.8)),
            agent,
            invoke,
        )

    def backpressure_expr(self) -> S.Backpressure:
        self._next()
        opts = self.option_map()
        src = self.expr()
        return S.Backpressure(opts.get("max_unacked", S.Lit(10)), src)

    def watchdog_expr(self) -> S.Watchdog:
        self._next()
        opts = self.option_map()
        call = self.expr()
        return S.Watchdog(opts.get("timeout", S.Lit(1)), call)

    def state_decl(self) -> S.StateDecl:
        self._next()
        name = self._expect("IDENT").lit
        self._expect("LBRACE")
        enter: list[S.Node] = []
        enter_params: list[str] = []
        exitb: list[S.Node] = []
        events: list[tuple[str, list[str], list[S.Node]]] = []
        while self.tok.kind != "RBRACE":
            hname = self._expect("IDENT").lit
            params: list[str] = []
            if self.tok.kind == "LPAREN":
                self._next()
                params = self._idents("RPAREN")
                self._expect("RPAREN")
            self._expect("ARROW")
            body = self._flatten(self.stmt())
            if hname == "enter":
                enter, enter_params = body, params
            elif hname == "exit":
                exitb = body
            else:
                events.append((hname, params, body))
        self._expect("RBRACE")
        return S.StateDecl(name, enter_params, enter, exitb, events)

    def transition_stmt(self) -> S.Transition:
        self._next()
        target = self._expect("IDENT").lit
        args: list[S.Node] = []
        if self.tok.kind == "LPAREN":
            self._next()
            args = self._expr_list("RPAREN")
            self._expect("RPAREN")
        self._semi()
        return S.Transition(target, args)

    def stream_stmt(self) -> S.StreamStmt:
        self._next()
        name = self._expect("IDENT").lit
        self._expect("BIND")
        init = self.expr()
        self._semi()
        return S.StreamStmt(name, init)


def parse(src: str) -> S.Program:
    return Parser(src).parse()
