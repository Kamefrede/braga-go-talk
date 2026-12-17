import { tick } from "svelte";
import { deckState } from "./deck.svelte";

export type Outcome = "modern" | "old" | "both" | "neither" | "failed";

interface Labelled {
  id: string;
  label: string;
}

type Lookup<T> = Partial<Record<string, T>>;

export interface Results {
  meta: {
    fake: boolean;
    generatedAt?: string;
    cells: (Labelled & { model?: string | null; models?: string[] })[];
    conditions: (Labelled & { hidden?: boolean })[];
    features: Labelled[];
    runsPerTask?: number;
    runCounts?: Lookup<Lookup<number>>;
    shareFootnote?: string;
    costFootnote?: string;
  };
  // Indexed by run number; null marks a run that is not complete yet.
  outcomes: Lookup<Lookup<Lookup<(Outcome | null)[]>>>;
  modernShare: Lookup<
    // Shares divide by `applicable`: completed checks minus those where the feature did not apply.
    Lookup<{
      modern: number;
      partial: number;
      old: number;
      neither: number;
      failed: number;
      completed: number;
      applicable: number;
      expected: number;
      share: number | null;
      partialShare: number | null;
    }>
  >;
  costPerRun?: Lookup<Lookup<{ meanUsd: number | null; ratioToControl: number | null; runs: number }>>;
}

export interface TableData {
  placeholder?: boolean;
  footnotes?: string[];
  columns: string[];
  rows: { label: string; note?: string; values: string[] }[];
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

function isResults(value: unknown): value is Results {
  return (
    isObject(value) &&
    isObject(value.meta) &&
    Array.isArray(value.meta.cells) &&
    Array.isArray(value.meta.features) &&
    isObject(value.outcomes)
  );
}

function isTableData(value: unknown): value is TableData {
  return isObject(value) && Array.isArray(value.columns) && Array.isArray(value.rows);
}

async function loadJson<T>(file: string, guard: (value: unknown) => value is T): Promise<T | undefined> {
  try {
    const response = await fetch(`${import.meta.env.BASE_URL}${file}`);

    if (!response.ok) {
      console.warn(`${file}: HTTP ${response.status}`);
      return undefined;
    }

    const body: unknown = await response.json();

    if (!guard(body)) {
      console.warn(`${file}: unexpected shape`);
      return undefined;
    }

    // Reveal centres slides once at start-up; re-centre now the content has grown.
    void tick().then(() => deckState.deck?.layout());

    return body;
  } catch (error) {
    console.warn(`${file}: failed to load`, error);
    return undefined;
  }
}

export const results: { data: Results | undefined } = $state({ data: undefined });

void loadJson("results.json", isResults).then((data) => {
  results.data = data;
});

// From the counts, not `share`: 23/40 must print as 58%, and 0.575 * 100 is 57.49999999999999.
export function modernPercent(entry: { modern: number; applicable: number } | undefined) {
  return entry?.applicable ? `${Math.round((100 * entry.modern) / entry.applicable)}%` : "–";
}

export const loadTable = (file: string) => loadJson(file, isTableData);

const CONDITION_LABELS: Lookup<string> = {
  "modern-guidelines": "go-modern-guidelines",
};

export const conditionLabel = (id: string) =>
  CONDITION_LABELS[id] ?? results.data?.meta.conditions.find((c) => c.id === id)?.label ?? id;

const MODEL_NAMES: Lookup<string> = {
  "claude-opus-5-5": "Opus 5.5",
  "gpt-6.3-astra": "GPT-6.3 Astra",
  "deepseek/deepseek-v4.1-flash-1214": "DeepSeek V4.1 Flash 1214",
  "moonshotai/kimi-k3.1-pro": "Kimi K3.1 Pro",
  "meta/muse-ember-1.1": "Muse Ember 1.1",
};

// Month each model was listed on openrouter.ai/api/v1/models (`created`), read on 17 Dec 2026.
const MODEL_RELEASED: Lookup<string> = {
  "claude-opus-5-5": "Sep 2026",
  "gpt-6.3-astra": "Dec 2026",
  "deepseek/deepseek-v4.1-flash-1214": "Dec 2026",
  "moonshotai/kimi-k3.1-pro": "Oct 2026",
  "meta/muse-ember-1.1": "Dec 2026",
};

// Keyed by feature id. Dates are the .0 releases on go.dev/doc/devel/release.
const FEATURE_RELEASES: Lookup<string> = {
  servemux: "(Go 1.22 / Feb 2024)",
  oncevalues: "(Go 1.21 / Aug 2023)",
  sortedkeys: "(Go 1.23 / Aug 2024)",
  wggo: "(Go 1.25 / Aug 2025)",
  tcontext: "(Go 1.24 / Feb 2025)",
  bloop: "(Go 1.24 / Feb 2025)",
  errorsastype: "(Go 1.26 / Feb 2026)",
  newexpr: "(Go 1.26 / Feb 2026)",
  uuid: "(Go 1.27 / Aug 2026)",
};

export const featureRelease = (id: string) => FEATURE_RELEASES[id];

// A cell label is either a harness ("Claude Code") or a harness and a model ("pi + Kimi K3.1").
export function cellHeader(cell: Results["meta"]["cells"][number]) {
  const split = cell.label.indexOf(" + ");
  const harness = split === -1 ? cell.label : cell.label.slice(0, split);
  const model = (cell.model ? MODEL_NAMES[cell.model] : undefined) ?? cell.model ?? cell.label;

  const released = cell.model ? MODEL_RELEASED[cell.model] : undefined;

  return { model, harness, released };
}
