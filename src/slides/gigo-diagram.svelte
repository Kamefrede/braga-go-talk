<script lang="ts">
  const iconY = 290;
  const [inX, gearX, outX] = [170, 600, 1030];
  const bin = { halfWidth: 95, top: iconY - 125, bottom: iconY + 115 };
  const gear = { radius: 72, hole: 28, teeth: 8, loopRadius: 130 };

  const toothAngles = Array.from({ length: gear.teeth }, (_, i) => (360 * i) / gear.teeth);

  // Two clockwise arcs, one above and one below, leaving gaps where the in and out arrows meet the gear.
  const pointAt = (degrees: number) => {
    const radians = (degrees * Math.PI) / 180;
    return `${gearX + gear.loopRadius * Math.cos(radians)} ${iconY + gear.loopRadius * Math.sin(radians)}`;
  };
  const loops = [
    [-155, -25],
    [25, 155],
  ].map(([from, to]) => `M ${pointAt(from)} A ${gear.loopRadius} ${gear.loopRadius} 0 0 1 ${pointAt(to)}`);
  const ribs = [-45, 0, 45];
</script>

<section>
  <svg viewBox="-10 -10 1220 580" class="w-full" role="img" aria-label="Garbage in, garbage out">
    <defs>
      <marker id="gigo-arrowhead" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse">
        <path d="M 0 0 L 10 5 L 0 10 z" class="fill-neutral-500" />
      </marker>
      <marker id="gigo-loophead" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="4" markerHeight="4" orient="auto-start-reverse">
        <path d="M 0 0 L 10 5 L 0 10 z" class="fill-temporalp-500" />
      </marker>
    </defs>

    <text x="600" y="60" text-anchor="middle" class="headline">GIGO</text>

    {#each [inX, outX] as x (x)}
      <rect x={x - 32} y={bin.top - 26} width="64" height="24" rx="8" class="fill-none stroke-neutral-500" stroke-width="6" />
      <rect x={x - bin.halfWidth - 12} y={bin.top} width={2 * (bin.halfWidth + 12)} height="26" rx="8" class="fill-neutral-950 stroke-neutral-500" stroke-width="6" />
      <path
        d={`M ${x - bin.halfWidth} ${bin.top + 40} L ${x + bin.halfWidth} ${bin.top + 40} L ${x + bin.halfWidth - 18} ${bin.bottom} L ${x - bin.halfWidth + 18} ${bin.bottom} Z`}
        class="fill-neutral-950 stroke-neutral-500"
        stroke-width="6"
        stroke-linejoin="round"
      />
      {#each ribs as rib (rib)}
        <line x1={x + rib} x2={x + rib * 0.85} y1={bin.top + 70} y2={bin.bottom - 30} class="stroke-neutral-600" stroke-width="6" stroke-linecap="round" />
      {/each}
    {/each}

    {#each toothAngles as angle (angle)}
      <rect
        x={gearX - 17}
        y={iconY - gear.radius - 22}
        width="34"
        height="44"
        rx="5"
        class="fill-neutral-100"
        transform={`rotate(${angle} ${gearX} ${iconY})`}
      />
    {/each}
    <circle cx={gearX} cy={iconY} r={gear.radius} class="fill-neutral-100" />
    <circle cx={gearX} cy={iconY} r={gear.hole} class="fill-neutral-950" />

    {#each loops as loop (loop)}
      <path d={loop} class="fill-none stroke-temporalp-500" stroke-width="6" stroke-linecap="round" marker-end="url(#gigo-loophead)" />
    {/each}

    <line x1={inX + bin.halfWidth + 30} x2={gearX - gear.loopRadius - 22} y1={iconY} y2={iconY} class="stroke-neutral-500" stroke-width="5" marker-end="url(#gigo-arrowhead)" />
    <line x1={gearX + gear.loopRadius + 14} x2={outX - bin.halfWidth - 36} y1={iconY} y2={iconY} class="stroke-neutral-500" stroke-width="5" marker-end="url(#gigo-arrowhead)" />

    <text x={inX} y={bin.bottom + 75} text-anchor="middle" class="title">Garbage in</text>
    <text x={outX} y={bin.bottom + 75} text-anchor="middle" class="title">Garbage out</text>
  </svg>
</section>

<style>
  text {
    font-family: var(--r-main-font);
  }

  .title {
    font-size: 40px;
    font-weight: 700;
    fill: var(--color-neutral-100);
  }

  .headline {
    font-size: 64px;
    font-weight: 800;
    fill: var(--color-neutral-100);
  }
</style>
