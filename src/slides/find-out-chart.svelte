<script lang="ts">
  let {
    title,
    caption,
  }: {
    title?: string;
    caption?: string;
  } = $props();

  const origin = { x: 120, y: 420 };
  const xTip = 760;
  const yTip = 30;
  const arrow = { length: 28, halfWidth: 12 };
  const lineEnd = { x: 680, y: 90 };
  const pointCount = 5;

  const points = Array.from({ length: pointCount }, (_, i) => {
    const t = (i + 1) / pointCount;
    return { x: origin.x + t * (lineEnd.x - origin.x), y: origin.y + t * (lineEnd.y - origin.y) };
  });

  const xArrow = `${xTip},${origin.y} ${xTip - arrow.length},${origin.y - arrow.halfWidth} ${xTip - arrow.length},${origin.y + arrow.halfWidth}`;
  const yArrow = `${origin.x},${yTip} ${origin.x - arrow.halfWidth},${yTip + arrow.length} ${origin.x + arrow.halfWidth},${yTip + arrow.length}`;
</script>

<section>
  <div class="px-4 flex flex-col items-center">
    {#if title}
      <h1 class="text-4xl font-bold mb-8">{title}</h1>
    {/if}

    <svg viewBox="0 0 800 500" class="w-full max-w-3xl" role="img" aria-label="Find out, plotted against fuck around">
      <line
        x1={origin.x}
        y1={origin.y}
        x2={xTip - arrow.length}
        y2={origin.y}
        class="stroke-neutral-100"
        stroke-width="5"
      />
      <polygon points={xArrow} class="fill-neutral-100" />

      <line
        x1={origin.x}
        y1={origin.y}
        x2={origin.x}
        y2={yTip + arrow.length}
        class="stroke-neutral-100"
        stroke-width="5"
      />
      <polygon points={yArrow} class="fill-neutral-100" />

      <line
        x1={origin.x}
        y1={origin.y}
        x2={lineEnd.x}
        y2={lineEnd.y}
        class="stroke-temporalp-500"
        stroke-width="6"
        stroke-linecap="round"
      />
      {#each points as point (point.x)}
        <circle cx={point.x} cy={point.y} r="12" class="fill-temporalp-500" />
      {/each}

      <text
        x={(origin.x + xTip) / 2}
        y={origin.y + 62}
        text-anchor="middle"
        class="text-4xl font-semibold fill-neutral-100"
      >
        Fuck around
      </text>
      <text
        transform={`translate(${origin.x - 50} ${(origin.y + yTip) / 2}) rotate(-90)`}
        text-anchor="middle"
        class="text-4xl font-semibold fill-neutral-100"
      >
        Find out
      </text>
    </svg>

    {#if caption}
      <p class="text-2xl text-neutral-400 mt-4">{caption}</p>
    {/if}
  </div>
</section>
