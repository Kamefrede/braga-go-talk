<script lang="ts">
  import { cellHeader, conditionLabel, modernPercent, results } from "../state/results.svelte";

  const ACT_ONE_CONDITIONS = ["control", "make-no-mistakes", "ponytail", "modern-guidelines", "vendored-docs"];
  const BASELINE = "control";

  const data = $derived(results.data);
  const cells = $derived(data?.meta.cells ?? []);

  const conditions = $derived(
    ACT_ONE_CONDITIONS.map((id) => ({
      id,
      label: conditionLabel(id),
    })),
  );

  // Rows share about 470px of Reveal's 700px-tall canvas.
  const rowHeight = $derived(Math.min(72, Math.floor(470 / Math.max(cells.length, 1))));
  const percentSize = $derived(cells.length <= 4 ? 24 : 20);

  const anyPending = $derived(
    cells.some((cell) => conditions.some((condition) => shareFor(condition.id, cell.id).pending)),
  );

  function shareFor(conditionId: string, cellId: string) {
    const entry = data?.modernShare[conditionId]?.[cellId];

    return {
      modern: entry?.share ?? null,
      percent: modernPercent(entry),
      partial: entry?.partialShare ?? 0,
      pending: (entry?.completed ?? 0) === 0,
    };
  }
</script>

<section>
  {#if !data || data.meta.fake}
    <span class="absolute bottom-0 right-0 text-xl font-bold uppercase bg-red-600 text-white px-3 py-1 rounded">placeholder data</span>
  {/if}

  <div class="px-4 flex flex-col items-center">
    {#if !data}
      <p class="text-3xl text-neutral-500">No results yet</p>
    {:else}
      <div
        class="grid items-center gap-x-3"
        style={`grid-template-columns: 210px repeat(${conditions.length}, 1fr); width: 960px;`}
      >
        <span></span>
        {#each conditions as condition (condition.id)}
          <span
            class="self-end text-center text-xl font-semibold text-neutral-100 leading-tight pb-2 rounded-t-lg"
            class:baseline={condition.id === BASELINE}
          >
            {condition.label}
            {#if condition.id === BASELINE}
              <span class="block text-lg font-normal text-neutral-500">baseline</span>
            {/if}
          </span>
        {/each}

        {#each cells as cell (cell.id)}
          {@const header = cellHeader(cell)}
          <span class="text-xl text-right text-neutral-300 leading-tight text-balance pr-1">
            {header.model}
            <span class="block text-base font-normal text-neutral-500">{header.harness} · {header.released}</span>
          </span>
          {#each conditions as condition (condition.id)}
            {@const share = shareFor(condition.id, cell.id)}
            <div
              class="flex items-center gap-2 px-2"
              class:baseline={condition.id === BASELINE}
              style={`height: ${rowHeight}px;`}
            >
              {#if share.pending}
                <div class="flex flex-1 h-4 rounded pending"></div>
                <span class="shrink-0 text-right text-neutral-400 italic" style={`font-size: ${percentSize * 0.75}px; width: 4em;`}>
                  pending
                </span>
              {:else}
                <div class="flex flex-1 h-4 bg-neutral-800 rounded overflow-hidden">
                  <div class="fragment h-full bg-temporalp-600" data-fragment-index="0" style={`width: ${(share.modern ?? 0) * 100}%;`}></div>
                  <div class="fragment h-full partial" data-fragment-index="0" style={`width: ${share.partial * 100}%;`}></div>
                </div>
                <span class="fragment shrink-0 font-bold font-mono text-right leading-none" data-fragment-index="0" style={`font-size: ${percentSize}px; width: 3em;`}>
                  {share.percent}
                </span>
              {/if}
            </div>
          {/each}
        {/each}
      </div>

      <div class="flex gap-8 mt-4 text-xl text-neutral-200 items-center">
        <span class="flex items-center gap-2"><span class="inline-block w-8 h-3 rounded bg-temporalp-600"></span>modern</span>
        <span class="flex items-center gap-2"><span class="inline-block w-8 h-3 rounded partial"></span>partial (modern and old)</span>
        {#if anyPending}
          <span class="flex items-center gap-2 text-neutral-400"><span class="inline-block w-8 h-3 rounded pending"></span>runs still pending</span>
        {/if}
      </div>

      <p class="mt-5 mb-0 text-xl text-neutral-500">percentage of new idioms per variation</p>
    {/if}
  </div>
</section>

<style>
  .baseline {
    background: var(--color-neutral-900);
  }

  .pending {
    border: 2px dashed #6b7079;
  }

  /* Striped, so partial reads apart from modern without colour too. */
  .partial {
    background: repeating-linear-gradient(135deg, #e6b000 0 4px, #f7dc7a 4px 8px);
  }
</style>
