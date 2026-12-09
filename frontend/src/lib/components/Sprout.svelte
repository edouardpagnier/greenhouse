<!--
  Placeholder plant glyph until the generated SVG plants land (step 4).
  `bud` adds a flower bud; `dormant` gives a cool tint.
-->
<script lang="ts">
  let { size = 20, bud = false, dormant = false }: { size?: number; bud?: boolean; dormant?: boolean } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" class:dormant aria-hidden="true">
  <path d="M12 21 V11" class="stem" />
  <path d="M12 13 C6 13 4 9 4 6 C9 6 12 8 12 13 Z" class="leaf" />
  <path d="M12 11 C12 6 15 3 20 3 C20 8 17 11 12 11 Z" class="leaf" />
  {#if bud}
    <circle cx="19" cy="17" r="3.2" class="bud" />
  {/if}
</svg>

<style>
  svg { flex: none; }
  .stem { stroke: var(--leaf); stroke-width: 1.6; stroke-linecap: round; fill: none; }
  .leaf { fill: var(--leaf); }
  .bud { fill: var(--bud); }
  .dormant .stem { stroke: var(--frost); }
  .dormant .leaf { fill: var(--frost); }
</style>
