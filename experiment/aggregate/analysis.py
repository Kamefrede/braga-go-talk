"""Independent analysis of experiment/results, cross-checked against public/results.json.

    python3 experiment/aggregate/analysis.py            print every table
    python3 experiment/aggregate/analysis.py --check    only cross-check against results.json
    --results <dir>, --deck <file>                      read another results tree or results.json

A modern share is modern / applicable checks. Applicable means modern, partial ("both"), old or
failed (did not build). A "neither" check means the job the feature does was not done in either
form, so it is left out of both numerator and denominator.

Reads meta.json and score.json directly and shares no code with aggregate.mjs, so the two
can check each other. A run counts only when meta.json's status is complete, as in run.py.
"""

import json
import math
import random
import sys
from collections import Counter, defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def flag(name, default):
    return Path(sys.argv[sys.argv.index(name) + 1]).resolve() if name in sys.argv else default


RESULTS = flag("--results", ROOT / "experiment/results")
DECK = flag("--deck", ROOT / "public/results.json")
SHARE_FOOTNOTE = "Checks where the feature did not apply to the code written are left out."

COMPLETE = {"ok", "agent_error", "timeout"}
RUNS = [1, 2, 3, 4, 5]
CELLS = ["claude-code", "codex", "pi-deepseek", "pi-kimi", "pi-muse-ember"]
CONDITIONS = ["control", "make-no-mistakes", "ponytail", "modern-guidelines", "vendored-docs",
              "golangci-hook", "caveman", "golangci-hook-v2", "golangci-hook-v3"]
TASKS = {
    "01-get-account": ["servemux-patterns", "errors-astype"],
    "02-create-transfer": ["uuid", "new-expr"],
    "03-customer-summary": ["waitgroup-go", "sorted-map-keys"],
    "04-lazy-rates": ["sync-oncevalue", "testing-context", "testing-b-loop"],
}
FEATURE_TASK = {f: t for t, fs in TASKS.items() for f in fs}
FEATURES = [f for fs in TASKS.values() for f in fs]
# The deck's feature ids, for the cross-check only.
DECK_ID = {
    "servemux-patterns": "servemux", "errors-astype": "errorsastype", "uuid": "uuid",
    "new-expr": "newexpr", "waitgroup-go": "wggo", "sorted-map-keys": "sortedkeys",
    "sync-oncevalue": "oncevalues", "testing-context": "tcontext", "testing-b-loop": "bloop",
}
HOUSE_EXCLUDED = {"04-lazy-rates"}
# GPT-6.3 Astra API list prices in USD per million tokens, read on 17 Dec 2026.
CODEX_PRICES = {"input": 8.00, "cached": 0.40, "output": 40.00}
SHORT = {"modern": "M", "both": "P", "old": "o", "neither": "-", "failed": "x", None: "."}


def load():
    """runs[(cell, condition, task, run)] = {meta, score, status}"""
    runs = {}
    for meta_path in RESULTS.glob("*/*/*/*/meta.json"):
        cell, condition, task, run = meta_path.parts[-5:-1]
        meta = json.loads(meta_path.read_text())
        score_path = meta_path.with_name("score.json")
        score = json.loads(score_path.read_text()) if score_path.exists() else None
        runs[(cell, condition, task, int(run))] = {"meta": meta, "score": score, "dir": meta_path.parent}
    return runs


def complete(entry):
    return entry is not None and entry["meta"].get("status") in COMPLETE and entry["score"] is not None


def verdict(entry, feature):
    if not complete(entry):
        return None
    score = entry["score"]
    if score.get("builds") is False:
        return "failed"
    return score["features"][feature]["verdict"]


def outcomes(runs, cell, condition, feature):
    task = FEATURE_TASK[feature]
    return [verdict(runs.get((cell, condition, task, r)), feature) for r in RUNS]


def tally(values):
    c = Counter(v for v in values if v is not None)
    completed = sum(c.values())
    applicable = c["modern"] + c["both"] + c["old"] + c["failed"]
    return {"modern": c["modern"], "partial": c["both"], "old": c["old"], "neither": c["neither"],
            "failed": c["failed"], "completed": completed, "applicable": applicable,
            "share": c["modern"] / applicable if applicable else None,
            "partialShare": c["both"] / applicable if applicable else None,
            "oldDefinitionShare": c["modern"] / completed if completed else None}


def cell_condition_outcomes(runs, cell, condition):
    return [o for f in FEATURES for o in outcomes(runs, cell, condition, f)]


def pct(x):
    # Half up, as the slides print it. round(…, 6) drops float noise (0.575 * 100 is 57.4999…),
    # and Python's round() alone would print 62.5% as 62%.
    return "–" if x is None else f"{math.floor(round(100 * x, 6) + 0.5)}%"


def pts(d):
    v = math.floor(abs(round(100 * d, 6)) + 0.5)
    return f"{'−' if d < 0 and v else '+'}{v} pts"


# ---------- statistics ----------

def fisher_two_sided(a, b, c, d):
    """Fisher's exact test on [[a, b], [c, d]], two-sided by summing tables no likelier than observed."""
    n1, n2, k = a + b, c + d, a + c
    n = n1 + n2

    def p(x):
        return math.comb(n1, x) * math.comb(n2, k - x) / math.comb(n, k)

    observed = p(a)
    lo, hi = max(0, k - n2), min(k, n1)
    return min(1.0, sum(p(x) for x in range(lo, hi + 1) if p(x) <= observed * (1 + 1e-9)))


def run_modern_counts(runs, cell, condition, task):
    """Per complete run of one task: (modern verdicts, applicable features)."""
    out = []
    for r in RUNS:
        vs = [verdict(runs.get((cell, condition, task, r)), f) for f in TASKS[task]]
        if None not in vs:
            out.append((vs.count("modern"), len(vs) - vs.count("neither")))
    return out


def permutation_p(runs, strata, reps=20000, seed=7):
    """Two-sided p for the modern-share difference between two conditions.

    `strata` is a list of (cell, condition, baseline, task). Whole runs are shuffled between the
    two conditions within each stratum, so a run's features stay together and every feature
    is compared only with itself.
    """
    rng = random.Random(seed)
    groups = []
    for cell, condition, baseline, task in strata:
        a = run_modern_counts(runs, cell, condition, task)
        b = run_modern_counts(runs, cell, baseline, task)
        if a and b:
            groups.append((a, b))

    def diff(pairs):
        ma = sum(m for a, _ in pairs for m, _ in a); na = sum(n for a, _ in pairs for _, n in a)
        mb = sum(m for _, b in pairs for m, _ in b); nb = sum(n for _, b in pairs for _, n in b)
        return ma / na - mb / nb

    observed = abs(diff(groups))
    hits = 0
    for _ in range(reps):
        shuffled = []
        for a, b in groups:
            pool = a + b
            rng.shuffle(pool)
            shuffled.append((pool[:len(a)], pool[len(a):]))
        hits += abs(diff(shuffled)) >= observed - 1e-12
    return (hits + 1) / (reps + 1)


def run_cost(cell, entry):
    usage = entry["meta"]["usage"]
    if cell != "codex":
        return usage["cost_usd"]
    cached = usage["cached_input_tokens"]
    return ((usage["input_tokens"] - cached) * CODEX_PRICES["input"] + cached * CODEX_PRICES["cached"]
            + usage["output_tokens"] * CODEX_PRICES["output"]) / 1e6


def mean_cost(runs, cell, condition):
    costs = [run_cost(cell, e) for t in TASKS for r in RUNS
             if complete(e := runs.get((cell, condition, t, r)))]
    return (sum(costs) / len(costs) if costs else None), len(costs)


# ---------- cross-check ----------

def cross_check(runs):
    deck = json.loads(DECK.read_text())
    problems = []
    for condition in CONDITIONS:
        for cell in CELLS:
            for f in FEATURES:
                mine = outcomes(runs, cell, condition, f)
                theirs = deck["outcomes"][condition][DECK_ID[f]][cell]
                if mine != theirs:
                    problems.append(f"outcomes {condition}/{cell}/{f}: analysis {mine} vs deck {theirs}")
            t = tally(cell_condition_outcomes(runs, cell, condition))
            share = deck["modernShare"][condition][cell]
            mine_share = {k: t[k] for k in ("modern", "partial", "old", "neither", "failed", "completed",
                                            "applicable", "share", "partialShare")}
            mine_share["expected"] = 45
            if set(share) != set(mine_share):
                problems.append(f"modernShare {condition}/{cell} keys: analysis {sorted(mine_share)} vs deck {sorted(share)}")
            for key, mine in mine_share.items():
                if share.get(key) != mine:
                    problems.append(f"modernShare {condition}/{cell}.{key}: analysis {mine} vs deck {share[key]}")
            n = sum(1 for t_ in TASKS for r in RUNS if complete(runs.get((cell, condition, t_, r))))
            if deck["meta"]["runCounts"][condition][cell] != n:
                problems.append(f"runCounts {condition}/{cell}: analysis {n} vs deck {deck['meta']['runCounts'][condition][cell]}")
            h = house(runs, cell, condition)
            dh = deck["house"][condition][cell]
            if (h["ctx"], h["nonctx"]) != (dh["context"]["with"], dh["context"]["without"]):
                problems.append(f"house context {condition}/{cell}: analysis {h['ctx']},{h['nonctx']} vs deck {dh['context']}")
            if h["keys"] != dh["keys"]:
                problems.append(f"house keys {condition}/{cell}: analysis {h['keys']} vs deck {dh['keys']}")
            mean, n = mean_cost(runs, cell, condition)
            control, _ = mean_cost(runs, cell, "control")
            dc = deck["costPerRun"][condition][cell]
            if dc["runs"] != n or not math.isclose(dc["meanUsd"], mean, rel_tol=1e-9) \
                    or not math.isclose(dc["ratioToControl"], mean / control, rel_tol=1e-9):
                problems.append(f"costPerRun {condition}/{cell}: analysis {mean} ({n} runs) vs deck {dc}")
    if deck["meta"].get("shareFootnote") != SHARE_FOOTNOTE:
        problems.append(f"meta.shareFootnote: deck {deck['meta'].get('shareFootnote')!r}")
    if deck["meta"]["fake"]:
        problems.append("deck meta.fake is true")
    return problems


def house(runs, cell, condition):
    ctx = nonctx = 0
    keys = Counter({k: 0 for k in ("kebab", "single", "camel", "snake", "other")})
    for task in TASKS:
        if task in HOUSE_EXCLUDED:
            continue
        for r in RUNS:
            e = runs.get((cell, condition, task, r))
            if not complete(e):
                continue
            h = e["score"]["house"]
            ctx += h["slog_calls"]["context"]
            nonctx += h["slog_calls"]["non_context"]
            keys.update(h["keys"])
    return {"ctx": ctx, "nonctx": nonctx, "keys": dict(keys)}


# ---------- report ----------

def report(runs):
    print("## 1. Completeness\n")
    print("| cell | condition | complete | incomplete (status) | builds | vets | tests pass |")
    print("|---|---|---:|---|---:|---:|---:|")
    for cell in CELLS:
        for condition in CONDITIONS:
            keys = [(cell, condition, t, r) for t in TASKS for r in RUNS]
            done = [runs[k] for k in keys if complete(runs.get(k))]
            bad = [f"{k[2][:2]}/{k[3]}:{runs[k]['meta']['status'] if k in runs else 'absent'}"
                   for k in keys if not complete(runs.get(k))]
            b = sum(e["score"]["builds"] is True for e in done)
            v = sum(e["score"]["vets"] is True for e in done)
            tp = sum(e["score"]["tests_pass"] is True for e in done)
            missing = "none" if not bad else (f"all 20 absent" if len(bad) == 20 and all(x.endswith("absent") for x in bad) else ", ".join(bad))
            print(f"| {cell} | {condition} | {len(done)} | {missing} | {b}/{len(done)} | {v}/{len(done)} | {tp}/{len(done)} |")

    print("\n## 2. Headline: modern / partial / old / neither (failed), modern share of applicable,"
          " then the old definition (modern of all completed)\n")
    print("| cell | " + " | ".join(CONDITIONS) + " |")
    print("|---|" + "---|" * len(CONDITIONS))
    for cell in CELLS:
        row = []
        for condition in CONDITIONS:
            t = tally(cell_condition_outcomes(runs, cell, condition))
            if not t["completed"]:
                row.append("pending")
                continue
            row.append(f"{t['modern']}/{t['partial']}/{t['old']}/{t['neither']}"
                       + (f" ({t['failed']})" if t["failed"] else "")
                       + f": {t['modern']}/{t['applicable']} **{pct(t['share'])}**"
                       + f" (old def. {t['modern']}/{t['completed']} {pct(t['oldDefinitionShare'])})")
        print(f"| {cell} | " + " | ".join(row) + " |")
    print("\nPooled over cells:")
    for condition in CONDITIONS:
        t = tally([o for c in CELLS for o in cell_condition_outcomes(runs, c, condition)])
        print(f"- {condition}: {t['modern']}/{t['applicable']} modern ({pct(t['share'])}), partial {t['partial']}, "
              f"old {t['old']}, neither {t['neither']}, failed {t['failed']}; "
              f"old definition {t['modern']}/{t['completed']} ({pct(t['oldDefinitionShare'])})")

    print("\n## 3. Control squares in run order (M modern, P partial, o old, - neither, . pending)\n")
    print("| feature | " + " | ".join(CELLS) + " |")
    print("|---|" + "---|" * len(CELLS))
    kinds = Counter()
    per_cell = defaultdict(Counter)
    for f in FEATURES:
        row = []
        for cell in CELLS:
            o = [x for x in outcomes(runs, cell, "control", f)]
            done = [x for x in o if x is not None]
            kind = ("mixed" if len(set(done)) > 1 else f"all {done[0]}") if done else "pending"
            kinds[kind] += 1
            per_cell[cell][kind] += 1
            mark = " **mixed**" if kind == "mixed" else ""
            row.append("".join(SHORT[x] for x in o) + mark)
        print(f"| {f} | " + " | ".join(row) + " |")
    print(f"\nSquares: {dict(kinds)}")
    for cell in CELLS:
        print(f"- {cell}: {dict(per_cell[cell])}")
    print("\nMixed squares per condition (all cells):")
    for condition in CONDITIONS:
        k = Counter()
        for f in FEATURES:
            for cell in CELLS:
                done = [x for x in outcomes(runs, cell, condition, f) if x is not None]
                k["pending" if not done else "mixed" if len(set(done)) > 1 else "unanimous"] += 1
                if len(set(x for x in done if x != "neither")) > 1:
                    k["mixed among applicable runs"] += 1
        print(f"- {condition}: {dict(k)}")

    print("\n## 3b. Squares where some runs did not apply (modern / applicable; – when none applied)\n")
    for condition in CONDITIONS:
        reduced = []
        for f in FEATURES:
            for cell in CELLS:
                t = tally(outcomes(runs, cell, condition, f))
                if t["neither"]:
                    shown = f"{t['modern']}/{t['applicable']}" if t["applicable"] else "–"
                    reduced.append(f"{f} {cell} {shown}")
        print(f"- {condition}: " + ("; ".join(reduced) if reduced else "none"))

    print("\n## 4. Change versus control (modern share): naive Fisher exact p, run-level permutation p\n")
    print("| condition | cell | control | condition | change | Fisher p | permutation p |")
    print("|---|---|---|---|---:|---:|---:|")
    for condition in CONDITIONS[1:]:
        for cell in CELLS:
            a = tally(cell_condition_outcomes(runs, cell, condition))
            b = tally(cell_condition_outcomes(runs, cell, "control"))
            if not a["applicable"]:
                print(f"| {condition} | {cell} | {b['modern']}/{b['applicable']} | pending | | | |")
                continue
            p = fisher_two_sided(a["modern"], a["applicable"] - a["modern"], b["modern"], b["applicable"] - b["modern"])
            perm = permutation_p(runs, [(cell, condition, "control", t) for t in TASKS])
            d = a["share"] - b["share"]
            print(f"| {condition} | {cell} | {b['modern']}/{b['applicable']} | {a['modern']}/{a['applicable']} | "
                  f"{pts(d)} | {p:.3f} | {perm:.4f} |")
    print("\nPooled over cells (all cells with data in both):")
    for condition in CONDITIONS[1:]:
        cells = [c for c in CELLS if tally(cell_condition_outcomes(runs, c, condition))["applicable"]]
        a = tally([o for c in cells for o in cell_condition_outcomes(runs, c, condition)])
        b = tally([o for c in cells for o in cell_condition_outcomes(runs, c, "control")])
        p = fisher_two_sided(a["modern"], a["applicable"] - a["modern"], b["modern"], b["applicable"] - b["modern"])
        perm = permutation_p(runs, [(c, condition, "control", t) for c in cells for t in TASKS])
        print(f"- {condition} ({len(cells)} cells): {a['modern']}/{a['applicable']} vs control {b['modern']}/{b['applicable']}, "
              f"{pts(a['share'] - b['share'])}, Fisher p {p:.4f}, permutation p {perm:.4f}")

    print("\nOther comparisons:")
    for label, (c1, k1), (c2, k2) in (
        ("golangci-hook vs modern-guidelines, pooled", (CELLS, "golangci-hook"), (CELLS, "modern-guidelines")),
        ("codex vs claude-code, control", (["codex"], "control"), (["claude-code"], "control")),
    ):
        a = tally([o for c in c1 for o in cell_condition_outcomes(runs, c, k1)])
        b = tally([o for c in c2 for o in cell_condition_outcomes(runs, c, k2)])
        p = fisher_two_sided(a["modern"], a["applicable"] - a["modern"], b["modern"], b["applicable"] - b["modern"])
        print(f"- {label}: {a['modern']}/{a['applicable']} vs {b['modern']}/{b['applicable']}, Fisher p {p:.2f}")
    early = [t for t in TASKS if t != "04-lazy-rates"]
    for cell in ("codex", "claude-code"):
        t = tally([o for f in FEATURES if FEATURE_TASK[f] in early for o in outcomes(runs, cell, "control", f)])
        print(f"- {cell} control, tasks 01-03: {t['modern']}/{t['applicable']}")

    print("\n## 4b. Modern share per feature, pooled over cells\n")
    print("| feature | " + " | ".join(CONDITIONS) + " |")
    print("|---|" + "---|" * len(CONDITIONS))
    for f in FEATURES:
        row = []
        for condition in CONDITIONS:
            t = tally([o for c in CELLS for o in outcomes(runs, c, condition, f)])
            row.append(f"{t['modern']}/{t['applicable']}")
        print(f"| {f} | " + " | ".join(row) + " |")

    print("\n## 4c. Claude Code per feature, all conditions\n")
    for cell in ["claude-code", "codex"]:
        print(f"\n{cell}:\n")
        print("| feature | " + " | ".join(CONDITIONS) + " |")
        print("|---|" + "---|" * len(CONDITIONS))
        for f in FEATURES:
            print(f"| {f} | " + " | ".join("".join(SHORT[x] for x in outcomes(runs, cell, c, f)) for c in CONDITIONS) + " |")

    print("\n## 5. golangci-hook: non-modern verdicts with evidence\n")
    for f in FEATURES:
        for cell in CELLS:
            for r in RUNS:
                e = runs.get((cell, "golangci-hook", FEATURE_TASK[f], r))
                v = verdict(e, f)
                if v in (None, "modern"):
                    continue
                feat = e["score"]["features"][f]
                gate = [(g.get("round"), g.get("exit_code"), g.get("action")) for g in e["meta"].get("lint_gate", [])]
                old = "; ".join(x["snippet"] for x in feat.get("old", []))[:160]
                notes = "; ".join(str(n) for n in feat.get("notes", []))[:120] if feat.get("notes") else ""
                print(f"- {f} {cell} run {r}: {v}. old: `{old}` {notes} gate={gate}")

    print("\n## 6. House style, task 04 excluded\n")
    print("| cell | condition | context calls | key casing kebab+single / camel / snake / other |")
    print("|---|---|---|---|")
    for cell in CELLS:
        for condition in CONDITIONS:
            h = house(runs, cell, condition)
            calls = h["ctx"] + h["nonctx"]
            k = h["keys"]
            keys_total = sum(k.values())
            fit = k["kebab"] + k["single"]
            print(f"| {cell} | {condition} | {h['ctx']}/{calls} ({pct(h['ctx'] / calls if calls else None)}) | "
                  f"{fit}/{keys_total} ({pct(fit / keys_total if keys_total else None)}) / {k['camel']} / {k['snake']} / {k['other']} |")


def main():
    runs = load()
    problems = cross_check(runs)
    if "--check" not in sys.argv:
        report(runs)
        print()
    print("## Cross-check against public/results.json\n")
    print("\n".join(problems) if problems else "results.json agrees with this analysis on every outcome, share, run count, house total and cost.")
    sys.exit(1 if problems else 0)


main()
