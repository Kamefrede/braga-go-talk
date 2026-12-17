<script lang="ts">
  let { facts }: { facts: { figure: string; label: string }[] } = $props();
</script>

<section>
  <div class="grid items-baseline gap-x-6 gap-y-3 mx-auto w-fit" style="grid-template-columns: auto auto;">
    {#each facts as fact (fact.label)}
      <span class="text-8xl font-extrabold text-temporalp-500 text-right leading-none">{fact.figure}</span>
      <span class="text-5xl font-semibold text-neutral-100 text-left leading-none">{fact.label}</span>
    {/each}
  </div>
</section>
