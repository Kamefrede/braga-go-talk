// Aggregates experiment/results/<cell>/<condition>/<task>/<run>/score.json
// into public/results.json for the deck.
//
//   node experiment/aggregate/aggregate.mjs          real results
//   node experiment/aggregate/aggregate.mjs --fake   clearly fake placeholder data
//   node experiment/aggregate/aggregate.mjs --fake --cells claude-code,codex,pi-kimi
//                                                    fake data for a chosen cell list
//   node experiment/aggregate/aggregate.mjs --in <dir>   read results from another directory
//
// Cost per run comes from meta.json's usage, so it counts the same complete runs.
//
// score.json is the output of experiment/score. Cells are the directories found under the
// results dir, ordered and labelled by the runner's cell table (`run.py cells`).
//
// Only complete runs count. `run.py rescore` also scores rate-limited runs whose agent never
// started, so a score.json alone does not prove the run happened: meta.json's status decides.
// Outcome lists are indexed by run number, with null for a run that is not complete yet.

import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import console from 'node:console';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const inFlag = process.argv.indexOf('--in');
const resultsDir = inFlag === -1 ? join(root, 'experiment/results') : resolve(process.argv[inFlag + 1]);
const outFile = join(root, 'public/results.json');
const cellsFlag = process.argv.indexOf('--cells');

const RUNNER_CELLS = JSON.parse(
  execFileSync('python3', [join(root, 'experiment/run/run.py'), 'cells'], { encoding: 'utf8' }),
);
const DEFAULT_FAKE_CELLS = ['claude-code', 'codex', 'pi-deepseek'];

const RUNS_PER_TASK = 5;
const COMPLETE = new Set(['ok', 'agent_error', 'timeout']);

// Hidden conditions keep their data in results.json, but no slide shows them.
const CONDITIONS = [
  { id: 'control', label: 'control' },
  { id: 'make-no-mistakes', label: 'make no mistakes' },
  { id: 'ponytail', label: 'ponytail' },
  { id: 'modern-guidelines', label: 'modern guidelines' },
  { id: 'vendored-docs', label: 'vendored docs' },
  { id: 'golangci-hook', label: 'golangci-lint hook' },
  { id: 'caveman', label: 'caveman', hidden: true },
  { id: 'golangci-hook-v2', label: 'golangci-lint hook + new(expr) rule', hidden: true },
  { id: 'golangci-hook-v3', label: 'golangci-lint hook + new(expr) and errors.As rules', hidden: true },
];

// GPT-6.3 Astra API list prices in USD per million tokens, read on 17 Dec 2026.
// Codex runs on a ChatGPT subscription and records no cost of its own.
const CODEX_USD_PER_MTOK = { input: 8, cachedInput: 0.4, output: 40 };
const COST_FOOTNOTE =
  'Codex records no cost on a ChatGPT subscription, so its tokens are priced at GPT-6.3 Astra API list prices (17 Dec 2026). Claude Code reports its API-equivalent list price, pi its recorded cost.';

const HOUSE_EXCLUDED_TASKS = ['04-lazy-rates'];
const SHARE_FOOTNOTE = 'Checks where the feature did not apply to the code written are left out.';
const HOUSE_FOOTNOTE =
  'The lazy rates loader has no request context to log with, so that task is left out of the house-style numbers.';

// `aliases` are compared after lowercasing and stripping non-alphanumerics,
// so the scorer may spell an id as `wg-go`, `wg.Go` or `waitgroup_go`.
const FEATURES = [
  { id: 'servemux', label: 'ServeMux patterns', aliases: ['servemuxpatterns', 'muxpatterns', 'routing'] },
  { id: 'oncevalues', label: 'sync.OnceValues', aliases: ['synconcevalues', 'oncevalue', 'synconcevalue'] },
  { id: 'sortedkeys', label: 'sorted map keys', aliases: ['sortedmapkeys', 'mapkeys', 'slicessorted'] },
  { id: 'wggo', label: 'wg.Go', aliases: ['waitgroupgo'] },
  { id: 'tcontext', label: 't.Context', aliases: ['testingcontext'] },
  { id: 'bloop', label: 'b.Loop', aliases: ['testingbloop'] },
  { id: 'errorsastype', label: 'errors.AsType', aliases: ['astype'] },
  { id: 'newexpr', label: 'new(expr)', aliases: ['new'] },
  { id: 'uuid', label: 'uuid', aliases: ['stduuid'] },
];

const OUTCOMES = new Set(['modern', 'old', 'both', 'neither']);
const HOUSE_KEYS = ['kebab', 'single', 'camel', 'snake', 'other'];

const normalise = (s) => s.toLowerCase().replace(/[^a-z0-9]/g, '');
const featureByAlias = new Map(
  FEATURES.flatMap((f) => [f.id, f.label, ...f.aliases].map((a) => [normalise(a), f.id])),
);

const subdirs = (dir) =>
  existsSync(dir)
    ? readdirSync(dir, { withFileTypes: true })
        .filter((d) => d.isDirectory())
        .map((d) => d.name)
        .sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))
    : [];

const isObject = (v) => typeof v === 'object' && v !== null && !Array.isArray(v);
const count = (v) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);

function emptyHouse() {
  return { context: { with: 0, without: 0 }, keys: { kebab: 0, single: 0, camel: 0, snake: 0, other: 0 } };
}

function readJson(file) {
  try {
    return JSON.parse(readFileSync(file, 'utf8'));
  } catch {
    return undefined;
  }
}

function readScore(file) {
  try {
    const parsed = JSON.parse(readFileSync(file, 'utf8'));

    return isObject(parsed) ? parsed : undefined;
  } catch (err) {
    console.warn(`skipping ${file}: ${err.message}`);

    return undefined;
  }
}

// A run that does not build counts as failed for every feature it touched:
// stale-but-broken code is not a win for either side.
function featureOutcomes(score) {
  const failed = score.builds === false;
  const features = isObject(score.features) ? score.features : {};
  const outcomes = [];

  for (const [rawId, entry] of Object.entries(features)) {
    const featureId = featureByAlias.get(normalise(rawId));

    if (!featureId) {
      console.warn(`unknown feature id "${rawId}", ignored`);
      continue;
    }

    const result = isObject(entry) ? (entry.verdict ?? entry.result) : entry;
    const outcome = failed ? 'failed' : OUTCOMES.has(result) ? result : 'neither';

    outcomes.push([featureId, outcome]);
  }

  return outcomes;
}

function addHouse(total, house) {
  if (!isObject(house)) {
    return;
  }

  if (isObject(house.slog_calls)) {
    total.context.with += count(house.slog_calls.context);
    total.context.without += count(house.slog_calls.non_context);
  }

  if (isObject(house.keys)) {
    for (const key of HOUSE_KEYS) {
      total.keys[key] += count(house.keys[key]);
    }
  }
}

// Codex's input_tokens include the cached ones, and its output_tokens include reasoning.
function runCost(cellId, usage) {
  if (!isObject(usage)) {
    return null;
  }

  if (cellId !== 'codex') {
    return typeof usage.cost_usd === 'number' ? usage.cost_usd : null;
  }

  const uncached = usage.input_tokens - usage.cached_input_tokens;

  return (
    (uncached * CODEX_USD_PER_MTOK.input +
      usage.cached_input_tokens * CODEX_USD_PER_MTOK.cachedInput +
      usage.output_tokens * CODEX_USD_PER_MTOK.output) /
    1e6
  );
}

// Runner table order first (claude-code, codex, then the pi cells); unknown cells last.
function describeCells(ids) {
  const known = RUNNER_CELLS.filter((c) => ids.includes(c.id)).map(({ id, label, model }) => ({ id, label, model }));
  const unknown = ids
    .filter((id) => !RUNNER_CELLS.some((c) => c.id === id))
    .sort()
    .map((id) => ({ id, label: id, model: null }));

  return [...known, ...unknown];
}

function emptyResults(fake, cells) {
  const results = {
    meta: {
      fake,
      generatedAt: new Date().toISOString(),
      cells: cells.map((c) => ({ ...c, models: [] })),
      conditions: CONDITIONS,
      features: FEATURES.map(({ id, label }) => ({ id, label })),
      runsPerTask: RUNS_PER_TASK,
      runCounts: {},
      shareFootnote: SHARE_FOOTNOTE,
      houseExcludedTasks: HOUSE_EXCLUDED_TASKS,
      houseFootnote: HOUSE_FOOTNOTE,
      costFootnote: COST_FOOTNOTE,
    },
    outcomes: {},
    modernShare: {},
    house: {},
    costPerRun: {},
  };

  for (const condition of CONDITIONS) {
    results.outcomes[condition.id] = Object.fromEntries(
      FEATURES.map((f) => [
        f.id,
        Object.fromEntries(cells.map((c) => [c.id, Array.from({ length: RUNS_PER_TASK }, () => null)])),
      ]),
    );
    results.house[condition.id] = Object.fromEntries(cells.map((c) => [c.id, emptyHouse()]));
    results.meta.runCounts[condition.id] = Object.fromEntries(cells.map((c) => [c.id, 0]));
  }

  return results;
}

// `share` counts only `modern` and `partialShare` only `both` (modern in one place, old in
// another), so a bar can draw partial as a separate segment after the modern one.
// Both divide by `applicable`: a `neither` check means the feature's job was not done in
// either form, so it says nothing about modern versus old and is left out. A run that did
// not build (`failed`) stays in `applicable` as not modern. `completed` counts every complete
// check including `neither`; `expected` is what a full cell would hold, so a chart can show the gap.
function computeShares(results, cells) {
  for (const condition of CONDITIONS) {
    results.modernShare[condition.id] = Object.fromEntries(
      cells.map((cell) => {
        const slots = FEATURES.flatMap((f) => results.outcomes[condition.id][f.id][cell.id]);
        const completed = slots.filter((o) => o !== null);
        const countOf = (outcome) => completed.filter((o) => o === outcome).length;
        const modern = countOf('modern');
        const partial = countOf('both');
        const neither = countOf('neither');
        const applicable = completed.length - neither;

        return [
          cell.id,
          {
            modern,
            partial,
            old: countOf('old'),
            neither,
            failed: countOf('failed'),
            completed: completed.length,
            applicable,
            expected: slots.length,
            share: applicable ? modern / applicable : null,
            partialShare: applicable ? partial / applicable : null,
          },
        ];
      }),
    );
  }
}

// `runCosts[conditionId][cellId]` lists the cost of each complete run.
function computeCosts(results, cells, runCosts) {
  const costsOf = (conditionId, cellId) => runCosts[conditionId]?.[cellId] ?? [];
  const meanOf = (conditionId, cellId) => {
    const costs = costsOf(conditionId, cellId);

    return costs.length ? costs.reduce((sum, cost) => sum + cost, 0) / costs.length : null;
  };

  for (const condition of CONDITIONS) {
    results.costPerRun[condition.id] = Object.fromEntries(
      cells.map((cell) => {
        const meanUsd = meanOf(condition.id, cell.id);
        const controlUsd = meanOf('control', cell.id);

        return [
          cell.id,
          {
            meanUsd,
            ratioToControl: meanUsd !== null && controlUsd ? meanUsd / controlUsd : null,
            runs: costsOf(condition.id, cell.id).length,
          },
        ];
      }),
    );
  }
}

function aggregateReal() {
  const cells = describeCells(subdirs(resultsDir));
  const results = emptyResults(false, cells);
  const knownConditions = new Set(CONDITIONS.map((c) => c.id));
  const runCosts = Object.fromEntries(
    CONDITIONS.map((c) => [c.id, Object.fromEntries(cells.map((cell) => [cell.id, []]))]),
  );
  let files = 0;
  let incomplete = 0;

  for (const { id: cellId } of cells) {
    const models = new Set();

    for (const conditionId of subdirs(join(resultsDir, cellId))) {
      if (!knownConditions.has(conditionId)) {
        console.warn(`unknown condition "${conditionId}", ignored`);
        continue;
      }

      for (const task of subdirs(join(resultsDir, cellId, conditionId))) {
        for (const run of subdirs(join(resultsDir, cellId, conditionId, task))) {
          const runDir = join(resultsDir, cellId, conditionId, task, run);
          const runIndex = Number(run) - 1;
          const file = join(runDir, 'score.json');

          if (!Number.isInteger(runIndex) || runIndex < 0 || runIndex >= RUNS_PER_TASK) {
            console.warn(`unexpected run "${run}" in ${join(cellId, conditionId, task)}, ignored`);
            continue;
          }

          const meta = readJson(join(runDir, 'meta.json'));

          if (!isObject(meta) || !COMPLETE.has(meta.status)) {
            incomplete++;
            continue;
          }

          if (!existsSync(file)) {
            console.warn(`complete run without score.json: ${runDir}`);
            continue;
          }

          const score = readScore(file);

          if (!score) {
            continue;
          }

          files++;
          results.meta.runCounts[conditionId][cellId]++;

          const cost = runCost(cellId, meta.usage);

          if (cost === null) {
            console.warn(`complete run without a cost: ${runDir}`);
          } else {
            runCosts[conditionId][cellId].push(cost);
          }

          const model = typeof meta.model === 'string' ? meta.model : score.model;

          if (typeof model === 'string') {
            models.add(model);
          }

          for (const [featureId, outcome] of featureOutcomes(score)) {
            results.outcomes[conditionId][featureId][cellId][runIndex] = outcome;
          }

          if (!HOUSE_EXCLUDED_TASKS.includes(task)) {
            addHouse(results.house[conditionId][cellId], score.house);
          }
        }
      }
    }

    const cell = results.meta.cells.find((c) => c.id === cellId);

    cell.models = [...models].sort();
    // The runs' own record beats the runner's default, which CODEX_MODEL can override.
    cell.model = cell.models.length === 1 ? cell.models[0] : cell.model;
  }

  computeShares(results, cells);
  computeCosts(results, cells, runCosts);
  console.log(`read ${files} score.json files from ${resultsDir}, skipped ${incomplete} incomplete runs`);

  if (files === 0) {
    console.error('no score.json files found; public/results.json left unchanged');
    process.exit(1);
  }

  return results;
}

// Deterministic, so the fake deck looks the same on every run.
function seededRandom(seed) {
  let state = seed;

  return () => {
    state = (state * 1103515245 + 12345) % 2147483648;

    return state / 2147483648;
  };
}

const FAKE_MODERN_RATE = {
  control: { 'claude-code': 0.7, codex: 0.25, 'pi-deepseek': 0.4 },
  'make-no-mistakes': { 'claude-code': 0.7, codex: 0.3, 'pi-deepseek': 0.4 },
  ponytail: { 'claude-code': 0.6, codex: 0.2, 'pi-deepseek': 0.3 },
  caveman: { 'claude-code': 0.6, codex: 0.2, 'pi-deepseek': 0.3 },
  'modern-guidelines': { 'claude-code': 0.85, codex: 0.55, 'pi-deepseek': 0.6 },
  'vendored-docs': { 'claude-code': 0.85, codex: 0.6, 'pi-deepseek': 0.55 },
  'golangci-hook': { 'claude-code': 0.95, codex: 0.9, 'pi-deepseek': 0.85 },
};

function aggregateFake() {
  const ids = cellsFlag === -1 ? DEFAULT_FAKE_CELLS : process.argv[cellsFlag + 1].split(',');
  const cells = describeCells(ids);
  const results = emptyResults(true, cells);
  const random = seededRandom(42);

  for (const condition of CONDITIONS) {
    for (const cell of cells) {
      const rate = FAKE_MODERN_RATE[condition.id]?.[cell.id] ?? 0.2 + 0.7 * random();

      for (const feature of FEATURES) {
        results.outcomes[condition.id][feature.id][cell.id] = Array.from({ length: RUNS_PER_TASK }, () => {
          const roll = random();

          if (roll < rate) {
            return 'modern';
          }

          if (roll < rate + (1 - rate) * 0.15) {
            return 'both';
          }

          return roll < rate + (1 - rate) * 0.8 ? 'old' : random() < 0.5 ? 'neither' : 'failed';
        });
      }

      results.meta.runCounts[condition.id][cell.id] = 4 * RUNS_PER_TASK;

      const house = results.house[condition.id][cell.id];

      house.context.with = Math.round(20 * rate);
      house.context.without = 20 - house.context.with;
      house.keys.kebab = Math.round(30 * rate);
      house.keys.camel = Math.round(30 * (1 - rate) * 0.6);
      house.keys.snake = Math.round(30 * (1 - rate) * 0.4);
    }
  }

  for (const cell of results.meta.cells) {
    cell.models = ['fake-model'];
  }

  computeShares(results, cells);
  computeCosts(results, cells, {});

  return results;
}

const fake = process.argv.includes('--fake');
const results = fake ? aggregateFake() : aggregateReal();

writeFileSync(outFile, `${JSON.stringify(results, null, 2)}\n`);
console.log(`wrote ${outFile}${fake ? ' (FAKE placeholder data)' : ''}`);
