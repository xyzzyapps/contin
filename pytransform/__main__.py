from __future__ import annotations

import sys
from pathlib import Path

from .parser import parse
from .pretty import pretty
from .transform import transform


def main(argv: list[str]) -> int:
    if len(argv) < 2:
        print("usage: python -m pytransform <file.cont>", file=sys.stderr)
        return 2
    src = Path(argv[1]).read_text(encoding="utf-8")
    prog = parse(src)
    ir = transform(prog)
    print(pretty(ir))
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
