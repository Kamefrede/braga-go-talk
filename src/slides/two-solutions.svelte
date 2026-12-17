<script lang="ts">
  let {
    prompt,
    promptLabel,
    config,
    configLabel,
  }: {
    prompt: string;
    promptLabel: string;
    config: string;
    configLabel: string;
  } = $props();
</script>

<section>
  <div class="flex gap-8 items-start text-left">
    <div class="flex flex-col flex-1 min-w-0">
      <h3 class="text-3xl font-semibold mb-4 text-accent-300">{promptLabel}</h3>
      <pre class="prompt-text">{prompt.trim()}</pre>
    </div>

    <div class="flex flex-col shrink-0">
      <h3 class="text-3xl font-semibold mb-4 text-temporalp-500">{configLabel}</h3>
      <pre class="config-code"><code data-trim data-noescape class="hljs language-yaml">{config}</code></pre>
    </div>
  </div>
</section>

<style>
  .prompt-text {
    width: auto !important;
    margin: 0 !important;
    padding: 16px 20px;
    box-shadow: none !important;
    border-left: 4px solid var(--color-accent-300);
    background: var(--color-neutral-900);
    color: var(--color-neutral-100);
    font-family: inherit;
    font-size: 19px !important;
    line-height: 1.45;
    white-space: pre-wrap;
  }

  .config-code {
    width: auto !important;
    margin: 0 !important;
    font-size: 22px !important;
  }

  .config-code code {
    max-height: none;
    white-space: pre;
  }
</style>
