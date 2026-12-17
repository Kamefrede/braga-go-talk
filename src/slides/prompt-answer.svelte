<script lang="ts">
  let {
    prompt,
    emphasis,
    answer,
    caption,
  }: {
    prompt: string;
    emphasis: string;
    answer: string;
    caption: string;
  } = $props();

  // Backtick spans render as code; the emphasised phrase is assumed to sit outside them.
  const segments = $derived(
    prompt
      .trim()
      .split(/`([^`]+)`/)
      .flatMap((text, i) => {
        if (i % 2 === 1) {
          return [{ text, code: true, emphasised: false }];
        }

        return text
          .split(emphasis)
          .flatMap((plain, j) => [
            ...(j > 0 ? [{ text: emphasis, code: false, emphasised: true }] : []),
            { text: plain, code: false, emphasised: false },
          ]);
      }),
  );
</script>

<section>
  <div class="flex flex-col gap-5 items-start text-left">
    <div class="flex flex-col">
      <h3 class="text-xl font-semibold mb-2 text-neutral-500">Prompt</h3>
      <p class="prompt text-neutral-100 m-0">
        {#each segments as segment, i (i)}
          {#if segment.code}
            <code class="font-mono">{segment.text}</code>
          {:else if segment.emphasised}
            <mark>{segment.text}</mark>
          {:else}
            {segment.text}
          {/if}
        {/each}
      </p>
    </div>

    <div class="flex flex-col">
      <h3 class="text-xl font-semibold mb-2 text-accent-300">Answer</h3>
      <pre class="answer-code"><code data-trim data-noescape class="hljs language-go">{answer}</code></pre>
      <p class="text-lg text-neutral-500 mt-2 mb-0">{caption}</p>
    </div>
  </div>
</section>

<style>
  /* Matches the reviewer prompt in two-solutions.svelte. */
  .prompt {
    padding: 16px 20px;
    border-left: 4px solid var(--color-accent-300);
    background: var(--color-neutral-900);
    font-size: 19px;
    line-height: 1.45;
  }

  .prompt code {
    font-size: 0.9em;
    word-break: break-word;
  }

  .prompt mark {
    background: var(--color-temporalp-100);
    color: var(--color-temporalp-700);
    font-weight: 700;
    padding: 0 0.1em;
  }

  .answer-code {
    width: auto !important;
    margin: 0 !important;
    font-size: 20px !important;
  }

  .answer-code code {
    max-height: none;
    white-space: pre;
  }
</style>
