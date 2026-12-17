<script lang="ts">
  let { wrong, right }: { wrong: string; right: string } = $props();
</script>

<section>
  <div class="px-4 flex flex-col items-center">
    <div class="flex flex-col gap-6 text-left">
      <pre class="rule-code"><code data-trim data-noescape class="hljs language-go">{wrong}</code></pre>
      <pre class="rule-code"><code data-trim data-noescape class="hljs language-go">{right}</code></pre>
    </div>
  </div>
</section>

<style>
  .rule-code {
    width: auto !important;
    margin: 0 !important;
    font-size: 22px !important;
  }

  .rule-code code {
    max-height: none;
    white-space: pre;
  }
</style>
