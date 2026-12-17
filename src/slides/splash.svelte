<script lang="ts">
  let {
    title,
    subtitle,
    date,
    logoSrc,
  }: {
    title: string;
    subtitle: string;
    date?: string;
    logoSrc?: string;
  } = $props();
</script>

<section>
  <div class="flex flex-row items-center justify-center">
    {#if logoSrc}
      <img src={logoSrc} alt="logo" class="w-32 h-32 m-4" />
    {/if}
    <h1 class="text-temporalp-500">{title}</h1>
  </div>

  <h6 class="mb-0">{subtitle}</h6>
  {#if date}
    <p class="text-temporals-500 mt-0">{date}</p>
  {/if}
</section>
