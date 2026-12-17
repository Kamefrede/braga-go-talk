<script lang="ts">
  type Language = "ts" | "py" | "go";

  let {
    title,
    leftContent,
    rightContent,
    language,
    leftLabel,
    rightLabel,
    codeSize = "0.5em",
    terminal,
  }: {
    title: string;
    leftContent: string;
    rightContent: string;
    language?: Language;
    leftLabel?: string;
    rightLabel?: string;
    codeSize?: string;
    terminal?: { caption: string; output: string };
  } = $props();
</script>

<section>
  <div class="py-8 flex flex-col items-center">
    <h1 class="text-5xl font-bold mb-8">{title}</h1>
    <div class="flex justify-center gap-6 w-full">
      <div class="flex flex-col">
        {#if leftLabel}
          <h3 class="text-2xl font-semibold mb-4 text-accent-300">{leftLabel}</h3>
        {/if}
        {#if language}
          <pre class="side-by-side-code" style={`font-size: ${codeSize} !important;`}><code data-trim data-noescape class={`hljs language-${language}`}>{leftContent}</code></pre>
        {:else}
          <p class="text-xl text-left">{leftContent}</p>
        {/if}
      </div>
      <div class="flex flex-col">
        {#if rightLabel}
          <h3 class="text-2xl font-semibold mb-4 text-temporalp-500">{rightLabel}</h3>
        {/if}
        {#if language}
          <pre class="side-by-side-code" style={`font-size: ${codeSize} !important;`}><code data-trim data-noescape class={`hljs language-${language}`}>{rightContent}</code></pre>
        {:else}
          <p class="text-xl text-left">{rightContent}</p>
        {/if}
      </div>
    </div>

    {#if terminal}
      <div class="terminal mt-6 text-left">
        <span class="block text-lg text-neutral-600 mb-1">{terminal.caption}</span>
        <div class="terminal-output font-mono text-xl px-5 py-3 rounded-md">{terminal.output}</div>
      </div>
    {/if}
  </div>
</section>

<style>
  .side-by-side-code {
    width: auto !important;
    margin: 0 !important;
  }

  .side-by-side-code code {
    max-height: none;
    white-space: pre;
  }

  .terminal-output {
    background: var(--color-neutral-100);
    color: var(--color-accent-400);
  }
</style>
