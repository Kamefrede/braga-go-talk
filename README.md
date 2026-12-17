# go make no mistakes: Your AI writes Go like it's 2022

A talk about why coding agents reach for old Go idioms, and what actually gets them to write modern Go. The slides are built with Svelte and [Reveal.js](https://revealjs.com/). The numbers come from an experiment in this repo: five coding agent setups ran four Go tasks under seven conditions, five times each. The lint gate condition then ran twice more (`golangci-hook-v2`, `golangci-hook-v3`), each time with one more custom lint rule, so the repo holds 900 runs.

## Running the presentation

You need Node.js 18 or higher and Yarn.

1. Install dependencies:

   ```bash
   yarn install
   ```

2. Start the development server:

   ```bash
   yarn dev
   ```

3. Open the URL shown in the terminal, usually `http://localhost:5173`.

## The experiment

Everything lives in `experiment/`. Each run's prompt, transcript, diff, final workspace and score are in `experiment/results/`.

```
experiment/
  bank/        the small Go service every task starts from
  tasks/       the four task prompts and what each one scores
  conditions/  what changes per condition: a prompt line, a skill, release notes or a lint gate
  run/         run.py, the runner; its README explains every flag and stored file
  results/     one directory per run: <cell>/<condition>/<task>/<run>/
```

The scorer is in `experiment/score/`, the lint setup in `experiment/lint/`, and the linter-versus-AI-reviewer comparison in `experiment/review/`.

To rebuild the deck's data from the results, then cross-check it with an independent analysis:

```bash
node experiment/aggregate/aggregate.mjs
python3 experiment/aggregate/analysis.py
```

The aggregator writes `public/results.json`. A modern share counts only the checks where the feature applied: checks where the feature did not apply to the code written are left out.

## Credits

The experiment conditions include third-party work, each with its licence beside it in `experiment/conditions/`:

- [caveman](https://github.com/JuliusBrussee/caveman) by Julius Brussee, Apache-2.0
- [ponytail](https://github.com/DietrichGebert/ponytail) by DietrichGebert, MIT
- [go-modern-guidelines](https://github.com/JetBrains/go-modern-guidelines) by JetBrains, Apache-2.0
- [Go release notes](https://go.dev/doc/devel/release) by the Go Authors, CC BY 4.0
