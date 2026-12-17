<script lang="ts">
  import { cellHeader, featureRelease, results } from "../state/results.svelte";

  let { condition }: { condition: string } = $props();

  const data = $derived(results.data);
  const cells = $derived(data?.meta.cells ?? []);

  // Above this modern share the square is dark enough to need white text.
  const LIGHT_TEXT_FROM = 0.5;

  function squareFor(featureId: string, cellId: string) {
    const runs = data?.outcomes[condition]?.[featureId]?.[cellId] ?? [];
    const completed = runs.filter((outcome) => outcome !== null);
    // A run where the feature did not apply says nothing about modern versus old.
    const applicable = completed.filter((outcome) => outcome !== "neither");
    const modern = applicable.filter((outcome) => outcome === "modern").length;
    const share = applicable.length > 0 ? modern / applicable.length : 0;

    return {
      modern,
      applicable: applicable.length,
      notApplicable: completed.length > 0 && applicable.length === 0,
      share,
      partial: applicable.includes("both"),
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
      <div class="score-grid grid items-center" style={`grid-template-columns: auto repeat(${cells.length}, 128px);`}>
        <span></span>
        {#each cells as cell (cell.id)}
          {@const header = cellHeader(cell)}
          <span class="self-end text-center text-xl font-bold text-neutral-200 leading-tight text-balance pb-1">
            <span class="block text-base font-normal text-neutral-500">{header.released}</span>
            {header.model}
            <span class="block text-lg font-normal text-neutral-500">{header.harness}</span>
          </span>
        {/each}

        {#each data.meta.features as feature (feature.id)}
          <span class="font-mono text-2xl text-right text-neutral-100 pr-3 whitespace-nowrap leading-none">
            {feature.label}
            <span class="block mt-1 font-sans text-base leading-none text-neutral-500">{featureRelease(feature.id)}</span>
          </span>
          {#each cells as cell (cell.id)}
            {@const square = squareFor(feature.id, cell.id)}
            {#if square.notApplicable}
              <span class="fragment square not-applicable font-mono" data-fragment-index="0">–</span>
            {:else}
            <span
              class="fragment square font-mono font-bold"
              data-fragment-index="0"
              class:light-text={square.share > LIGHT_TEXT_FROM}
              style={`--share: ${square.share * 100}%;`}
            >
              {square.modern}/{square.applicable}
              {#if square.partial}
                <span class="partial-mark"></span>
              {/if}
            </span>
            {/if}
          {/each}
        {/each}
      </div>

      <p class="flex gap-6 mt-5 mb-0 text-lg text-neutral-300 items-center">
        <span class="flex items-center gap-3 whitespace-nowrap">
          <span class="legend-ramp"></span>darker = more runs used the modern form
        </span>
        <span class="flex items-center gap-3 whitespace-nowrap">
          <span class="legend-mark"><span class="partial-mark"></span></span>some runs used it only in part
        </span>
        <span class="flex items-center gap-3 whitespace-nowrap">
          <span class="legend-na">–</span>the feature did not apply
        </span>
      </p>

      <p class="mt-3 mb-0 text-xl text-neutral-500">number of runs that used the new idioms</p>
    {/if}
  </div>
</section>

<style>
  .score-grid {
    column-gap: 8px;
    row-gap: 6px;
  }

  .square {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    height: 48px;
    border-radius: 6px;
    font-size: 28px;
    overflow: hidden;
    color: var(--color-neutral-100);
    background: color-mix(in oklab, var(--color-temporalp-600) var(--share), var(--color-neutral-800));
  }

  /* Outlined, not filled, so it never reads as a pale 0/5. */
  .not-applicable {
    background: transparent;
    border: 2px dashed var(--color-neutral-500);
    color: var(--color-neutral-500);
  }

  .legend-na {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    border-radius: 4px;
    border: 2px dashed var(--color-neutral-500);
    color: var(--color-neutral-500);
    font-family: var(--font-mono);
  }

  .light-text {
    color: #ffffff;
  }

  .partial-mark {
    position: absolute;
    top: 0;
    right: 0;
    width: 0;
    height: 0;
    border-top: 18px solid #e6b000;
    border-left: 18px solid transparent;
  }

  .legend-ramp {
    display: inline-block;
    width: 64px;
    height: 24px;
    border-radius: 4px;
    background: linear-gradient(90deg, var(--color-neutral-800), var(--color-temporalp-600));
  }

  .legend-mark {
    position: relative;
    display: inline-block;
    width: 24px;
    height: 24px;
    border-radius: 4px;
    overflow: hidden;
    background: var(--color-neutral-800);
  }
</style>
