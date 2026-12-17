<script lang="ts">
  let {
    title,
    prefix,
    bars,
  }: {
    title?: string;
    prefix: string;
    bars: { code: string; value: number; label: string }[];
  } = $props();

  const max = $derived(Math.max(0, ...bars.map((bar) => bar.value)));
</script>

<section>
  <div class="px-4 flex flex-col items-center">
    {#if title}
      <h1 class="text-4xl font-bold mb-12 leading-tight">{title}</h1>
    {/if}

    <p class="text-6xl font-mono font-bold text-neutral-100 mb-12">
      {prefix}<span class="cursor">▍</span>
    </p>

    <div class="flex flex-col gap-8 w-full">
      {#each bars as bar (bar.code)}
        <div class="grid items-center gap-x-6" style="grid-template-columns: 220px 1fr;">
          <code class="text-3xl font-mono font-bold text-right text-neutral-100">{bar.code}</code>
          <div class="flex flex-col items-start gap-1">
            <div
              class="h-12 rounded bg-temporalp-500"
              style={`width: ${max > 0 ? (bar.value / max) * 100 : 0}%; min-width: 12px;`}
            ></div>
            <span class="text-2xl text-neutral-400">{bar.label}</span>
          </div>
        </div>
      {/each}
    </div>
  </div>
</section>

<style>
  .cursor {
    color: var(--color-temporalp-500);
    animation: blink 1s steps(1) infinite;
  }

  @keyframes blink {
    50% {
      opacity: 0;
    }
  }
</style>
