from __future__ import annotations

from pathlib import Path

from pytransform.parser import parse
from pytransform.pretty import pretty
from pytransform.transform import transform

EX = Path(__file__).resolve().parent.parent / "examples"


def cps(src: str) -> str:
    return pretty(transform(parse(src)))


def test_pipeline():
    src = (EX / "pipe.cont").read_text(encoding="utf-8")
    out = cps(src)
    assert "fetch_user(" in out
    assert "validate_permissions(" in out
    assert "save_record(" in out
    assert "function(_p" in out or "function(" in out


def test_pipeline_shape():
    src = """
    var input = 42;
    var final_result <- input |> fetch_user() |> validate_permissions() |> save_record();
    print(final_result, halt);
    """
    out = cps(src)
    assert "fetch_user(input" in out.replace("\n", "").replace(" ", "") or "fetch_user(\n    input" in out
    assert "save_record" in out


def test_label_break():
    src = """
    label exit {
        var data <- fetch_cache();
        if (data.is_valid) {
            break exit(data);
        }
        var fresh_data <- fetch_remote();
        fresh_data;
    }
    print(halt);
    """
    out = cps(src)
    assert "k_exit" in out
    assert "fetch_cache" in out
    assert "fetch_remote" in out


def test_using():
    src = (EX / "using.cont").read_text(encoding="utf-8")
    out = cps(src)
    assert "open_file" in out
    assert "close_file" in out
    assert "read_bytes" in out
    assert "k_wrapped" in out or "function(result)" in out.replace(" ", "")


def test_generator():
    src = (EX / "generator.cont").read_text(encoding="utf-8")
    out = cps(src)
    assert "k_yield" in out
    assert "k_done" in out
    assert "loop" in out


def test_supervise():
    out = cps((EX / "supervise.cont").read_text(encoding="utf-8"))
    assert "create_supervisor" in out
    assert "k_restart" in out


def test_state_machine():
    out = cps((EX / "statemachine.cont").read_text(encoding="utf-8"))
    assert "register_state" in out
    assert "transition_to" in out


def test_deliberate():
    out = cps((EX / "deliberate.cont").read_text(encoding="utf-8"))
    assert "evaluate_parallel_continuations" in out
    assert "solve_problem" in out


def test_backpressure():
    out = cps((EX / "backpressure.cont").read_text(encoding="utf-8"))
    assert "run_backpressure" in out
    assert "k_ack" in out


def test_watchdog():
    out = cps((EX / "watchdog.cont").read_text(encoding="utf-8"))
    assert "register_lock_wait" in out


def test_match():
    src = (EX / "match.cont").read_text(encoding="utf-8")
    out = cps(src)
    assert "try_match_user" in out
    assert "try_match_admin" in out
    assert "Guest" in out
