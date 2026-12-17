<script lang="ts">
  import { onMount } from "svelte";
  import { loadTable, type TableData } from "../state/results.svelte";

  let { title, subtitle, src }: { title?: string; subtitle?: string; src: string } = $props();

  const NOT_CAUGHT = "✗";

  // Odd pieces are the captured separators: footnote marks in cells, code spans in footnotes.
  const footnoteMarks = (value: string) => value.split(/(\*+)/);
  const codeSpans = (text: string) => text.split(/`([^`]+)`/);

  let table: TableData | undefined = $state();
  let loaded = $state(false);

  onMount(async () => {
    table = await loadTable(src);
    loaded = true;
  });
</script>

<section>
  {#if loaded && (!table || table.placeholder)}
    <span class="absolute bottom-0 right-0 text-xl font-bold uppercase bg-red-600 text-white px-3 py-1 rounded">placeholder data</span>
  {/if}

  <div class="px-4 flex flex-col items-center">
    {#if title}
      <h1 class="text-4xl font-bold mb-8">{title}</h1>
    {/if}

    {#if loaded && !table}
      <p class="text-3xl text-neutral-500">No data yet</p>
    {:else if table}
      <table class="versus">
        <thead>
          <tr>
            <th></th>
            {#each table.columns as column (column)}
              <th class="text-2xl font-bold text-neutral-200">{column}</th>
            {/each}
          </tr>
        </thead>
        <tbody>
          {#each table.rows as row (row.label)}
            <tr>
              <td class="text-2xl font-semibold text-left text-neutral-100">
                {row.label}
                {#if row.note}<span class="ml-2 text-lg font-normal text-neutral-500">{row.note}</span>{/if}
              </td>
              {#each table.columns as column, i (column)}
                {#if row.values[i] === NOT_CAUGHT}
                  <td class="not-caught text-4xl font-extrabold leading-none">{NOT_CAUGHT}</td>
                {:else}
                  <td class="text-2xl tabular-nums text-neutral-100">
                    {#each footnoteMarks(row.values[i] ?? "–") as piece, j (j)}
                      {#if j % 2 === 1}<span class="mark">{piece}</span>{:else}{piece}{/if}
                    {/each}
                  </td>
                {/if}
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
      {#if table.footnotes}
        <div class="mt-4 text-left self-start">
          {#each table.footnotes as footnote (footnote)}
            <p class="text-xl text-neutral-500 m-0">
              {#each codeSpans(footnote) as piece, j (j)}
                {#if j % 2 === 1}<code class="font-mono">{piece}</code>{:else}{piece}{/if}
              {/each}
            </p>
          {/each}
        </div>
      {/if}
      {#if subtitle}
        <p class="mt-5 mb-0 text-xl text-neutral-500">{subtitle}</p>
      {/if}
    {/if}
  </div>
</section>

<style>
  .versus {
    width: 100%;
    border-collapse: collapse;
  }

  .versus th,
  .versus td {
    padding: 0.3em 0.6em;
    border-bottom: 2px solid var(--color-neutral-800);
    vertical-align: middle;
    white-space: nowrap;
  }

  .mark {
    font-size: 0.8em;
    vertical-align: 0.3em;
    line-height: 0;
    margin-left: 0.05em;
  }

  .not-caught {
    color: #dc2626;
  }
</style>
