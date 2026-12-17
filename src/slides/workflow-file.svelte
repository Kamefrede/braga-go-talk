<script lang="ts">
  type Language = "ts" | "py" | "go" | "json";

  let {
    fileContent,
    lineNumbers,
    title,
    language,
    codeSize,
  }: {
    codeSize?: string;
    title: string;
    fileContent: string;
    lineNumbers: string;
    language: Language;
  } = $props();
</script>

<section>
  <div class="py-8 flex flex-col items-center">
    <h1 class="text-5xl font-bold mb-16">{title}</h1>

    <!-- The highlight plugin adds .code-wrapper, whose font-size in app.css is !important. -->
    <pre class="workflow-code" style={codeSize ? `font-size: ${codeSize} !important;` : undefined}><code
        data-trim
        data-noescape
        class={`hljs language-${language}`}
        data-line-numbers={lineNumbers}>{fileContent}</code
      ></pre>
  </div>
</section>

<style>
  .workflow-code {
    width: 100%;
  }
</style>
