<script lang="ts">
  const box = { width: 340, height: 330, gap: 90 };
  const centres = [0, 1, 2].map((i) => i * (box.width + box.gap) + box.width / 2);
  const [pileX, guessX, checkX] = centres;
  const arrowY = 165;
  const loopY = 395;
  const pages = [2, 1, 0];
</script>

<section>
  <svg viewBox="-10 -10 1220 620" class="w-full" role="img" aria-label="How an LLM is trained, in three steps">
    <defs>
      <marker id="arrowhead" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse">
        <path d="M 0 0 L 10 5 L 0 10 z" class="fill-neutral-500" />
      </marker>
    <marker id="loophead" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse">
      <path d="M 0 0 L 10 5 L 0 10 z" class="fill-temporalp-500" />
    </marker>
    </defs>

    {#each centres as x (x)}
      <rect x={x - box.width / 2} y="0" width={box.width} height={box.height} rx="18" class="fill-neutral-950 stroke-neutral-700" stroke-width="3" />
    {/each}

    <text x={pileX} y="58" text-anchor="middle" class="title">A pile of text</text>
    {#each pages as page (page)}
      <rect x={pileX - 100 + page * 12} y={100 - page * 12} width="190" height="120" rx="8" class="fill-white stroke-neutral-600" stroke-width="3" />
    {/each}
    {#each [0, 1, 2, 3] as line (line)}
      <line x1={pileX - 80} x2={pileX + (line === 3 ? 20 : 70)} y1={130 + line * 22} y2={130 + line * 22} class="stroke-neutral-700" stroke-width="6" stroke-linecap="round" />
    {/each}
    <text x={pileX} y="272" text-anchor="middle" class="note">most of the public internet,</text>
    <text x={pileX} y="302" text-anchor="middle" class="note">code included</text>

    <text x={guessX} y="58" text-anchor="middle" class="title">Guess the next word</text>
    <text x={guessX} y="150" text-anchor="middle" class="sentence">the cat sat on the ___</text>
    <rect x={guessX - 70} y="205" width="140" height="64" rx="32" class="fill-accent-900 stroke-accent-300" stroke-width="3" />
    <text x={guessX} y="248" text-anchor="middle" class="word fill-accent-300">roof</text>

    <text x={checkX} y="58" text-anchor="middle" class="title">Check and nudge</text>
    <rect x={checkX - 150} y="115" width="130" height="64" rx="32" class="fill-accent-900 stroke-accent-300" stroke-width="3" />
    <text x={checkX - 85} y="158" text-anchor="middle" class="word fill-accent-300" text-decoration="line-through">roof</text>
    <rect x={checkX + 20} y="115" width="130" height="64" rx="32" class="fill-temporalp-50 stroke-temporalp-500" stroke-width="3" />
    <text x={checkX + 85} y="158" text-anchor="middle" class="word fill-temporalp-500">mat</text>
    <text x={checkX} y="260" text-anchor="middle" class="note">adjust slightly</text>

    <line x1={pileX + box.width / 2 + 8} x2={guessX - box.width / 2 - 10} y1={arrowY} y2={arrowY} class="stroke-neutral-500" stroke-width="5" marker-end="url(#arrowhead)" />
    <line x1={guessX + box.width / 2 + 8} x2={checkX - box.width / 2 - 10} y1={arrowY} y2={arrowY} class="stroke-neutral-500" stroke-width="5" marker-end="url(#arrowhead)" />

    <path
      d={`M ${checkX} ${box.height + 8} V ${loopY - 20} Q ${checkX} ${loopY} ${checkX - 20} ${loopY} H ${guessX + 20} Q ${guessX} ${loopY} ${guessX} ${loopY - 20} V ${box.height + 12}`}
      class="fill-none stroke-temporalp-500"
      stroke-width="5"
      marker-end="url(#loophead)"
    />
    <text x={(guessX + checkX) / 2} y={loopY + 42} text-anchor="middle" class="note loop">repeat a few trillion times</text>

    <text x="600" y="560" text-anchor="middle" class="headline">What it saw most is what it guesses first</text>
  </svg>
</section>

<style>
  text {
    font-family: var(--r-main-font);
  }

  .title {
    font-size: 34px;
    font-weight: 700;
    fill: var(--color-neutral-100);
  }

  .note {
    font-size: 26px;
    fill: var(--color-neutral-500);
  }

  .loop {
    font-size: 28px;
    font-style: italic;
    fill: var(--color-temporalp-500);
  }

  .sentence {
    font-size: 30px;
    font-style: italic;
    fill: var(--color-neutral-100);
  }

  .word {
    font-size: 34px;
    font-weight: 700;
  }

  .headline {
    font-size: 48px;
    font-weight: 800;
    fill: var(--color-neutral-100);
  }
</style>
