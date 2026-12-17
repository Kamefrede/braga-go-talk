<script lang="ts">
  import { cellHeader, modernPercent, results } from "../state/results.svelte";

  let { title, subtitle, from, to }: { title: string; subtitle: string; from: string; to: string } = $props();

  const data = $derived(results.data);
  const cells = $derived(data?.meta.cells ?? []);

  const percent = (condition: string, cellId: string) => modernPercent(data?.modernShare[condition]?.[cellId]);
</script>

<section>
  {#if !data || data.meta.fake}
    <span class="absolute bottom-0 right-0 text-xl font-bold uppercase bg-red-600 text-white px-3 py-1 rounded">placeholder data</span>
  {/if}

  <div class="px-4 flex flex-col items-center">
    <h1 class="text-5xl font-bold mb-8">{title}</h1>

    {#if !data}
      <p class="text-3xl text-neutral-500">No results yet</p>
    {:else}
      <div class="grid items-center gap-x-12 gap-y-3" style="grid-template-columns: auto auto;">
        {#each cells as cell (cell.id)}
          {@const header = cellHeader(cell)}
          <span class="text-3xl font-bold text-right text-neutral-200 leading-tight whitespace-nowrap">
            {header.model}
            <span class="block text-xl font-normal text-neutral-500">{header.harness} · {header.released}</span>
          </span>
          <span class="text-7xl font-extrabold text-left leading-none whitespace-nowrap tabular-nums">
            <span class="text-neutral-400">{percent(from, cell.id)}</span>
            <span class="fragment text-neutral-500" data-fragment-index="0">→</span>
            <span class="fragment text-temporalp-600" data-fragment-index="0">{percent(to, cell.id)}</span>
          </span>
        {/each}
      </div>

      <p class="mt-8 mb-0 text-xl text-neutral-500">{subtitle}</p>
    {/if}
  </div>
</section>
