#!/usr/bin/env python3
"""Stop gate: run golangci-lint when the agent tries to finish and block on findings.

Claude Code and Codex call this as a Stop hook (hook JSON on stdin). Both accept the
same reply: {"decision": "block", "reason": "..."} keeps the agent going with
`reason` as the next message; empty stdout with exit 0 lets it stop.
The Pi extension calls it with --cwd and reads the same JSON.

Configuration comes from the environment the runner sets:
  LINT_GATE_BIN         golangci-lint binary
  LINT_GATE_BASE        the workspace's base commit; only findings new since it count
  LINT_GATE_STATE       file holding the number of blocks so far (outside the workspace)
  LINT_GATE_LOG         JSONL log of every gate invocation (outside the workspace)
  LINT_GATE_MAX_ROUNDS  blocks allowed before the gate gives up (default 3)
"""

import json
import os
import pathlib
import subprocess
import sys
import time

MAX_OUTPUT_CHARS = 20000


def read_cwd():
    if len(sys.argv) == 3 and sys.argv[1] == "--cwd":
        return sys.argv[2], {}
    payload = json.load(sys.stdin)
    return payload.get("cwd") or os.getcwd(), payload


def log(entry):
    log_path = os.environ.get("LINT_GATE_LOG")
    if not log_path:
        return
    entry["ts"] = time.time()
    with open(log_path, "a") as fh:
        fh.write(json.dumps(entry) + "\n")


def main():
    cwd, payload = read_cwd()
    state = pathlib.Path(os.environ["LINT_GATE_STATE"])
    max_rounds = int(os.environ.get("LINT_GATE_MAX_ROUNDS", "3"))
    rounds = int(state.read_text()) if state.exists() else 0
    lint_bin = os.environ.get("LINT_GATE_BIN", "golangci-lint")

    # --new-from-rev drops every issue when cwd is reached through a symlink (macOS /var).
    cwd = os.path.realpath(cwd)
    proc = subprocess.run(
        [lint_bin, "run", f"--new-from-rev={os.environ['LINT_GATE_BASE']}", "./..."],
        cwd=cwd,
        capture_output=True,
        text=True,
        timeout=600,
    )
    output = (proc.stdout + proc.stderr).strip()
    entry = {
        "round": rounds,
        "exit_code": proc.returncode,
        "stop_hook_active": payload.get("stop_hook_active"),
        "output": output[:MAX_OUTPUT_CHARS],
    }

    if proc.returncode == 0:
        log({**entry, "action": "allow_clean"})
        return
    if proc.returncode != 1:
        log({**entry, "action": "allow_lint_error"})
        return
    if rounds >= max_rounds:
        log({**entry, "action": "allow_rounds_exhausted"})
        return

    state.write_text(str(rounds + 1))
    log({**entry, "action": "block"})
    reason = (
        "`golangci-lint run ./...` reported issues. Fix all of them, then finish.\n\n"
        + output[:MAX_OUTPUT_CHARS]
    )
    print(json.dumps({"decision": "block", "reason": reason}))


if __name__ == "__main__":
    main()
