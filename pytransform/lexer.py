from __future__ import annotations

from dataclasses import dataclass

KEYWORDS = {
    "function",
    "var",
    "if",
    "else",
    "true",
    "false",
    "null",
    "while",
    "label",
    "break",
    "using",
    "generator",
    "yield",
    "foreach",
    "match",
    "supervise",
    "state",
    "stream",
    "deliberate",
    "backpressure",
    "watchdog",
    "transition_to",
    "panic",
}


@dataclass
class Tok:
    kind: str
    lit: str
    pos: int


class Lexer:
    def __init__(self, src: str) -> None:
        self.src = src
        self.i = 0

    def next(self) -> Tok:
        self._skip()
        if self.i >= len(self.src):
            return Tok("EOF", "", self.i)
        pos = self.i
        c = self.src[self.i]

        two = {
            "<-": "BIND",
            "|>": "PIPE",
            "=>": "ARROW",
            "==": "EQ",
            "!=": "NE",
            "<=": "LE",
            ">=": "GE",
            "&&": "AND",
            "||": "OR",
        }
        if self.i + 1 < len(self.src):
            pair = self.src[self.i : self.i + 2]
            if pair in two:
                self.i += 2
                return Tok(two[pair], pair, pos)

        singles = {
            "(": "LPAREN",
            ")": "RPAREN",
            "{": "LBRACE",
            "}": "RBRACE",
            "[": "LBRACK",
            "]": "RBRACK",
            ",": "COMMA",
            ";": "SEMI",
            ".": "DOT",
            ":": "COLON",
            "=": "ASSIGN",
            "+": "PLUS",
            "-": "MINUS",
            "*": "STAR",
            "/": "SLASH",
            "%": "PERCENT",
            "<": "LT",
            ">": "GT",
            "!": "NOT",
        }
        if c in singles:
            self.i += 1
            return Tok(singles[c], c, pos)

        if c == '"':
            return self._string(pos)

        if c.isdigit():
            start = self.i
            self.i += 1
            while self.i < len(self.src) and (self.src[self.i].isdigit() or self.src[self.i] == "."):
                self.i += 1
            return Tok("NUMBER", self.src[start : self.i], pos)

        if c.isalpha() or c == "_":
            start = self.i
            self.i += 1
            while self.i < len(self.src) and (self.src[self.i].isalnum() or self.src[self.i] == "_"):
                self.i += 1
            lit = self.src[start : self.i]
            if lit == "fn":
                return Tok("FUNCTION", lit, pos)
            if lit in KEYWORDS:
                return Tok(lit.upper(), lit, pos)
            return Tok("IDENT", lit, pos)

        raise SyntaxError(f"pos {pos}: unexpected {c!r}")

    def _skip(self) -> None:
        while self.i < len(self.src):
            if self.src[self.i].isspace():
                self.i += 1
                continue
            if self.src.startswith("//", self.i):
                while self.i < len(self.src) and self.src[self.i] != "\n":
                    self.i += 1
                continue
            if self.src.startswith("/*", self.i):
                end = self.src.find("*/", self.i + 2)
                if end < 0:
                    raise SyntaxError("unterminated comment")
                self.i = end + 2
                continue
            break

    def _string(self, pos: int) -> Tok:
        self.i += 1
        out: list[str] = []
        while self.i < len(self.src):
            c = self.src[self.i]
            if c == '"':
                self.i += 1
                return Tok("STRING", "".join(out), pos)
            if c == "\\":
                self.i += 1
                esc = {"n": "\n", "t": "\t", '"': '"', "\\": "\\"}
                out.append(esc.get(self.src[self.i], self.src[self.i]))
                self.i += 1
                continue
            out.append(c)
            self.i += 1
        raise SyntaxError(f"pos {pos}: unterminated string")
