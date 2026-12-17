// Pi's equivalent of a Stop hook. agent_before_settle is the last point where an
// extension can add a message and request one more turn. lint_gate.py owns the
// round limit, so this handler stays a thin adapter.
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

export default function (pi: ExtensionAPI) {
  pi.on("agent_before_settle", async (event, ctx) => {
    const script = process.env.LINT_GATE_SCRIPT;
    if (!script) return;
    const result = await pi.exec("python3", [script, "--cwd", ctx.cwd], { timeout: 600_000 });
    const stdout = result.stdout.trim();
    if (stdout === "") return;
    const decision = JSON.parse(stdout) as { decision?: string; reason?: string };
    if (decision.decision !== "block" || !decision.reason) return;
    return {
      entries: [
        ...event.entries,
        { type: "custom_message", customType: "lint-gate", content: decision.reason, display: true },
      ],
      continue: true,
    };
  });
}
