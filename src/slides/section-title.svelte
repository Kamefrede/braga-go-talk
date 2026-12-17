<script lang="ts">
  let {
    title,
    subtitle,
    prominentSubtitle = false,
  }: { title: string; subtitle?: string; prominentSubtitle?: boolean } = $props();
</script>

<section>
  <div class="flex flex-col items-center justify-center px-8">
    <div class="w-24 h-2 bg-temporalp-500 rounded-full mb-10"></div>
    <h2 class="section-title text-7xl font-extrabold text-neutral-100 leading-tight m-0">{title}</h2>
    {#if subtitle}
      <div class="w-12 h-1 bg-temporalp-300 rounded-full my-8"></div>
      {#if prominentSubtitle}
        <p class="section-subtitle text-6xl font-extrabold text-temporalp-500 leading-tight m-0">{subtitle}</p>
      {:else}
        <p class="section-subtitle text-4xl text-neutral-500 m-0">{subtitle}</p>
      {/if}
    {/if}
    <div class="w-24 h-2 bg-temporalp-500 rounded-full mt-10"></div>
  </div>
</section>

<style>
  .section-title {
    max-width: 880px;
    text-wrap: balance;
    text-transform: none;
  }

  .section-subtitle {
    max-width: 880px;
    text-wrap: balance;
  }
</style>
