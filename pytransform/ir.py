"""CPS IR: every computation ends in a tail call."""

from __future__ import annotations

from dataclasses import dataclass, field


@dataclass
class IR:
    pass


@dataclass
class Lit(IR):
    value: object

    def __str__(self) -> str:
        if isinstance(self.value, str):
            return repr(self.value)
        if self.value is None:
            return "null"
        if isinstance(self.value, bool):
            return "true" if self.value else "false"
        return str(self.value)


@dataclass
class Var(IR):
    name: str

    def __str__(self) -> str:
        return self.name


@dataclass
class Fn(IR):
    params: list[str]
    body: IR

    def __str__(self) -> str:
        ps = ", ".join(self.params)
        return f"function({ps}) {{ {self.body} }}"


@dataclass
class Call(IR):
    callee: IR
    args: list[IR] = field(default_factory=list)

    def __str__(self) -> str:
        inner = ", ".join(str(a) for a in self.args)
        return f"{self.callee}({inner})"


@dataclass
class If(IR):
    cond: IR
    then: IR
    orelse: IR

    def __str__(self) -> str:
        return f"if ({self.cond}) {{ {self.then} }} else {{ {self.orelse} }}"


@dataclass
class Let(IR):
    """Pure binding (literals / vars) before a tail IR."""

    name: str
    value: IR
    body: IR

    def __str__(self) -> str:
        return f"var {self.name} = {self.value}; {self.body}"


@dataclass
class Seq(IR):
    """Assignment then tail (used for generator loops)."""

    name: str
    value: IR
    body: IR

    def __str__(self) -> str:
        return f"{self.name} = {self.value}; {self.body}"


@dataclass
class Obj(IR):
    fields: dict[str, IR]

    def __str__(self) -> str:
        inner = ", ".join(f"{k}: {v}" for k, v in self.fields.items())
        return "{" + inner + "}"


@dataclass
class Arr(IR):
    elems: list[IR]

    def __str__(self) -> str:
        return "[" + ", ".join(str(e) for e in self.elems) + "]"


@dataclass
class Member(IR):
    obj: IR
    name: str

    def __str__(self) -> str:
        return f"{self.obj}.{self.name}"


@dataclass
class BinOp(IR):
    op: str
    left: IR
    right: IR

    def __str__(self) -> str:
        return f"({self.left} {self.op} {self.right})"
