from __future__ import annotations

from .ir import Arr, BinOp, Call, Fn, If, IR, Let, Lit, Member, Obj, Seq, Var


def pretty(node: IR, indent: int = 0) -> str:
    pad = "    " * indent
    nxt = indent + 1
    inner = "    " * nxt

    if isinstance(node, Fn):
        ps = ", ".join(node.params)
        body = pretty(node.body, nxt)
        if "\n" in body:
            return f"function({ps}) {{\n{inner}{body}\n{pad}}}"
        return f"function({ps}) {{ {body} }}"

    if isinstance(node, Call):
        if not node.args:
            return f"{pretty(node.callee, indent)}()"
        args: list[str] = []
        multiline = False
        for a in node.args:
            s = pretty(a, nxt)
            if "\n" in s:
                multiline = True
            args.append(s)
        if multiline or len(args) > 3:
            joined = (",\n" + inner).join(args)
            return f"{pretty(node.callee, indent)}(\n{inner}{joined}\n{pad})"
        return f"{pretty(node.callee, indent)}({', '.join(args)})"

    if isinstance(node, If):
        t = pretty(node.then, nxt)
        e = pretty(node.orelse, nxt)
        return (
            f"if ({pretty(node.cond, indent)}) {{\n"
            f"{inner}{t}\n"
            f"{pad}}} else {{\n"
            f"{inner}{e}\n"
            f"{pad}}}"
        )

    if isinstance(node, Let):
        return f"var {node.name} = {pretty(node.value, indent)};\n{pad}{pretty(node.body, indent)}"

    if isinstance(node, Seq):
        return f"{node.name} = {pretty(node.value, indent)};\n{pad}{pretty(node.body, indent)}"

    if isinstance(node, Obj):
        parts = [f"{k}: {pretty(v, indent)}" for k, v in node.fields.items()]
        return "{" + ", ".join(parts) + "}"

    if isinstance(node, Arr):
        return "[" + ", ".join(pretty(e, indent) for e in node.elems) + "]"

    if isinstance(node, Member):
        return f"{pretty(node.obj, indent)}.{node.name}"

    if isinstance(node, BinOp):
        return f"({pretty(node.left, indent)} {node.op} {pretty(node.right, indent)})"

    if isinstance(node, Var):
        return node.name

    if isinstance(node, Lit):
        if isinstance(node.value, str):
            return repr(node.value)
        if node.value is None:
            return "null"
        if isinstance(node.value, bool):
            return "true" if node.value else "false"
        return str(node.value)

    return str(node)
