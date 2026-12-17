#!/usr/bin/env python3
"""Run the Go staleness experiment: cells x conditions x tasks x runs.

Subcommands:
  run      run every selected job that is not complete yet (resume is automatic)
  rescore  run the scorer again over stored workspaces
  summary  print per cell/condition totals and per-cell cost from stored meta.json files
  cells    print the cell table as JSON (the aggregator reads it)

See experiment/run/README.md.
"""

import argparse
import concurrent.futures
import gzip
import json
import os
import pathlib
import random
import re
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile
import threading
import time

RUN_DIR = pathlib.Path(__file__).resolve().parent
EXPERIMENT = RUN_DIR.parent
REPO = EXPERIMENT.parent
CONDITIONS_DIR = EXPERIMENT / "conditions"
HOOKS_DIR = RUN_DIR / "hooks"

CONDITIONS = ["control", "make-no-mistakes", "caveman", "modern-guidelines", "vendored-docs", "golangci-hook",
              "ponytail", "golangci-hook-v2", "golangci-hook-v3"]
COMPLETE = {"ok", "agent_error", "timeout"}
RATE_LIMIT = re.compile(
    r"rate[ _-]?limit|too many requests|usage limit|hit your limit|overloaded|quota exceeded|\b429\b|\b529\b",
    re.IGNORECASE,
)
LARGE_FILE = 2 * 1024 * 1024
NEUTRAL_EMAIL = "agent@example.invalid"

# One entry per OpenRouter model run through the Pi harness. Prices and hosts were read
# from openrouter.ai/api/v1/models and /models/<id>/endpoints on 16 Dec 2026.
#   catalog: a models.json entry for a model missing from Pi 1.8.0's bundled catalog. It is
#            merged into the built-in openrouter provider, the documented way.
#   routing: compat.openRouterRouting, set through a models.json modelOverrides entry. Pi's
#            openai-completions API sends it as OpenRouter's `provider` field. max_price only
#            filters hosts: OpenRouter's default routing, which keeps a conversation on its
#            cache-warm host, stays on. `sort` and `order` would bypass it.
PI_CELLS = {
    # Routing left at OpenRouter's default: its 120 runs finished before routing was added.
    "pi-deepseek": {
        "model": "deepseek/deepseek-v4.1-flash-1214",
        "label": "pi + DeepSeek",
        "parallel": 4,
        # Mirrors the bundled deepseek-v4.1-flash-1017 entry.
        "catalog": {
            "id": "deepseek/deepseek-v4.1-flash-1214",
            "name": "DeepSeek: DeepSeek V4.1 Flash 1214",
            "api": "openai-completions",
            "reasoning": True,
            "thinkingLevelMap": {"off": "none", "minimal": None, "low": "low", "medium": None,
                                 "high": "high", "xhigh": None, "max": "max"},
            "input": ["text", "image"],
            "cost": {"input": 0.035, "output": 0.22, "cacheRead": 0.001, "cacheWrite": 0},
            "contextWindow": 1048576,
            "maxTokens": 131072,
            "compat": {"thinkingFormat": "openrouter", "supportsStrictMode": True,
                       "sendSessionAffinityHeaders": True,
                       "requiresReasoningContentOnAssistantMessages": True},
        },
    },
    # 44 hosts from 0.1995/8.0 to 4.60/23.0. The cap keeps relace/prime and wafer/us.
    "pi-kimi": {
        "model": "moonshotai/kimi-k3.1-pro",
        "label": "pi + Kimi K3.1",
        "parallel": 4,
        "routing": {"max_price": {"prompt": 0.21, "completion": 8.1}},
    },
    # 5 hosts, all at the headline price. The cap guards against a pricier host appearing.
    "pi-muse-spark": {
        "model": "meta/muse-spark-open",
        "label": "pi + Muse Spark",
        "parallel": 4,
        "routing": {"max_price": {"prompt": 1.25, "completion": 4.25}},
    },
    # 2 hosts (Meta, Google Vertex), both at the headline price.
    "pi-muse-ember": {
        "model": "meta/muse-ember-1.1",
        "label": "pi + Muse Ember",
        "parallel": 4,
        "routing": {"max_price": {"prompt": 0.07, "completion": 0.35}},
        # Mirrors the bundled meta/muse-ember entry. maxTokens is OpenRouter's
        # top_provider.max_completion_tokens, as it is for the bundled entry.
        "catalog": {
            "id": "meta/muse-ember-1.1",
            "name": "Meta: Muse Ember 1.1",
            "api": "openai-completions",
            "reasoning": True,
            "thinkingLevelMap": {"off": None, "minimal": "minimal", "low": "low", "medium": "medium",
                                 "high": "high", "xhigh": "xhigh", "max": "max"},
            "input": ["text", "image"],
            "cost": {"input": 0.07, "output": 0.35, "cacheRead": 0.002, "cacheWrite": 0},
            "contextWindow": 1048576,
            "maxTokens": 943718,
            "compat": {"thinkingFormat": "openrouter", "supportsStrictMode": True,
                       "sendSessionAffinityHeaders": True},
        },
    },
    # No routing: Pi runs this model on its anthropic-messages API, which never sends
    # OpenRouter's `provider` field. All 5 hosts charge the headline price anyway.
    "pi-haiku": {
        "model": "anthropic/claude-haiku-5.5",
        "label": "pi + Haiku 5.5",
        "parallel": 4,
    },
    # 6 hosts. The cap drops openai/fast (2x price). openai/flex (0.5x) is only eligible
    # through the :floor variant, so default routing does not use it.
    "pi-gpt-luna": {
        "model": "openai/gpt-6-luna",
        "label": "pi + GPT-6 Luna",
        "parallel": 4,
        "routing": {"max_price": {"prompt": 0.1, "completion": 0.5}},
    },
}
CELLS = {
    "claude-code": {"model": "claude-opus-5-5", "label": "Claude Code", "parallel": 2},
    "codex": {"model": "gpt-5.6-luna", "label": "Codex", "parallel": 2},
    **PI_CELLS,
}

print_lock = threading.Lock()


def say(msg):
    with print_lock:
        print(time.strftime("%H:%M:%S"), msg, flush=True)


def sh(args, **kw):
    return subprocess.run(args, capture_output=True, text=True, **kw)


def cell_model(cell):
    if cell == "codex":
        return os.environ.get("CODEX_MODEL", CELLS["codex"]["model"])
    return CELLS[cell]["model"]


def which(name):
    """Like shutil.which, but skips mise shims: they need mise's own environment to resolve."""
    for d in os.environ.get("PATH", "").split(os.pathsep):
        candidate = pathlib.Path(d) / name
        if "mise/shims" not in d and candidate.is_file() and os.access(candidate, os.X_OK):
            return str(candidate)
    return None


# ---------------------------------------------------------------- environment


class Host:
    """Facts about this machine, gathered once: tool paths, versions, scrub list."""

    def __init__(self, args):
        self.args = args
        self.real_home = pathlib.Path.home()
        self.go = which("go")
        self.git = which("git")
        self.python = which("python3")
        self.lint_bin = os.environ.get("LINT_BIN") or (str(RUN_DIR / "bin" / "golangci-lint") if (RUN_DIR / "bin" / "golangci-lint").exists() else which("golangci-lint"))
        self.claude = which("claude")
        self.codex = which("codex")
        self.pi = which("pi")
        self.node = which("node")
        go_env = json.loads(sh([self.go, "env", "-json"]).stdout)
        self.go_env = {k: go_env[k] for k in ("GOPATH", "GOMODCACHE", "GOCACHE")}
        self.cache = pathlib.Path(tempfile.gettempdir()) / "xdg-cache"
        self.cache.mkdir(exist_ok=True)
        self.versions = {
            "go": sh([self.go, "version"]).stdout.strip(),
            "golangci-lint": sh([self.lint_bin, "version"]).stdout.strip() if self.lint_bin else None,
            "claude-code": sh([self.claude, "--version"]).stdout.strip() if self.claude else None,
            "codex": sh([self.codex, "--version"]).stdout.strip() if self.codex else None,
            "pi": sh([self.pi, "--version"]).stdout.strip() if self.pi else None,
        }
        self.scrub = self._scrub_list()

    def _scrub_list(self):
        """Personal strings to remove from stored files. Values are never printed."""
        found = set()
        for key in ("user.name", "user.email"):
            value = sh([self.git, "config", "--global", key]).stdout.strip()
            if value:
                found.add(value)
        if self.claude:
            status = sh([self.claude, "auth", "status"])
            try:
                info = json.loads(status.stdout)
                for key in ("email", "orgName", "orgId", "storedLoginOrganizationUuid"):
                    if info.get(key):
                        found.add(info[key])
            except json.JSONDecodeError:
                pass
        for extra in os.environ.get("EXP_SCRUB", "").split(","):
            if extra.strip():
                found.add(extra.strip())
        key = os.environ.get("OPENROUTER_API_KEY")
        if key:
            found.add(key)
        user = os.environ.get("USER", "")
        ordered = sorted(found, key=len, reverse=True)
        return [(str(self.real_home), "/Users/user")] + [(s, "[redacted]") for s in ordered] + (
            [(user, "user")] if len(user) >= 4 else []
        )

    def base_env(self, home):
        path_dirs = []
        for tool in (self.go, self.git, self.python, self.node, self.lint_bin, self.claude, self.codex, self.pi):
            if tool:
                d = str(pathlib.Path(tool).parent)
                if d not in path_dirs:
                    path_dirs.append(d)
        path_dirs += [str(pathlib.Path(self.go_env["GOPATH"]) / "bin"), "/opt/homebrew/bin",
                      "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"]
        env = {
            "PATH": ":".join(dict.fromkeys(path_dirs)),
            "HOME": str(home),
            "USER": os.environ.get("USER", "user"),
            "LOGNAME": os.environ.get("USER", "user"),
            "SHELL": "/bin/bash",
            "TMPDIR": tempfile.gettempdir(),
            "LANG": "en_US.UTF-8",
            "TERM": "dumb",
            "GOENV": "off",
            "GOTOOLCHAIN": "local",
            "GOPROXY": "https://proxy.golang.org,direct",
            "GOSUMDB": "sum.golang.org",
            "GOLANGCI_LINT_CACHE": str(self.cache / "golangci-lint"),
            "XDG_CACHE_HOME": str(self.cache),
            "GIT_CONFIG_NOSYSTEM": "1",
            **self.go_env,
        }
        return env


def scrub_text(text, host):
    for needle, replacement in host.scrub:
        text = text.replace(needle, replacement)
    text = re.sub(r"sk-(or-v1-|ant-|proj-)?[A-Za-z0-9_\-]{20,}", "[redacted-key]", text)
    text = re.sub(r"(?i)(bearer\s+)[A-Za-z0-9._\-]{20,}", r"\1[redacted]", text)
    return text


def write_stored(dst, text):
    """Stored files are final as written: empty ones are left out and .gz names are gzipped."""
    if not text:
        return
    dst = pathlib.Path(dst)
    if dst.suffix == ".gz":
        with gzip.open(dst, "wt") as f:
            f.write(text)
    else:
        dst.write_text(text)


def read_stored(path):
    path = pathlib.Path(path)
    if path.suffix == ".gz":
        with gzip.open(path, "rt", errors="replace") as f:
            return f.read()
    return path.read_text(errors="replace")


def scrub_file(src, dst, host):
    data = pathlib.Path(src).read_text(errors="replace") if pathlib.Path(src).exists() else ""
    write_stored(dst, scrub_text(data, host))


# ---------------------------------------------------------------- jobs


class Job:
    def __init__(self, cell, condition, task, run, args):
        self.cell, self.condition, self.task, self.run = cell, condition, task, run
        self.dir = pathlib.Path(args.results) / cell / condition / task.name / str(run)

    @property
    def label(self):
        return f"{self.cell}/{self.condition}/{self.task.name}/{self.run}"

    def status(self):
        meta = self.dir / "meta.json"
        if not meta.exists():
            return None
        return json.loads(meta.read_text()).get("status")


def select(values, allowed, kind):
    if not values:
        return list(allowed)
    picked = [v.strip() for v in values.split(",") if v.strip()]
    unknown = [v for v in picked if v not in allowed]
    if unknown:
        sys.exit(f"unknown {kind}: {', '.join(unknown)} (choose from {', '.join(allowed)})")
    return picked


def parse_runs(spec, default):
    if not spec:
        return list(range(1, default + 1))
    runs = []
    for part in spec.split(","):
        if "-" in part:
            lo, hi = part.split("-")
            runs += range(int(lo), int(hi) + 1)
        else:
            runs.append(int(part))
    return runs


def discover_tasks(args):
    tasks_dir = pathlib.Path(args.tasks_dir)
    tasks = sorted(p for p in tasks_dir.iterdir() if (p / "prompt.md").is_file()) if tasks_dir.is_dir() else []
    if args.tasks:
        wanted = [t.strip() for t in args.tasks.split(",")]
        tasks = [t for t in tasks if any(t.name == w or t.name.startswith(w + "-") for w in wanted)]
    return tasks


def build_jobs(args):
    cells = select(args.cells, CELLS, "cell")
    conditions = select(args.conditions, CONDITIONS, "condition")
    tasks = discover_tasks(args)
    if not tasks:
        sys.exit(f"no tasks found under {args.tasks_dir} (expected <nn>-<slug>/prompt.md)")
    runs = parse_runs(args.runs, 5)
    jobs = [Job(c, cond, t, r, args) for r in runs for t in tasks for cond in conditions for c in cells]
    return jobs, cells


def manifest(condition):
    return json.loads((CONDITIONS_DIR / condition / "manifest.json").read_text())


# ---------------------------------------------------------------- workspace


def copy_overlay(condition, ws, args):
    """Files the condition adds to the workspace before the base commit."""
    m = manifest(condition)
    added = []
    if m.get("overlay"):
        src = CONDITIONS_DIR / condition / m["overlay"]
        shutil.copytree(src, ws, dirs_exist_ok=True)
        added += [str(p.relative_to(src)) for p in src.rglob("*") if p.is_file()]
    if m.get("overlay_from"):
        lint_dir = pathlib.Path(args.lint_dir)
        for name in (".golangci.yml", "go.work", "gorules"):
            src = lint_dir / name
            if src.is_dir():
                shutil.copytree(src, ws / name, dirs_exist_ok=True)
                added += [f"{name}/{p.relative_to(src)}" for p in src.rglob("*") if p.is_file()]
            elif src.is_file():
                shutil.copy2(src, ws / name)
                added.append(name)
        if ".golangci.yml" not in added:
            raise RuntimeError(f"{lint_dir}/.golangci.yml is missing")
    return sorted(added)


def git(ws, *args, env=None):
    return subprocess.run(["git", *args], cwd=ws, capture_output=True, text=True, env=env, check=True).stdout


def make_workspace(job, args, aux, host):
    # Resolved: macOS $TMPDIR is behind a symlink, and golangci-lint's --new-from-rev filter
    # silently drops every issue when the working directory is a symlinked path.
    ws_root = pathlib.Path(tempfile.mkdtemp(prefix="w")).resolve()
    ws = ws_root / pathlib.Path(args.bank).name
    shutil.copytree(args.bank, ws, ignore=shutil.ignore_patterns(".git"))
    overlay = copy_overlay(job.condition, ws, args)
    gitconfig = aux / "gitconfig"
    gitconfig.write_text(f"[user]\n\tname = agent\n\temail = {NEUTRAL_EMAIL}\n[init]\n\tdefaultBranch = main\n")
    env = {**host.base_env(aux / "home"), "GIT_CONFIG_GLOBAL": str(gitconfig)}
    git(ws, "init", "-q", env=env)
    git(ws, "add", "-A", env=env)
    git(ws, "commit", "-q", "-m", "Initial commit", env=env)
    base = git(ws, "rev-parse", "HEAD", env=env).strip()
    return ws_root, ws, base, overlay, env


# ---------------------------------------------------------------- harnesses


def stage(aux, src, name):
    """Copy a condition asset under the run's temp dir. Paths can reach the model (skill
    listings, hook feedback), so they must not name the experiment."""
    dst = aux / "tools" / name
    dst.parent.mkdir(parents=True, exist_ok=True)
    if pathlib.Path(src).is_dir():
        shutil.copytree(src, dst)
    else:
        shutil.copy2(src, dst)
    return dst


def lint_env(aux, host, base):
    return {
        "LINT_GATE_BASE": base,
        "LINT_GATE_BIN": host.lint_bin,
        "LINT_GATE_STATE": str(aux / "lint-gate.state"),
        "LINT_GATE_LOG": str(aux / "lint-gate.jsonl"),
        "LINT_GATE_MAX_ROUNDS": str(manifest("golangci-hook").get("max_rounds", 3)),
        "LINT_GATE_SCRIPT": str(stage(aux, HOOKS_DIR / "lint_gate.py", "lint_gate.py")),
    }


def caveman_assets(aux):
    """The caveman skill directory and its activation script, staged side by side."""
    skills = stage(aux, CONDITIONS_DIR / "caveman" / "skills", "skills")
    activate = stage(aux, CONDITIONS_DIR / "caveman" / "activate.sh", "activate.sh")
    return skills / "caveman", activate


def caveman_text(aux, activate):
    out = sh(["sh", str(activate)]).stdout
    path = aux / "tools" / "caveman-activation.md"
    path.write_text(out)
    return path


def modern_plugin(aux):
    return stage(aux, CONDITIONS_DIR / "modern-guidelines" / "marketplace", "marketplace") / "plugin"


def ponytail_plugin(aux):
    return stage(aux, CONDITIONS_DIR / "ponytail" / "marketplace", "ponytail") / "plugin"


def codex_plugin_install(host, env, aux, market, plugin):
    for step in (["plugin", "marketplace", "add", str(market)], ["plugin", "add", plugin]):
        res = subprocess.run([host.codex, *step], env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL)
        (aux / "codex-plugin-setup.txt").open("a").write(f"$ codex {' '.join(step)}\n{res.stdout}{res.stderr}\n")
        if res.returncode != 0:
            raise RuntimeError(f"codex {' '.join(step)} failed: {res.stderr.strip()[:500]}")


def claude_command(job, prompt, ws, base, aux, host, env):
    model = CELLS["claude-code"]["model"]
    cmd = [host.claude, "-p", prompt, "--model", model, "--output-format", "stream-json", "--verbose",
           "--setting-sources", "project,local", "--strict-mcp-config", "--no-session-persistence",
           "--permission-mode", "bypassPermissions"]
    env = {**env, "HOME": str(host.real_home), "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "DISABLE_AUTOUPDATER": "1"}
    mech = manifest(job.condition)["mechanism"]
    hook = None
    if mech == "caveman":
        skill, activate = caveman_assets(aux)
        plugin = aux / "tools" / "caveman-plugin"
        (plugin / ".claude-plugin").mkdir(parents=True)
        shutil.copytree(skill.parent, plugin / "skills")
        (plugin / ".claude-plugin" / "plugin.json").write_text(json.dumps({
            "name": "caveman", "version": "5.1.0-skill-only", "skills": "./skills/",
            "hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": f"sh '{activate}'", "timeout": 30}]}]},
        }, indent=2))
        cmd += ["--plugin-dir", str(plugin)]
        hook = "plugin SessionStart hook (caveman activation)"
    elif mech == "modern-guidelines":
        cmd += ["--plugin-dir", str(modern_plugin(aux))]
    elif mech == "ponytail":
        plugin = ponytail_plugin(aux)
        # The plugin's hooks.json points CLAUDE_CONFIG_DIR here, away from the real ~/.claude.
        # An empty nudge flag is the state after ponytail's first session: no statusline offer.
        state = plugin.parent / "state"
        state.mkdir()
        (state / ".ponytail-statusline-nudged").write_text("")
        cmd += ["--plugin-dir", str(plugin)]
        hook = "plugin SessionStart + SubagentStart hooks (ponytail activation)"
    elif mech == "lint-hook":
        env.update(lint_env(aux, host, base))
        settings = {"hooks": {"Stop": [{"hooks": [
            {"type": "command", "command": f"python3 '{env['LINT_GATE_SCRIPT']}'", "timeout": 900}]}]}}
        cmd += ["--settings", json.dumps(settings)]
        hook = "Claude Code Stop hook via --settings"
    return cmd, env, model, hook


def codex_command(job, prompt, ws, base, aux, host, env):
    model = cell_model("codex")
    home = aux / "home"
    codex_home = aux / "codex-home"
    codex_home.mkdir()
    real_auth = host.real_home / ".codex" / "auth.json"
    # A symlink, not a copy: Codex rewrites auth.json in place (OpenOptions truncate), which
    # follows the link, so a token refresh lands in the user's real file.
    (codex_home / "auth.json").symlink_to(real_auth)
    env = {**env, "HOME": str(home), "CODEX_HOME": str(codex_home)}
    cmd = [host.codex, "exec", "--json", "--dangerously-bypass-approvals-and-sandbox", "--skip-git-repo-check",
           "-C", str(ws), "-m", model]
    mech = manifest(job.condition)["mechanism"]
    hook = None
    hooks = {}
    if mech == "caveman":
        skill_dir = home / ".agents" / "skills"
        skill_dir.mkdir(parents=True)
        skill, activate = caveman_assets(aux)
        shutil.copytree(skill, skill_dir / "caveman")
        hooks["SessionStart"] = [{"hooks": [{"type": "command", "timeout": 30, "command": f"sh '{activate}'"}]}]
        hook = "Codex SessionStart hook (caveman activation)"
    elif mech == "modern-guidelines":
        codex_plugin_install(host, env, aux, modern_plugin(aux).parent, "modern-go-guidelines@goland-codex-marketplace")
    elif mech == "ponytail":
        codex_plugin_install(host, env, aux, ponytail_plugin(aux).parent, "ponytail@ponytail")
        cmd.append("--dangerously-bypass-hook-trust")
        hook = "Codex plugin SessionStart hook (ponytail activation)"
    elif mech == "lint-hook":
        env.update(lint_env(aux, host, base))
        hooks["Stop"] = [{"hooks": [{"type": "command", "timeout": 900,
                                     "command": f"python3 '{env['LINT_GATE_SCRIPT']}'"}]}]
        hook = "Codex Stop hook ($CODEX_HOME/hooks.json)"
    if hooks:
        (codex_home / "hooks.json").write_text(json.dumps({"hooks": hooks}, indent=2))
        cmd.append("--dangerously-bypass-hook-trust")
    cmd.append(prompt)
    return cmd, env, model, hook


def pi_models_json(cell, base_url):
    spec = PI_CELLS[cell]
    openrouter = {}
    if spec.get("catalog"):
        openrouter["models"] = [spec["catalog"]]
    if spec.get("routing"):
        openrouter["modelOverrides"] = {spec["model"]: {"compat": {"openRouterRouting": spec["routing"]}}}
    if base_url:
        openrouter["baseUrl"] = base_url
    return {"providers": {"openrouter": openrouter} if openrouter else {}}


def pi_command(job, prompt, ws, base, aux, host, env):
    model = cell_model(job.cell)
    agent_dir = aux / "pi-agent"
    agent_dir.mkdir()
    models = pi_models_json(job.cell, host.args.pi_base_url)
    (agent_dir / "models.json").write_text(json.dumps(models, indent=2))
    (agent_dir / "settings.json").write_text("{}\n")
    env = {**env, "HOME": str(aux / "home")}
    if os.environ.get("OPENROUTER_API_KEY"):
        env["OPENROUTER_API_KEY"] = os.environ["OPENROUTER_API_KEY"]
    cmd = [host.pi, "-p", "--mode", "json", "--agent-dir", str(agent_dir), "--provider", "openrouter",
           "--model", model, "--no-session", "--no-mcp", "--no-extensions", "--no-prompt-templates",
           "--no-themes", "--offline"]
    mech = manifest(job.condition)["mechanism"]
    hook = None
    if mech == "caveman":
        skill, activate = caveman_assets(aux)
        cmd += ["--skill", str(skill), "--append-system-prompt", str(caveman_text(aux, activate))]
        hook = "--append-system-prompt (caveman activation text)"
    elif mech == "modern-guidelines":
        cmd += ["--skill", str(modern_plugin(aux) / "skills" / "use-modern-go")]
    elif mech == "ponytail":
        plugin = ponytail_plugin(aux)
        cmd += ["--skill", str(plugin / "skills" / "ponytail"), "-e", str(plugin / "pi-extension" / "index.js")]
        hook = "ponytail's Pi extension on before_agent_start (-e)"
    elif mech == "lint-hook":
        env.update(lint_env(aux, host, base))
        cmd += ["-e", str(stage(aux, HOOKS_DIR / "pi-lint-gate.ts", "lint-gate.ts"))]
        hook = "Pi extension on agent_before_settle (-e pi-lint-gate.ts)"
    cmd += ["--", prompt]
    return cmd, env, model, hook


def builder(cell):
    return {"claude-code": claude_command, "codex": codex_command}.get(cell, pi_command)


# ---------------------------------------------------------------- usage


def read_events(path):
    if not pathlib.Path(path).exists():
        return
    for line in read_stored(path).splitlines():
        line = line.strip()
        if line.startswith("{"):
            try:
                yield json.loads(line)
            except json.JSONDecodeError:
                continue


def usage_for(cell, transcript):
    if cell == "claude-code":
        result = None
        models = set()
        for ev in read_events(transcript):
            if ev.get("type") == "result":
                result = ev
            if ev.get("type") == "assistant":
                models.add(ev.get("message", {}).get("model"))
        if not result:
            return {}
        u = result.get("usage", {})
        return {
            "input_tokens": u.get("input_tokens"),
            "cache_creation_input_tokens": u.get("cache_creation_input_tokens"),
            "cache_read_input_tokens": u.get("cache_read_input_tokens"),
            "output_tokens": u.get("output_tokens"),
            "cost_usd": result.get("total_cost_usd"),
            "cost_note": "API-equivalent price reported by Claude Code; billed to the subscription",
            "num_turns": result.get("num_turns"),
            "models_seen": sorted(m for m in models if m),
            "model_usage": result.get("modelUsage"),
            "result_subtype": result.get("subtype"),
            "is_error": result.get("is_error"),
        }
    if cell == "codex":
        totals = {}
        turns = 0
        for ev in read_events(transcript):
            if ev.get("type") == "turn.completed":
                turns += 1
                for k, v in (ev.get("usage") or {}).items():
                    if isinstance(v, (int, float)):
                        totals[k] = totals.get(k, 0) + v
        return {**totals, "turns": turns, "cost_usd": None, "cost_note": "Codex reports no cost; ChatGPT subscription"}
    totals = {"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "cost_usd": 0.0, "assistant_messages": 0}
    models = set()
    for ev in read_events(transcript):
        msg = ev.get("message") or {}
        if ev.get("type") == "message_end" and msg.get("role") == "assistant":
            u = msg.get("usage") or {}
            totals["assistant_messages"] += 1
            for k in ("input", "output", "cacheRead", "cacheWrite"):
                totals[k] += u.get(k) or 0
            totals["cost_usd"] += (u.get("cost") or {}).get("total") or 0
            models.add(msg.get("model"))
    totals["models_seen"] = sorted(m for m in models if m)
    totals["cost_note"] = "Pi's estimate from its model price table; OpenRouter billing is authoritative"
    return totals


# ---------------------------------------------------------------- one run


def run_agent(cmd, env, ws, out_path, err_path, timeout):
    start = time.monotonic()
    with open(out_path, "w") as out, open(err_path, "w") as err:
        proc = subprocess.Popen(cmd, cwd=ws, env=env, stdout=out, stderr=err, stdin=subprocess.DEVNULL,
                                start_new_session=True)
        try:
            code = proc.wait(timeout=timeout)
            timed_out = False
        except subprocess.TimeoutExpired:
            timed_out = True
            for sig in (signal.SIGTERM, signal.SIGKILL):
                try:
                    os.killpg(proc.pid, sig)
                except ProcessLookupError:
                    break
                try:
                    proc.wait(timeout=15)
                    break
                except subprocess.TimeoutExpired:
                    continue
            code = proc.returncode
    return code, timed_out, time.monotonic() - start


def looks_rate_limited(out_path, err_path):
    tail = pathlib.Path(out_path).read_text(errors="replace").splitlines()[-20:]
    signals = [pathlib.Path(err_path).read_text(errors="replace")]
    for line in tail:
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            continue
        if ev.get("type") in ("error", "turn.failed") or ev.get("is_error") or ev.get("subtype", "").startswith("error"):
            signals.append(json.dumps(ev))
        if ev.get("type") == "result" and ev.get("is_error"):
            signals.append(str(ev.get("result")))
        if ev.get("type") == "message_end" and (ev.get("message") or {}).get("stopReason") == "error":
            signals.append(str((ev.get("message") or {}).get("errorMessage")))
    return bool(RATE_LIMIT.search("\n".join(signals)))


def collect_workspace(ws, base, rundir, env):
    git(ws, "add", "-A", env=env)
    names = [n for n in git(ws, "diff", "--cached", "--name-only", base, env=env).splitlines() if n]
    large = [n for n in names if (ws / n).is_file() and (ws / n).stat().st_size > LARGE_FILE]
    for n in large:
        git(ws, "rm", "-q", "--cached", n, env=env)
    write_stored(rundir / "diff.patch", git(ws, "diff", "--cached", base, env=env))
    changed = rundir / "changed"
    for n in names:
        src = ws / n
        if n in large or not src.is_file():
            continue
        dst = changed / n
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src, dst)
    with tarfile.open(rundir / "workspace.tar.gz", "w:gz") as tar:
        tar.add(ws, arcname=ws.name, filter=lambda ti: None if ti.size > LARGE_FILE else anonymous(ti))
    deleted = [n for n in names if not (ws / n).exists()]
    return {"changed_files": names, "deleted_files": deleted, "skipped_large_files": large}


def anonymous(tarinfo):
    """Tar headers would otherwise carry the local login name and ids."""
    tarinfo.uid = tarinfo.gid = 0
    tarinfo.uname = tarinfo.gname = ""
    return tarinfo


def score(job, ws, rundir, args):
    """Score against the agent's real starting point: the bank plus the condition's overlay,
    so overlay files (docs/, .golangci.yml, go.work, gorules/) never count as agent changes."""
    scorer = EXPERIMENT / "score"
    if args.no_score:
        return "skipped_by_flag"
    if not (scorer / "score.sh").exists():
        return "skipped_no_scorer"
    base_root = pathlib.Path(tempfile.mkdtemp(prefix="b")).resolve()
    base = base_root / ws.name
    try:
        shutil.copytree(args.bank, base, ignore=shutil.ignore_patterns(".git"))
        copy_overlay(job.condition, base, args)
        res = subprocess.run(
            [str(scorer / "score.sh"), "-task", job.task.name, "-base", str(base), "-work", str(ws)],
            cwd=REPO, capture_output=True, text=True, timeout=900,
        )
    finally:
        shutil.rmtree(base_root, ignore_errors=True)
    write_stored(rundir / "score-stderr.txt", res.stderr)
    try:
        json.loads(res.stdout)
    except json.JSONDecodeError:
        return f"failed_exit_{res.returncode}"
    (rundir / "score.json").write_text(res.stdout)
    return "ok"


def execute(job, args, host):
    rundir = job.dir
    if rundir.exists():
        shutil.rmtree(rundir)
    rundir.mkdir(parents=True)
    aux = pathlib.Path(tempfile.mkdtemp(prefix="a")).resolve()
    (aux / "home").mkdir()
    ws_root = None
    meta = {"cell": job.cell, "condition": job.condition, "task": job.task.name, "run": job.run,
            "harness_versions": host.versions, "started_at": time.strftime("%Y-%m-%dT%H:%M:%S%z")}
    try:
        ws_root, ws, base, overlay, env = make_workspace(job, args, aux, host)
        m = manifest(job.condition)
        prompt = (job.task / "prompt.md").read_text().rstrip() + (m.get("prompt_suffix") or "")
        cmd, env, model, hook = builder(job.cell)(job, prompt, ws, base, aux, host, env)
        (rundir / "prompt.txt").write_text(prompt)
        meta.update({"model": model, "cell_label": CELLS[job.cell]["label"], "hook_mechanism": hook,
                     "overlay_files": overlay, "base_commit": base,
                     "command": [scrub_text(c, host) for c in cmd],
                     "workspace_name": ws.name, "env_keys": sorted(env)})
        if job.cell in PI_CELLS:
            meta["openrouter_routing"] = PI_CELLS[job.cell].get("routing")
        if job.cell in PI_CELLS and not env.get("OPENROUTER_API_KEY") and not args.pi_base_url:
            raise RuntimeError("OPENROUTER_API_KEY is not set")

        out_raw, err_raw = aux / "transcript.raw.jsonl", aux / "stderr.raw.log"
        attempts = []
        for attempt in range(args.max_retries + 1):
            if (aux / "lint-gate.state").exists():
                (aux / "lint-gate.state").unlink()
            code, timed_out, wall = run_agent(cmd, env, ws, out_raw, err_raw, args.timeout)
            limited = not timed_out and code != 0 and looks_rate_limited(out_raw, err_raw)
            attempts.append({"exit_code": code, "timed_out": timed_out, "wall_s": round(wall, 1), "rate_limited": limited})
            if not limited:
                break
            if attempt < args.max_retries:
                delay = min(args.backoff * 2 ** attempt, 1800) * random.uniform(0.8, 1.2)
                say(f"{job.label}: rate limited, retry {attempt + 1}/{args.max_retries} in {delay:.0f}s")
                time.sleep(delay)
                git(ws, "reset", "-q", "--hard", base, env=env)
                git(ws, "clean", "-q", "-fdx", env=env)
                if (aux / "lint-gate.jsonl").exists():
                    (aux / "lint-gate.jsonl").unlink()

        last = attempts[-1]
        status = "timeout" if last["timed_out"] else "rate_limited" if last["rate_limited"] else (
            "ok" if last["exit_code"] == 0 else "agent_error")
        scrub_file(out_raw, rundir / "transcript.jsonl.gz", host)
        scrub_file(err_raw, rundir / "stderr.txt", host)
        if (aux / "lint-gate.jsonl").exists():
            scrub_file(aux / "lint-gate.jsonl", rundir / "lint-gate.jsonl", host)
            meta["lint_gate"] = [{k: e.get(k) for k in ("round", "exit_code", "action")}
                                 for e in read_events(aux / "lint-gate.jsonl")]
        if (aux / "codex-plugin-setup.txt").exists():
            scrub_file(aux / "codex-plugin-setup.txt", rundir / "codex-plugin-setup.txt", host)
        for rollout in (aux / "codex-home" / "sessions").rglob("*.jsonl") if (aux / "codex-home").exists() else []:
            scrub_file(rollout, rundir / "codex-session.jsonl.gz", host)
        meta.update({"status": status, "exit_code": last["exit_code"], "wall_s": last["wall_s"],
                     "attempts": attempts, "usage": usage_for(job.cell, rundir / "transcript.jsonl.gz")})
        meta.update(collect_workspace(ws, base, rundir, env))
        meta["score_status"] = score(job, ws, rundir, args) if status in COMPLETE else "skipped_incomplete"
    except Exception as exc:  # one failed run must not stop the batch
        meta.update({"status": "setup_error", "error": scrub_text(f"{type(exc).__name__}: {exc}", host)})
    finally:
        meta["finished_at"] = time.strftime("%Y-%m-%dT%H:%M:%S%z")
        tmp = rundir / "meta.json.tmp"
        tmp.write_text(json.dumps(meta, indent=2))
        tmp.replace(rundir / "meta.json")
        if not args.keep_workspaces:
            for d in (aux, ws_root):
                if d:
                    shutil.rmtree(d, ignore_errors=True)
    say(f"{job.label}: {meta['status']} ({meta.get('wall_s', '-')}s)")
    return meta


# ---------------------------------------------------------------- subcommands


def stored_cost(results, cells):
    """OpenRouter cost already spent by stored runs of the selected Pi cells, whatever their
    status. Claude Code's cost is an API-equivalent figure the subscription pays, so it is left out."""
    total = 0.0
    for cell in cells:
        if cell not in PI_CELLS:
            continue
        for meta_path in (pathlib.Path(results) / cell).glob("*/*/*/meta.json"):
            try:
                total += (json.loads(meta_path.read_text()).get("usage") or {}).get("cost_usd") or 0
            except (OSError, json.JSONDecodeError):
                continue
    return total


class Budget:
    """Stops new jobs once stored runs have spent the cap. Runs already in flight finish, so
    the final bill can pass the cap by up to one run per parallel slot."""

    def __init__(self, cap, results, cells):
        self.cap, self.results, self.cells = cap, results, cells
        self.lock = threading.Lock()
        self.exhausted = False

    def allows_next(self):
        with self.lock:
            if self.exhausted:
                return False
            spent = stored_cost(self.results, self.cells)
            if spent >= self.cap:
                self.exhausted = True
                say(f"cost cap reached: ${spent:.3f} spent of ${self.cap:.2f}; no new jobs will start")
            return not self.exhausted


def warm_caches(host):
    """Install the go-modern-guidelines CLI once so no run pays for (or sees) the install."""
    wrapper = CONDITIONS_DIR / "modern-guidelines/marketplace/plugin/skills/use-modern-go/scripts/run-tool.sh"
    env = host.base_env(host.real_home)
    sh(["sh", str(wrapper), "list", "--go-version", "1.27"], env=env)


def cmd_run(args):
    jobs, cells = build_jobs(args)
    parallel = dict((c, CELLS[c]["parallel"]) for c in cells)
    for item in (args.parallel or "").split(","):
        if "=" in item:
            k, v = item.split("=")
            parallel[k] = int(v)
    todo = [j for j in jobs if args.force or j.status() not in COMPLETE]
    print(f"{len(jobs)} jobs selected, {len(jobs) - len(todo)} already complete, {len(todo)} to run")
    print("parallel per cell: " + ", ".join(f"{c}={parallel[c]}" for c in cells))
    if args.max_cost is not None:
        print(f"cost cap ${args.max_cost:.2f}; stored runs of the selected Pi cells have spent "
              f"${stored_cost(args.results, cells):.3f}")
    if args.dry_run:
        for j in todo:
            print(f"  {j.label}  -> {j.dir.relative_to(REPO) if j.dir.is_relative_to(REPO) else j.dir}")
        print(f"\nper-run timeout {args.timeout}s, retries {args.max_retries}, backoff base {args.backoff}s")
        return
    host = Host(args)
    pi_cells = [c for c in cells if c in PI_CELLS]
    if pi_cells and not os.environ.get("OPENROUTER_API_KEY") and not args.pi_base_url:
        print(f"warning: OPENROUTER_API_KEY is not set; {', '.join(pi_cells)} runs will fail with setup_error")
    warm_caches(host)
    budget = Budget(args.max_cost, args.results, cells) if args.max_cost is not None else None

    def guarded(job):
        if budget and not budget.allows_next():
            return None
        return execute(job, args, host)

    pools = {c: concurrent.futures.ThreadPoolExecutor(max_workers=parallel[c]) for c in cells}
    futures = [pools[j.cell].submit(guarded, j) for j in todo]
    results = [f.result() for f in concurrent.futures.as_completed(futures)]
    for p in pools.values():
        p.shutdown()
    counts = {}
    for m in results:
        status = m["status"] if m else "not_started_cost_cap"
        counts[status] = counts.get(status, 0) + 1
    print("done:", ", ".join(f"{k}={v}" for k, v in sorted(counts.items())))
    if budget and budget.exhausted:
        print(f"stopped by --max-cost {args.max_cost:.2f}: ${stored_cost(args.results, cells):.3f} spent "
              "by stored runs of the selected Pi cells")


def cmd_rescore(args):
    jobs, _ = build_jobs(args)
    for job in jobs:
        tarball = job.dir / "workspace.tar.gz"
        if not tarball.exists() or (job.dir / "score.json").exists() and not args.force:
            continue
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="w"))
        try:
            with tarfile.open(tarball) as tar:
                tar.extractall(tmp, filter="data")
            ws = next(tmp.iterdir())
            status = score(job, ws, job.dir, args)
            meta = json.loads((job.dir / "meta.json").read_text())
            meta["score_status"] = status
            (job.dir / "meta.json").write_text(json.dumps(meta, indent=2))
            say(f"{job.label}: score {status}")
        finally:
            shutil.rmtree(tmp, ignore_errors=True)


def cmd_summary(args):
    rows = {}
    for meta_path in pathlib.Path(args.results).glob("*/*/*/*/meta.json"):
        m = json.loads(meta_path.read_text())
        key = (m["cell"], m["condition"])
        r = rows.setdefault(key, {"runs": 0, "ok": 0, "wall": 0.0, "cost": 0.0, "out": 0, "in": 0})
        r["runs"] += 1
        r["ok"] += m.get("status") == "ok"
        r["wall"] += m.get("wall_s") or 0
        u = m.get("usage") or {}
        r["cost"] += u.get("cost_usd") or 0
        r["out"] += (u.get("output_tokens") or u.get("output") or 0)
        r["in"] += sum((u.get(k) or 0) for k in ("input_tokens", "cache_creation_input_tokens",
                                                   "cache_read_input_tokens", "input", "cacheRead", "cacheWrite"))
    print(f"{'cell':<15}{'condition':<19}{'runs':>5}{'ok':>4}{'avg wall s':>11}{'avg in tok':>12}{'avg out tok':>12}{'sum cost $':>11}")
    for (cell, cond), r in sorted(rows.items()):
        n = r["runs"]
        print(f"{cell:<15}{cond:<19}{n:>5}{r['ok']:>4}{r['wall'] / n:>11.0f}{r['in'] / n:>12.0f}{r['out'] / n:>12.0f}{r['cost']:>11.3f}")

    per_cell = {}
    for (cell, _), r in rows.items():
        per_cell[cell] = per_cell.get(cell, 0.0) + r["cost"]
    print(f"\n{'cell':<15}{'cost $':>10}  kind")
    for cell, cost in sorted(per_cell.items()):
        kind = "OpenRouter bill" if cell in PI_CELLS else (
            "API-equivalent, paid by subscription" if cell == "claude-code" else "not reported, subscription")
        print(f"{cell:<15}{cost:>10.3f}  {kind}")
    billed = sum(cost for cell, cost in per_cell.items() if cell in PI_CELLS)
    print(f"{'total billed':<15}{billed:>10.3f}  OpenRouter, all Pi cells")
    print(f"{'grand total':<15}{sum(per_cell.values()):>10.3f}  every cell, API-equivalent included")


def cmd_cells(args):
    print(json.dumps([
        {"id": cell, "label": spec["label"], "model": cell_model(cell), "parallel": spec["parallel"],
         "harness": "pi" if cell in PI_CELLS else cell, "openrouter_routing": spec.get("routing"),
         "custom_catalog_entry": bool(spec.get("catalog"))}
        for cell, spec in CELLS.items()
    ], indent=2))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("command", choices=["run", "rescore", "summary", "cells"])
    p.add_argument("--cells", help="comma list of " + ", ".join(CELLS))
    p.add_argument("--conditions", help="comma list of " + ", ".join(CONDITIONS))
    p.add_argument("--tasks", help="comma list of task names or number prefixes, e.g. 01,03")
    p.add_argument("--runs", help="run numbers, e.g. 1-5 or 1,3 (default 1-5)")
    p.add_argument("--parallel", help="per-cell concurrency, e.g. claude-code=2,codex=1,pi-kimi=4")
    p.add_argument("--max-cost", type=float, metavar="USD",
                   help="start no new job once stored runs of the selected Pi cells have cost this much")
    p.add_argument("--timeout", type=int, default=1800, help="seconds per agent attempt (default 1800)")
    p.add_argument("--max-retries", type=int, default=6, help="retries after a rate-limit failure (default 6)")
    p.add_argument("--backoff", type=int, default=60, help="first retry delay in seconds, doubled each time")
    p.add_argument("--dry-run", action="store_true", help="print the plan and exit")
    p.add_argument("--force", action="store_true", help="rerun or rescore even when complete")
    p.add_argument("--no-score", action="store_true", help="do not call the scorer")
    p.add_argument("--keep-workspaces", action="store_true", help="leave temp workspaces on disk")
    p.add_argument("--results", default=str(EXPERIMENT / "results"))
    p.add_argument("--bank", default=str(EXPERIMENT / "bank"))
    p.add_argument("--tasks-dir", default=str(EXPERIMENT / "tasks"))
    p.add_argument("--lint-dir", default=str(EXPERIMENT / "lint"))
    p.add_argument("--pi-base-url", help=argparse.SUPPRESS)  # smoke tests against a local fake provider
    args = p.parse_args()
    {"run": cmd_run, "rescore": cmd_rescore, "summary": cmd_summary, "cells": cmd_cells}[args.command](args)


if __name__ == "__main__":
    main()
