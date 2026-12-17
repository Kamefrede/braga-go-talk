<script lang="ts">
  import customerSummaryPrompt from "../experiment/tasks/03-customer-summary/prompt.md?raw";
  import reviewerPrompt from "../experiment/review/prompt.md?raw";
  import AboutMe from "./slides/about-me.svelte";
  import ConditionBars from "./slides/condition-bars.svelte";
  import CostGrid from "./slides/cost-grid.svelte";
  import FactList from "./slides/fact-list.svelte";
  import FindOutChart from "./slides/find-out-chart.svelte";
  import FrequencyBars from "./slides/frequency-bars.svelte";
  import GigoDiagram from "./slides/gigo-diagram.svelte";
  import LinksSlide from "./slides/links-slide.svelte";
  import PromptAnswer from "./slides/prompt-answer.svelte";
  import RuleExample from "./slides/rule-example.svelte";
  import ScoreGrid from "./slides/score-grid.svelte";
  import SectionTitle from "./slides/section-title.svelte";
  import ShareChange from "./slides/share-change.svelte";
  import SideBySideSlide from "./slides/side-by-side-slide.svelte";
  import Splash from "./slides/splash.svelte";
  import TrainingDiagram from "./slides/training-diagram.svelte";
  import TwoSolutions from "./slides/two-solutions.svelte";
  import VersusTable from "./slides/versus-table.svelte";
  import WorkflowFile from "./slides/workflow-file.svelte";
  import github from "/github.png";
  import linkedin from "/linkedin.png";

  // --- LLM explainer. Values are Go files on GitHub (code search,
  // active repos, default branches, 2026-12-16). Queries are in
  // scripts/idiom-counts.sh. ---
  const waitGroupFrequency = {
    prefix: "wg.",
    bars: [
      {
        code: "wg.Add(1)",
        value: 600153,
        label: "600k files on GitHub (Go 1.0 / Mar 2012)",
      },
      {
        code: "wg.Go(...)",
        value: 92544,
        label: "93k files on GitHub (Go 1.25 / Aug 2025)",
      },
    ],
  };

  // --- wg.Go ---
  const waitGroupOld = `
var wg sync.WaitGroup
for _, url := range urls {
    wg.Add(1)
    go func() {
        defer wg.Done()
        fetch(url)
    }()
}
wg.Wait()
`;

  const waitGroupNew = `
var wg sync.WaitGroup
for _, url := range urls {
    wg.Go(func() {
        fetch(url)
    })
}
wg.Wait()
`;

  // --- new(expr). The terminal line is go1.25.0 building newExprNew. ---
  const newExprOld = `
age := yearsSince(born)
p := Person{Age: &age}
`;

  const newExprNew = `
p := Person{Age: new(yearsSince(born))}
`;

  // --- errors.AsType ---
  const asTypeOld = `
var nf *NotFound
if errors.As(err, &nf) {
    return nf.ID
}
`;

  const asTypeNew = `
if nf, ok := errors.AsType[*NotFound](err); ok {
    return nf.ID
}
`;

  // --- Example answer: experiment/results/pi-deepseek/control/03-customer-summary/1,
  // internal/api/customers.go lines 61-73. All five DeepSeek control runs use this form. ---
  const exampleAnswer = `
var wg sync.WaitGroup
for i, account := range accounts {
    wg.Add(1)
    go func() {
        defer wg.Done()
        balance, err := s.ledger.Balance(fetchCtx, account.ID)
        // …
        results[i] = balanceResult{money: balance, err: err}
    }()
}
wg.Wait()
`;

  // --- Sorted map keys. Both compile on go 1.23. ---
  const sortedKeysOld = `
keys := make([]string, 0, len(m))
for k := range m {
    keys = append(keys, k)
}
sort.Strings(keys)
`;

  const sortedKeysNew = `
keys := slices.Sorted(maps.Keys(m))
`;

  // --- House rule ---
  const logKeyWrong = `slog.InfoContext(ctx, "transfer created", "accountID", id)`;
  const logKeyRight = `slog.InfoContext(ctx, "transfer created", "account-id", id)`;

  // --- sloglint settings used by experiment/review/linter.sh, trimmed to the keys that matter ---
  const sloglintConfig = `
linters:
  enable: [sloglint]
  settings:
    sloglint:
      key-naming-case: kebab
issues:
  max-same-issues: 0
`;

  // --- Custom rule, from experiment/lint/gorules/mapkeys.go ---
  const customRule = `
func mapKeys(m dsl.Matcher) {
    m.Match(\`for $k := range $m { $s = append($s, $k) }\`).
        Where(m["m"].Type.Underlying().Is(\`map[$_]$_\`)).
        Report(\`use slices.Collect(maps.Keys($m)), or slices.Sorted(maps.Keys($m))\`)
}
`;
</script>

<!-- Title -->
<Splash title="go make no mistakes" subtitle="Your AI writes Go like it's 2022" />

<!-- About me -->
<AboutMe />

<SectionTitle title="The language has changed a lot in the last few years" />

<!-- wg.Go -->
<SideBySideSlide
  title="wg.Go (Go 1.25 / Aug 2025)"
  language="go"
  leftLabel="Old"
  rightLabel="New"
  leftContent={waitGroupOld}
  rightContent={waitGroupNew}
/>

<!-- new(expr) -->
<SideBySideSlide
  title="new(expr) (Go 1.26 / Feb 2026)"
  language="go"
  leftLabel="Old"
  rightLabel="New"
  leftContent={newExprOld}
  rightContent={newExprNew}
  terminal={{ caption: "Go 1.25", output: "yearsSince(born) is not a type" }}
/>

<!-- errors.AsType -->
<SideBySideSlide
  title="errors.AsType (Go 1.26 / Feb 2026)"
  language="go"
  leftLabel="Old"
  rightLabel="New"
  leftContent={asTypeOld}
  rightContent={asTypeNew}
/>

<SectionTitle title="LLMs oversimplified to the point of almost being criminal, but just enough to prove my point" />

<TrainingDiagram />

<!-- LLM explainer -->
<FrequencyBars prefix={waitGroupFrequency.prefix} bars={waitGroupFrequency.bars} />

<SectionTitle title="You didn't just hear it from me" />

<!-- Go team quote: https://go.dev/blog/gofix -->
<SectionTitle
  title="“In some cases, even when explicitly told to use a feature, the model would deny that it existed.”"
  subtitle="Alan Donovan, “Using go fix to modernize Go code”, The Go Blog, February 2026"
/>

<SectionTitle title="So I ran an experiment" subtitle="(wasted money)" />

<!-- Experiment setup -->
<FactList
  facts={[
    { figure: "5", label: "agents" },
    { figure: "4", label: "tasks in a fictional bank API" },
    { figure: "6", label: "variations" },
    { figure: "5", label: "runs of each" },
    { figure: "600", label: "runs in total" },
  ]}
/>

<!-- One real prompt, one real answer -->
<PromptAnswer
  prompt={customerSummaryPrompt}
  emphasis="fetch the balances concurrently instead of one after the other"
  answer={exampleAnswer}
  caption="control run 1/5 for pi + DeepSeek V4.1 Flash 1214"
/>

<SectionTitle title="The results" />

<!-- The results: control runs -->
<ScoreGrid condition="control" />

<SectionTitle title="Well, have you tried &lt;X&gt;?" />

<!-- Act 1 conditions against the bare prompt -->
<ConditionBars />

<CostGrid />

<SectionTitle title="But is it really the only way?" />

<ShareChange
  title="So I gave the agent a linter"
  subtitle="percentage of modern Go, baseline versus a lint hook"
  from="control"
  to="golangci-hook-v3"
/>

<!-- Linter coverage -->
<VersusTable title="Which linter catches what?" src="coverage.json" />

<SectionTitle title="But wait! There's more!" />

<!-- Sorted map keys -->
<SideBySideSlide
  title="Sorted map keys (Go 1.23 / Aug 2024)"
  language="go"
  leftLabel="Old"
  rightLabel="New"
  leftContent={sortedKeysOld}
  rightContent={sortedKeysNew}
/>

<!-- Custom rule -->
<WorkflowFile language="go" title="So we just make our own" fileContent={customRule} lineNumbers="" codeSize="0.43em" />

<SectionTitle title="And it's not just about code" />

<!-- House rule -->
<RuleExample wrong={logKeyWrong} right={logKeyRight} />

<!-- Two ways to enforce it -->
<TwoSolutions prompt={reviewerPrompt} promptLabel="AI reviewer" config={sloglintConfig} configLabel="sloglint" />

<!-- Linter versus AI reviewer -->
<VersusTable src="review.json" subtitle="linter vs ai review on a diff" />

<SectionTitle title="What I want you to take away from this" />

<GigoDiagram />

<!-- Meme chart -->
<FindOutChart />

<SectionTitle title="Don't ask it to make no mistakes." subtitle="Give it tools to make them less often." prominentSubtitle />

<LinksSlide
  links={[
    { name: "ponytail", detail: "the agent skill tested", url: "github.com/DietrichGebert/ponytail" },
    { name: "go-modern-guidelines", detail: "JetBrains' rules for modern Go", url: "github.com/JetBrains/go-modern-guidelines" },
    { name: "golangci-lint", detail: "the linter runner used", url: "golangci-lint.run" },
    { name: "“Using go fix to modernize Go code”", detail: "Alan Donovan, The Go Blog", url: "go.dev/blog/gofix" },
    { name: "Kandpal et al., “Long-Tail Knowledge”", detail: "accuracy tracks training-data frequency", url: "arxiv.org/abs/2211.08411" },
    { name: "Cheng et al., “Dated Data”", detail: "real cutoffs predate stated ones", url: "arxiv.org/abs/2403.12958" },
    { name: "Twist et al., “LLMs' Preferences for Libraries”", detail: "models contradict their own recommendations", url: "arxiv.org/abs/2503.17181" },
    { name: "Wang et al., “LLMs Meet Library Evolution”", detail: "deprecated API use in code completion", url: "arxiv.org/abs/2406.09834" },
    { name: "This talk and its experiment", detail: "code and transcripts", url: "github.com/kamefrede/braga-go-talk" },
  ]}
/>

<!-- Links -->
<section>
  <div class="p-8 flex flex-col items-center">
    <h1 class="font-extrabold text-temporalp-500">Thank you!</h1>
    <div class="space-y-4 mt-8">
      <span class="flex flex-row items-center justify-start">
        <img src={github} alt="github png" class="h-10 w-10 mb-0 mt-0" />
        <a class="text-3xl ml-3" href="https://github.com/kamefrede/braga-go-talk" target="_blank"
          >github.com/kamefrede/braga-go-talk</a
        >
      </span>
      <span class="flex flex-row items-center justify-start">
        <img src={linkedin} alt="linkedin png" class="h-10 w-10 mb-0 mt-0" />
        <a class="text-3xl ml-3" href="https://linkedin.com/in/kamefrede/" target="_blank"
          >linkedin.com/in/kamefrede/</a
        >
      </span>
    </div>
  </div>
</section>
