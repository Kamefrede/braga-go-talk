#!/usr/bin/env python3
"""Builds diffs/{small,medium,large}.diff and diffs/answers.json from base/ and gen/*.tmpl.

A template line ending in `//!V:<key>` is a planted violation. The marker is
stripped from the output and its post-diff file:line is recorded in answers.json.
"""

import difflib
import json
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REVIEW = Path(__file__).resolve().parent.parent
BASE = REVIEW / "base"
GEN = REVIEW / "gen"
DIFFS = REVIEW / "diffs"
MARKER = re.compile(r"\s*//!V:(\S+)$")

SERVICE = "payments/service.go"
REFUND_ANCHOR = "func (s *Service) Refund("
REFUND_LOG_LINE = '\t\tslog.String("currency", p.Currency),\n'
REFUND_EXTRA_LINE = '\t\tslog.String("merchant-id", p.MerchantID),\n'


def template(name):
    return (GEN / name).read_text()


def with_capture(service):
    i = service.index(REFUND_ANCHOR)
    return service[:i] + template("small_capture.go.tmpl") + service[i:]


def with_refund_merchant(service):
    return service.replace(REFUND_LOG_LINE, REFUND_LOG_LINE + REFUND_EXTRA_LINE, 1)


def build(size):
    service = (BASE / SERVICE).read_text()
    files = {SERVICE: with_capture(service)}
    if size in ("medium", "large"):
        files[SERVICE] = with_refund_merchant(files[SERVICE])
        files["payments/payouts.go"] = template("medium_payouts.go.tmpl")
    if size == "large":
        files["payments/webhooks.go"] = template("large_webhooks.go.tmpl")
        files["payments/reconcile.go"] = template("large_reconcile.go.tmpl")
    return files


def kind_of(line, key):
    if ".With(" in line:
        return "logger-with"
    if "slog.Group(" in line:
        return "group"
    if re.search(r"slog\.[A-Z]\w*\(", line):
        return "attribute"
    if f'"{key}"' not in line:
        return "constant"
    return "key-value"


def case_of(key):
    return "snake_case" if "_" in key else "camelCase"


def strip_markers(path, text):
    clean, answers = [], []
    for n, line in enumerate(text.splitlines(keepends=True), start=1):
        m = MARKER.search(line.rstrip("\n"))
        if m:
            key = m.group(1)
            line = MARKER.sub("", line.rstrip("\n")) + "\n"
            answers.append({
                "file": path,
                "line": n,
                "key": key,
                "kind": kind_of(line, key),
                "case": case_of(key),
            })
        clean.append(line)
    for a in answers:
        if a["kind"] != "constant":
            continue
        for n, line in enumerate(clean, start=1):
            m = re.match(rf'\s*(?:const\s+)?(\w+)\s*=\s*"{re.escape(a["key"])}"', line)
            if m:
                a["alt_lines"] = [n]
                a["aliases"] = [m.group(1)]
    return "".join(clean), answers


def unified(path, old, new):
    old_lines = old.splitlines(keepends=True) if old else []
    fromfile = f"a/{path}" if old else "/dev/null"
    header = f"diff --git a/{path} b/{path}\n"
    if not old:
        header += "new file mode 100644\n"
    body = difflib.unified_diff(old_lines, new.splitlines(keepends=True), fromfile, f"b/{path}")
    return header + "".join(body)


def verify(files):
    with tempfile.TemporaryDirectory() as tmp:
        shutil.copytree(BASE, tmp, dirs_exist_ok=True)
        for path, text in files.items():
            (Path(tmp) / path).write_text(text)
        subprocess.run(["go", "vet", "./..."], cwd=tmp, check=True, env=None)


def main():
    DIFFS.mkdir(exist_ok=True)
    all_answers = {}
    for size in ("small", "medium", "large"):
        files, answers, chunks = {}, [], []
        for path, text in build(size).items():
            clean, found = strip_markers(path, text)
            files[path] = clean
            answers += found
            base_file = BASE / path
            old = base_file.read_text() if base_file.exists() else ""
            chunks.append(unified(path, old, clean))
        verify(files)
        diff = "".join(chunks)
        (DIFFS / f"{size}.diff").write_text(diff)
        changed = sum(1 for l in diff.splitlines()
                      if l[:1] in "+-" and not l.startswith(("+++", "---")))
        all_answers[size] = {"changed_lines": changed, "violations": answers}
        print(f"{size}: {changed} changed lines, {len(answers)} violations", file=sys.stderr)
    (DIFFS / "answers.json").write_text(json.dumps(all_answers, indent=2) + "\n")


if __name__ == "__main__":
    main()
