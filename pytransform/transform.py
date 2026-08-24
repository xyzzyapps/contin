"""Lower ES5-friendly surface syntax into tail-call CPS IR."""

from __future__ import annotations

from . import ir
from . import surface as S

_n = 0


def _fresh(prefix: str = "t") -> str:
    global _n
    _n += 1
    return f"_{prefix}{_n}"


def reset() -> None:
    global _n
    _n = 0


def transform(prog: S.Program) -> ir.IR:
    reset()
    halt = ir.Var("halt")
    return _stmts(prog.body, halt)


def _stmts(stmts: list[S.Node], k: ir.IR) -> ir.IR:
    if not stmts:
        return ir.Call(k, [ir.Lit(None)]) if not _is_halt(k) else ir.Call(ir.Var("halt"), [])

    s, rest = stmts[0], stmts[1:]

    if isinstance(s, S.FnDecl):
        fn_k = _fresh("k")
        body = _stmts(s.body, ir.Var(fn_k) if fn_k not in s.params else ir.Var(s.params[-1]))
        # If the function already declares a continuation parameter, use the last one.
        if s.params:
            body = _stmts(s.body, ir.Var(s.params[-1]))
            val = ir.Fn(s.params, body)
        else:
            val = ir.Fn([fn_k], body)
        return ir.Let(s.name, val, _stmts(rest, k))

    if isinstance(s, S.GenDecl):
        return ir.Let(s.name, _generator(s), _stmts(rest, k))

    if isinstance(s, S.UsingStmt):
        file = s.name
        k_wrapped = _fresh("k_wrapped")
        result = _fresh("result")
        inner_k = ir.Var(k_wrapped)
        body = _stmts(rest, inner_k)
        wrapped = ir.Fn(
            [result],
            ir.Call(
                ir.Var("close_file"),
                [ir.Var(file), ir.Fn(["_"], ir.Call(k, [ir.Var(result)]))],
            ),
        )
        return _bind(s.init, [file], ir.Let(k_wrapped, wrapped, body), err=None)

    if isinstance(s, S.LabelStmt):
        if not s.name:
            return _stmts(s.body + rest, k)
        k_exit = f"k_{s.name}"
        lv = _fresh("lv")
        exit_fn = ir.Fn([lv], _stmts(rest, k) if rest else ir.Call(k, [ir.Var(lv)]))
        body = _stmts(s.body, ir.Var(k_exit))
        return ir.Call(ir.Fn([k_exit], body), [exit_fn])

    if isinstance(s, S.BreakStmt):
        arg = _pure(s.arg) if s.arg is not None else ir.Lit(None)
        return ir.Call(ir.Var(f"k_{s.label}"), [arg])

    if isinstance(s, S.YieldStmt):
        resume = ir.Fn([], _stmts(rest, k))
        return ir.Call(ir.Var("__yield"), [_pure(s.arg), resume])

    if isinstance(s, S.WhileStmt):
        return _while(s, rest, k)

    if isinstance(s, S.AssignStmt):
        return ir.Seq(s.name, _pure(s.value), _stmts(rest, k))

    if isinstance(s, S.IfStmt):
        tail = rest
        then = _stmts(s.then + tail, k)
        orelse = _stmts(s.orelse + tail, k)
        cond = s.cond
        if _is_pure(cond):
            return ir.If(_pure(cond), then, orelse)
        tmp = _fresh("c")
        return _bind(cond, [tmp], ir.If(ir.Var(tmp), then, orelse), None)

    if isinstance(s, S.VarStmt):
        cont = _stmts(rest, k)
        if not s.bind:
            return ir.Let(s.names[0], _pure(s.init), cont)
        err_k = None
        if s.else_body:
            ep = s.else_param or "fault"
            err_k = ir.Fn([ep], _stmts(s.else_body, k))
        return _bind(s.init, s.names, cont, err_k)

    if isinstance(s, S.StateDecl):
        return _state(s, rest, k)
    if isinstance(s, S.Transition):
        return _transition(s, rest, k)
    if isinstance(s, S.StreamStmt):
        return _stream(s, rest, k)
    if isinstance(s, S.ForEachStmt):
        resume = _fresh("rs")
        on_yield = ir.Fn([s.name, resume], _stmts(s.body, ir.Var(resume)))
        on_done = ir.Fn([], _stmts(rest, k))
        if isinstance(s.gen, S.Call):
            args = [_pure(a) for a in s.gen.args] + [on_yield, on_done]
            return ir.Call(_pure(s.gen.callee), args)
        return ir.Call(_pure(s.gen), [on_yield, on_done])

    if isinstance(s, S.ExprStmt):
        if not rest:
            return _tail(s.expr, k)
        dummy = _fresh("d")
        return _bind(s.expr, [dummy], _stmts(rest, k), None)

    return _stmts(rest, k)


def _is_halt(k: ir.IR) -> bool:
    return isinstance(k, ir.Var) and k.name == "halt"


def _generator(g: S.GenDecl) -> ir.Fn:
    loop_fn = _try_range_loop(g)
    if loop_fn is not None:
        return loop_fn
    params = list(g.params) + ["__yield", "__done"]
    return ir.Fn(params, _stmts(g.body, ir.Var("__done")))


def _try_range_loop(g: S.GenDecl) -> ir.Fn | None:
    """Detect `var current = min; while (current < max) { yield current; current = current + 1 }`."""
    body = g.body
    if len(body) < 2:
        return None
    first, second = body[0], body[1]
    if not isinstance(first, S.VarStmt) or first.bind:
        return None
    if not isinstance(second, S.WhileStmt):
        return None
    w = second
    if len(w.body) < 2:
        return None
    if not isinstance(w.body[0], S.YieldStmt):
        return None
    if not isinstance(w.body[1], S.AssignStmt):
        return None
    params = list(g.params) + ["k_yield", "k_done"]
    loop = "loop"
    curr = "curr"
    if isinstance(w.cond, S.BinOp) and w.cond.op == "<":
        loop_body = ir.If(
            ir.BinOp("<", ir.Var(curr), _pure(w.cond.right)),
            ir.Call(
                ir.Var("k_yield"),
                [
                    ir.Var(curr),
                    ir.Fn([], ir.Call(ir.Var(loop), [ir.BinOp("+", ir.Var(curr), ir.Lit(1))])),
                ],
            ),
            ir.Call(ir.Var("k_done"), []),
        )
    else:
        return None
    loop_fn = ir.Fn([curr], loop_body)
    start = _pure(first.init)
    inner = ir.Let(loop, loop_fn, ir.Call(ir.Var(loop), [start]))
    return ir.Fn(params, inner)


def _while(w: S.WhileStmt, rest: list[S.Node], k: ir.IR) -> ir.IR:
    loop = _fresh("loop")
    wk = _fresh("wk")
    then = _stmts(w.body + [S.ExprStmt(S.Call(S.Ident(loop), [S.Ident(wk)]))], ir.Var(wk))
    orelse = ir.Call(ir.Var(wk), [ir.Lit(None)])
    if _is_pure(w.cond):
        loop_body = ir.If(_pure(w.cond), then, orelse)
    else:
        tmp = _fresh("c")
        loop_body = _bind(w.cond, [tmp], ir.If(ir.Var(tmp), then, orelse), None)
    loop_fn = ir.Fn([wk], loop_body)
    return ir.Let(loop, loop_fn, ir.Call(ir.Var(loop), [ir.Fn(["_"], _stmts(rest, k))]))


def _invoke(fn: ir.IR, args: list[ir.IR]) -> ir.IR:
    """Beta-reduce function(x){ body }(v) into var x = v; body when v is pure."""
    if isinstance(fn, ir.Fn) and len(fn.params) == len(args) == 1:
        return ir.Let(fn.params[0], args[0], fn.body)
    return ir.Call(fn, args)


def _bind(expr: S.Node, names: list[str], cont: ir.IR, err: ir.IR | None) -> ir.IR:
    if isinstance(expr, S.Pipe):
        return _pipe(expr, names, cont)
    if isinstance(expr, S.Match):
        return _match(expr, names[0], cont)
    if isinstance(expr, S.Supervise):
        return _supervise(expr, names, cont, err)
    if isinstance(expr, S.Deliberate):
        return _deliberate(expr, names[0], cont)
    if isinstance(expr, S.Watchdog):
        return _watchdog(expr, names[0], cont, err)
    if isinstance(expr, S.Backpressure):
        return _backpressure(expr, names[0], cont)
    call = _as_call(expr)
    args = [_pure(a) for a in call.args]
    args.append(ir.Fn(names, cont))
    return ir.Call(_pure(call.callee), args)


def _supervise(e: S.Supervise, names: list[str], cont: ir.IR, fault: ir.IR | None) -> ir.IR:
    ok = ir.Fn(names, cont)
    if fault is None:
        fault = ir.Fn(["fault"], ir.Call(ir.Var("halt"), []))
    work = ir.Fn(
        ["k_restart", "_sup_ok"],
        _stmts(e.body, ir.Var("_sup_ok")),
    )
    return ir.Call(
        ir.Var("create_supervisor"),
        [_pure(e.policy), _pure(e.max_retries), work, ok, fault],
    )


def _deliberate(e: S.Deliberate, name: str, cont: ir.IR) -> ir.IR:
    dk = _fresh("dk")
    invoke = e.invoke
    if isinstance(invoke, S.Call):
        call_ir = ir.Call(_pure(invoke.callee), [_pure(a) for a in invoke.args] + [ir.Var(dk)])
    else:
        call_ir = ir.Call(_pure(invoke), [ir.Var(dk)])
    mapper = ir.Fn([e.agent_var, dk], call_ir)
    return ir.Call(
        ir.Var("evaluate_parallel_continuations"),
        [_pure(e.agents), mapper, _pure(e.threshold), ir.Fn([name], cont)],
    )


def _watchdog(e: S.Watchdog, name: str, cont: ir.IR, dead: ir.IR | None) -> ir.IR:
    ok = ir.Fn([name], cont)
    if dead is None:
        dead = ir.Fn(["_"], ir.Call(ir.Var("halt"), []))
    call = _as_call(e.call)
    args = [_pure(e.timeout)] + [_pure(a) for a in call.args] + [ok, dead]
    return ir.Call(ir.Var("register_lock_wait"), args)


def _backpressure(e: S.Backpressure, name: str, consumer: ir.IR) -> ir.IR:
    item_k = ir.Fn([name, "k_ack"], consumer)
    return ir.Call(ir.Var("run_backpressure"), [_pure(e.max_unacked), _pure(e.source), item_k])


def _stream(s: S.StreamStmt, rest: list[S.Node], k: ir.IR) -> ir.IR:
    consumer = _stmts(rest, ir.Var("k_ack"))
    if isinstance(s.init, S.Backpressure):
        return _backpressure(s.init, s.name, consumer)
    return _bind(s.init, [s.name], consumer, None)


def _state(s: S.StateDecl, rest: list[S.Node], k: ir.IR) -> ir.IR:
    enter_ps = list(s.enter_params) + ["k_enter"]
    enter = ir.Fn(enter_ps, _stmts(s.enter, ir.Var("k_enter")) if s.enter else ir.Call(ir.Var("k_enter"), []))
    exitf = ir.Fn(["k_exit"], _stmts(s.exit, ir.Var("k_exit")) if s.exit else ir.Call(ir.Var("k_exit"), []))
    events: dict[str, ir.IR] = {}
    for name, params, body in s.events:
        events[name] = ir.Fn(list(params) + ["k"], _stmts(body, ir.Var("k")))
    spec = ir.Obj({"enter": enter, "exit": exitf, "events": ir.Obj(events)})
    return ir.Call(
        ir.Var("register_state"),
        [ir.Lit(s.name), spec, ir.Fn(["_"], _stmts(rest, k))],
    )


def _transition(s: S.Transition, rest: list[S.Node], k: ir.IR) -> ir.IR:
    args = [ir.Lit(s.target)] + [_pure(a) for a in s.args] + [ir.Fn(["_"], _stmts(rest, k))]
    return ir.Call(ir.Var("transition_to"), args)


def _pipe(p: S.Pipe, names: list[str], cont: ir.IR) -> ir.IR:
    parts: list[S.Node] = []
    cur: S.Node = p
    while isinstance(cur, S.Pipe):
        parts.append(cur.right)
        cur = cur.left
    parts.append(cur)
    parts.reverse()
    seed, calls = parts[0], parts[1:]

    def rec(i: int, value: ir.IR) -> ir.IR:
        c = calls[i]
        assert isinstance(c, S.Call)
        args = [value] + [_pure(a) for a in c.args]
        if i == len(calls) - 1:
            args.append(ir.Fn(names, cont))
            return ir.Call(_pure(c.callee), args)
        tmp = _fresh("p")
        args.append(ir.Fn([tmp], rec(i + 1, ir.Var(tmp))))
        return ir.Call(_pure(c.callee), args)

    return rec(0, _pure(seed))


def _match(m: S.Match, name: str, cont: ir.IR) -> ir.IR:
    ok = ir.Fn([name], cont)
    val = _fresh("val")

    def arm_chain(i: int) -> ir.IR:
        if i >= len(m.arms):
            return _invoke(ok, [ir.Lit("Guest")])
        arm = m.arms[i]
        if arm.wild:
            return _invoke(ok, [_pure(arm.body)])
        fail = ir.Fn([], arm_chain(i + 1))
        bind = arm.bind or _fresh("u")
        succ = _invoke(ok, [_pure(arm.body)])
        if arm.guard is not None:
            succ = ir.If(_pure(arm.guard), succ, ir.Call(fail, []))
        return ir.Call(
            ir.Var(f"try_match_{arm.tag.lower()}"),
            [ir.Var(val), ir.Fn([bind], succ), fail],
        )

    chain = arm_chain(0)
    if _is_pure(m.topic):
        return ir.Let(val, _pure(m.topic), chain)
    return _bind(m.topic, [val], chain, None)


def _looks_like_cont(v: ir.IR) -> bool:
    if isinstance(v, ir.Fn):
        return True
    if isinstance(v, ir.Var) and v.name in ("halt", "k", "__return") or (
        isinstance(v, ir.Var) and (v.name.startswith("k_") or v.name.startswith("_k") or v.name.startswith("__"))
    ):
        return True
    return False


def _tail(e: S.Node, k: ir.IR) -> ir.IR:
    if isinstance(e, S.Call):
        args = [_pure(a) for a in e.args]
        callee = _pure(e.callee)
        already = args and _looks_like_cont(args[-1])
        invoking_cont = _looks_like_cont(callee)
        if not already and not invoking_cont:
            args.append(k)
        return ir.Call(callee, args)
    if isinstance(e, S.Ident):
        return ir.Call(k, [_pure(e)])
    if _is_pure(e):
        return ir.Call(k, [_pure(e)])
    dummy = _fresh("d")
    return _bind(e, [dummy], ir.Call(k, [ir.Var(dummy)]), None)


def _as_call(e: S.Node) -> S.Call:
    if isinstance(e, S.Call):
        return e
    if isinstance(e, S.BinOp):
        opmap = {
            "+": "add",
            "-": "sub",
            "*": "mul",
            "/": "div",
            "%": "mod",
            "==": "eq",
            "!=": "ne",
            "<": "lt",
            ">": "gt",
            "<=": "le",
            ">=": "ge",
        }
        return S.Call(S.Ident(opmap.get(e.op, "id")), [e.left, e.right])
    return S.Call(S.Ident("id"), [e])


def _is_pure(e: S.Node) -> bool:
    if isinstance(e, (S.Ident, S.Lit, S.FnExpr)):
        return True
    if isinstance(e, S.BinOp):
        return _is_pure(e.left) and _is_pure(e.right)
    if isinstance(e, S.Member):
        return _is_pure(e.obj)
    if isinstance(e, S.ArrLit):
        return all(_is_pure(x) for x in e.elems)
    if isinstance(e, S.ObjLit):
        return all(_is_pure(v) for _, v in e.fields)
    return False


def _pure(e: S.Node | None) -> ir.IR:
    if e is None:
        return ir.Lit(None)
    if isinstance(e, S.Ident):
        return ir.Var(e.name)
    if isinstance(e, S.Lit):
        return ir.Lit(e.value)
    if isinstance(e, S.FnExpr):
        k = e.params[-1] if e.params else _fresh("k")
        body_k = ir.Var(k) if e.params else ir.Var(k)
        return ir.Fn(e.params, _stmts(e.body, body_k))
    if isinstance(e, S.BinOp):
        return ir.BinOp(e.op, _pure(e.left), _pure(e.right))
    if isinstance(e, S.Member):
        return ir.Member(_pure(e.obj), e.name)
    if isinstance(e, S.ArrLit):
        return ir.Arr([_pure(x) for x in e.elems])
    if isinstance(e, S.ObjLit):
        return ir.Obj({k: _pure(v) for k, v in e.fields})
    if isinstance(e, S.Call):
        return ir.Call(_pure(e.callee), [_pure(a) for a in e.args])
    return ir.Lit(None)
