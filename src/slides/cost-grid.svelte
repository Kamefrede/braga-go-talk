<script lang="ts">
  import { cellHeader, conditionLabel, results } from "../state/results.svelte";

  const CONDITIONS = ["make-no-mistakes", "ponytail", "modern-guidelines", "vendored-docs"];

  // A change this large or larger gets the full tint.
  const FULL_TINT_AT = 0.6;
  // Above this tint the square is dark enough to need white text.
  const LIGHT_TEXT_FROM = 0.5;

  const data = $derived(results.data);
  const cells = $derived(data?.meta.cells ?? []);

  function squareFor(conditionId: string, cellId: string) {
    const ratio = data?.costPerRun?.[conditionId]?.[cellId]?.ratioToControl ?? null;

    if (ratio === null) {
      return undefined;
    }

    const change = Math.round((ratio - 1) * 100);
    const tint = Math.min(Math.abs(ratio - 1) / FULL_TINT_AT, 1);

    return {
      label: `${change < 0 ? "−" : "+"}${Math.abs(change)}%`,
      colour: ratio > 1 ? "#dc2626" : "#16a34a",
      tint,
    };
  }
</script>

<section>
  {#if !data || data.meta.fake}
    <span class="absolute bottom-0 right-0 text-xl font-bold uppercase bg-red-600 text-white px-3 py-1 rounded">placeholder data</span>
  {/if}

  <div class="px-2 flex flex-col items-center">
    {#if !data}
      <p class="text-3xl text-neutral-500">No results yet</p>
    {:else}
      <div class="cost-grid grid items-center" style={`grid-template-columns: auto repeat(${CONDITIONS.length}, 150px);`}>
        <span></span>
        {#each CONDITIONS as conditionId (conditionId)}
          <span class="self-end text-center text-xl font-bold text-neutral-200 leading-tight text-balance pb-1">
            {conditionLabel(conditionId)}
          </span>
        {/each}

        {#each cells as cell (cell.id)}
          {@const header = cellHeader(cell)}
          <span class="text-xl text-right text-neutral-300 leading-tight text-balance pr-3">
            {header.model}
            <span class="block text-base font-normal text-neutral-500">{header.harness} · {header.released}</span>
          </span>
          {#each CONDITIONS as conditionId (conditionId)}
            {@const square = squareFor(conditionId, cell.id)}
            {#if square}
              <span
                class="square font-mono font-bold"
                class:light-text={square.tint > LIGHT_TEXT_FROM}
                style={`--tint: ${square.tint * 100}%; --colour: ${square.colour};`}
              >
                {square.label}
              </span>
            {:else}
              <span class="square font-mono">–</span>
            {/if}
          {/each}
        {/each}
      </div>

      <p class="mt-5 mb-0 text-xl text-neutral-500">cost per run, compared with baseline</p>
    {/if}
  </div>
</section>

<style>
  .cost-grid {
    column-gap: 8px;
    row-gap: 6px;
  }

  .square {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 60px;
    border-radius: 6px;
    font-size: 28px;
    color: var(--color-neutral-100);
    background: color-mix(in oklab, var(--colour, transparent) var(--tint, 0%), var(--color-neutral-800));
  }

  .light-text {
    color: #ffffff;
  }
</style>
