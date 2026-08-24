from __future__ import annotations

from dataclasses import dataclass, field


@dataclass
class Node:
    pass


@dataclass
class Program(Node):
    body: list[Node]


@dataclass
class FnDecl(Node):
    name: str
    params: list[str]
    body: list[Node]


@dataclass
class GenDecl(Node):
    name: str
    params: list[str]
    body: list[Node]


@dataclass
class VarStmt(Node):
    names: list[str]
    bind: bool
    init: Node
    else_param: str = ""
    else_body: list[Node] | None = None


@dataclass
class UsingStmt(Node):
    name: str
    init: Node


@dataclass
class IfStmt(Node):
    cond: Node
    then: list[Node]
    orelse: list[Node]


@dataclass
class WhileStmt(Node):
    cond: Node
    body: list[Node]


@dataclass
class LabelStmt(Node):
    name: str
    body: list[Node]


@dataclass
class BreakStmt(Node):
    label: str
    arg: Node | None = None


@dataclass
class YieldStmt(Node):
    arg: Node


@dataclass
class AssignStmt(Node):
    name: str
    value: Node


@dataclass
class ExprStmt(Node):
    expr: Node


@dataclass
class ForEachStmt(Node):
    name: str
    gen: Node
    body: list[Node]


@dataclass
class Ident(Node):
    name: str


@dataclass
class Lit(Node):
    value: object


@dataclass
class FnExpr(Node):
    params: list[str]
    body: list[Node]


@dataclass
class Call(Node):
    callee: Node
    args: list[Node] = field(default_factory=list)


@dataclass
class BinOp(Node):
    op: str
    left: Node
    right: Node


@dataclass
class Member(Node):
    obj: Node
    name: str


@dataclass
class ObjLit(Node):
    fields: list[tuple[str, Node]]


@dataclass
class ArrLit(Node):
    elems: list[Node]


@dataclass
class Pipe(Node):
    left: Node
    right: Call


@dataclass
class Match(Node):
    topic: Node
    arms: list[MatchArm]


@dataclass
class Supervise(Node):
    policy: Node
    max_retries: Node
    body: list[Node]


@dataclass
class Deliberate(Node):
    agents: Node
    threshold: Node
    agent_var: str
    invoke: Node


@dataclass
class Backpressure(Node):
    max_unacked: Node
    source: Node


@dataclass
class Watchdog(Node):
    timeout: Node
    call: Node


@dataclass
class StateDecl(Node):
    name: str
    enter_params: list[str]
    enter: list[Node]
    exit: list[Node]
    events: list[tuple[str, list[str], list[Node]]]


@dataclass
class Transition(Node):
    target: str
    args: list[Node]


@dataclass
class StreamStmt(Node):
    name: str
    init: Node


@dataclass
class MatchArm(Node):
    wild: bool = False
    tag: str = ""
    bind: str = ""
    guard: Node | None = None
    body: Node | None = None
