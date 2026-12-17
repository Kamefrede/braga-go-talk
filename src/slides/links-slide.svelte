<script lang="ts">
  let { links }: { links: { name: string; detail: string; url?: string }[] } = $props();
</script>

<section>
  <ul class="links m-0 p-0 text-left">
    {#each links as link (link.name)}
      <li class="link text-2xl">
        <span class="font-bold text-neutral-100">{link.name}</span>
        <span class="text-xl text-neutral-500"> — {link.detail}</span>
        {#if link.url}
          <span class="block text-xl font-mono text-temporalp-600">{link.url}</span>
        {/if}
      </li>
    {/each}
  </ul>
</section>

<style>
  .links {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .link {
    line-height: 1.25;
  }

  .link::marker {
    content: none;
  }
</style>
