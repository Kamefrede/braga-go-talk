#!/usr/bin/env python3
"""Scoring and reporting for the linter-versus-AI-reviewer comparison.

Usage:
  score.py linter <size> <golangci-json> <seconds...>   -> one JSON record on stdout
  score.py pi <size> <pi-jsonl> <seconds>               -> one JSON record on stdout
  score.py text <size> <reviewer-text-file>             -> findings + score only
  score.py report <results-dir>                         -> writes results.json and results.md

A finding matches a planted violation when it names the same file and either
the line is within LINE_TOLERANCE of the answer's line (or of the constant's
definition line) or the key text is the same. Each violation is matched at
most once. A second finding on an already-matched violation is a duplicate,
not a false positive.
"""

import gzip
import json
import re
import statistics
import sys
from pathlib import Path

REVIEW = Path(__file__).resolve().parent
ANSWERS = json.loads((REVIEW / "diffs" / "answers.json").read_text())
LINE_TOLERANCE = 2

FINDING = re.compile(
    r"(?P<file>[\w./-]+\.go):(?P<line>\d+)(?::\d+)?"   # path:line[:col]
    r"[^\w\"'`]*"                                      # separator, e.g. ": " or " - "
    r"[\"'`]?(?P<key>[A-Za-z0-9_.-]+)"                  # the offending key
)


def parse_findings(text):
    findings = []
    for line in text.splitlines():
        m = FINDING.search(line)
        if m:
            findings.append({"file": m["file"], "line": int(m["line"]), "key": m["key"]})
    return findings


def same_file(a, b):
    return a == b or a.endswith("/" + b) or b.endswith("/" + a)


def matches(finding, answer):
    if not same_file(finding["file"], answer["file"]):
        return False
    lines = [answer["line"], *answer.get("alt_lines", [])]
    if any(abs(finding["line"] - n) <= LINE_TOLERANCE for n in lines):
        return True
    return finding.get("key") in (answer["key"], *answer.get("aliases", []))


def score(size, findings):
    answers = ANSWERS[size]["violations"]
    caught, false_positives, duplicates = set(), [], 0
    for f in findings:
        hit = next((i for i, a in enumerate(answers) if i not in caught and matches(f, a)), None)
        if hit is not None:
            caught.add(hit)
        elif any(matches(f, a) for a in answers):
            duplicates += 1
        else:
            false_positives.append(f)
    return {
        "total": len(answers),
        "caught": len(caught),
        "caught_keys": [answers[i]["key"] for i in sorted(caught)],
        "missed": [answers[i] for i in range(len(answers)) if i not in caught],
        "false_positives": false_positives,
        "duplicates": duplicates,
    }


def linter_record(size, json_path, seconds):
    report = json.loads(Path(json_path).read_text() or "{}")
    issues = report.get("Issues") or []
    all_findings = [{"file": i["Pos"]["Filename"], "line": i["Pos"]["Line"], "text": i["Text"]} for i in issues]
    findings = [f for f in all_findings if "kebab-case" in f["text"]]
    other_rules = [f for f in all_findings if "kebab-case" not in f["text"]]
    times = [float(s) for s in seconds]
    return {
        "reviewer": "sloglint",
        "size": size,
        "findings": findings,
        "other_rule_findings": other_rules,
        "seconds_runs": times,
        "seconds_median": statistics.median(times),
        "cost_usd": 0.0,
        **score(size, findings),
    }


def pi_usage(events):
    usage = {"input": 0, "output": 0, "cache_read": 0, "cache_write": 0, "cost_usd": 0.0}
    final_text, error = "", None
    for e in events:
        if e.get("type") != "message_end":
            continue
        msg = e.get("message") or {}
        if msg.get("role") != "assistant":
            continue
        u = msg.get("usage") or {}
        usage["input"] += u.get("input", 0)
        usage["output"] += u.get("output", 0)
        usage["cache_read"] += u.get("cacheRead", 0)
        usage["cache_write"] += u.get("cacheWrite", 0)
        usage["cost_usd"] += (u.get("cost") or {}).get("total", 0.0)
        if msg.get("stopReason") == "error":
            error = msg.get("errorMessage", "error")
        text = "".join(c.get("text", "") for c in msg.get("content", []) if c.get("type") == "text")
        if text.strip():
            final_text = text
    return usage, final_text, error


def read_jsonl(path):
    events = []
    data = Path(path).read_bytes()
    if str(path).endswith(".gz"):
        data = gzip.decompress(data)
    for raw in data.split(b"\n"):
        raw = raw.strip()
        if not raw:
            continue
        try:
            events.append(json.loads(raw))
        except json.JSONDecodeError:
            pass
    return events


def pi_record(size, jsonl_path, seconds):
    usage, text, error = pi_usage(read_jsonl(jsonl_path))
    findings = parse_findings(text)
    return {
        "reviewer": "pi+kimi-k3.1-pro",
        "size": size,
        "seconds": float(seconds),
        "tokens": usage,
        "cost_usd": usage["cost_usd"],
        "error": error,
        "answer_text": text,
        "findings": findings,
        **score(size, findings),
    }


def spread(values):
    if not values:
        return None
    return {
        "min": min(values),
        "median": statistics.median(values),
        "max": max(values),
        "stdev": statistics.pstdev(values) if len(values) > 1 else 0.0,
    }


def report(results_dir):
    results_dir = Path(results_dir)
    linter = {}
    for p in sorted(results_dir.glob("linter-*.json")):
        r = json.loads(p.read_text())
        linter[r["size"]] = r
    ai = {}
    for p in sorted(results_dir.glob("ai-*-run*.json")):
        r = json.loads(p.read_text())
        ai.setdefault(r["size"], []).append(r)

    summary = {}
    for size in ("small", "medium", "large"):
        row = {"changed_lines": ANSWERS[size]["changed_lines"], "violations": len(ANSWERS[size]["violations"])}
        if size in linter:
            l = linter[size]
            row["linter"] = {
                "seconds_median": l["seconds_median"],
                "cost_usd": 0.0,
                "caught": l["caught"],
                "false_positives": len(l["false_positives"]),
                "missed_keys": [m["key"] for m in l["missed"]],
            }
        runs = [r for r in ai.get(size, []) if not r.get("error")]
        if runs:
            row["ai"] = {
                "runs": len(runs),
                "failed_runs": len(ai[size]) - len(runs),
                "seconds": spread([r["seconds"] for r in runs]),
                "cost_usd": spread([r["cost_usd"] for r in runs]),
                "cost_usd_total": sum(r["cost_usd"] for r in runs),
                "caught": spread([r["caught"] for r in runs]),
                "false_positives": spread([len(r["false_positives"]) for r in runs]),
                "runs_with_all_caught_and_no_fp": sum(
                    1 for r in runs if r["caught"] == r["total"] and not r["false_positives"]),
                "most_missed": most_common([m["key"] for r in runs for m in r["missed"]]),
            }
        summary[size] = row

    (results_dir / "results.json").write_text(json.dumps(summary, indent=2) + "\n")
    (results_dir / "results.md").write_text(markdown(summary))
    print(markdown(summary))


def most_common(keys):
    counts = {}
    for k in keys:
        counts[k] = counts.get(k, 0) + 1
    return dict(sorted(counts.items(), key=lambda kv: -kv[1]))


def fmt_spread(s, unit="", digits=1):
    if s is None:
        return "-"
    if s["min"] == s["max"]:
        return f"{s['median']:.{digits}f}{unit}"
    median_digits = 1 if digits == 0 and s["median"] != int(s["median"]) else digits
    return f"{s['median']:.{median_digits}f}{unit} ({s['min']:.{digits}f}–{s['max']:.{digits}f})"


def markdown(summary):
    out = [
        "| Diff | Reviewer | Time | Cost | Caught | False positives | Clean runs |",
        "|---|---|---:|---:|---:|---:|---:|",
    ]
    for size, row in summary.items():
        label = f"{size} ({row['changed_lines']} lines)"
        total = row["violations"]
        if "linter" in row:
            l = row["linter"]
            out.append(f"| {label} | sloglint | {l['seconds_median']:.2f} s | $0 | "
                       f"{l['caught']}/{total} | {l['false_positives']} | - |")
        if "ai" in row:
            a = row["ai"]
            out.append(
                f"| {label} | Pi + Kimi K3.1 Pro, {a['runs']} runs | {fmt_spread(a['seconds'], ' s')} | "
                f"${a['cost_usd_total']:.3f} total, {fmt_spread(a['cost_usd'], '', 4)} per run | "
                f"{fmt_spread(a['caught'], '', 0)}/{total} | {fmt_spread(a['false_positives'], '', 0)} | "
                f"{a['runs_with_all_caught_and_no_fp']}/{a['runs']} |")
    out.append("")
    out.append("AI cells show the median, with min–max across runs in brackets. "
               "A clean run caught every violation with no false positive.")
    return "\n".join(out) + "\n"


def main():
    cmd, *args = sys.argv[1:]
    if cmd == "linter":
        print(json.dumps(linter_record(args[0], args[1], args[2:]), indent=2))
    elif cmd == "pi":
        print(json.dumps(pi_record(args[0], args[1], args[2]), indent=2))
    elif cmd == "text":
        findings = parse_findings(Path(args[1]).read_text())
        print(json.dumps({"findings": findings, **score(args[0], findings)}, indent=2))
    elif cmd == "report":
        report(args[0])
    else:
        sys.exit(f"unknown command {cmd}")


if __name__ == "__main__":
    main()
