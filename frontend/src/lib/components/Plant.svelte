<!--
  A topic's plant: size is age, vigor is attention, shape and hue come from
  the topic's id. Without a pot it is framed as tightly as its size allows,
  to stay readable as a small icon.
-->
<script lang="ts">
  import type { TopicView } from '../api'
  import { BOX, ICON_FRAME, plantShape, type Size } from '../geometry'

  let {
    topic,
    height,
    pot = false,
  }: {
    topic: Pick<TopicView, 'id' | 'size' | 'vigor' | 'bud' | 'dormant'>
    height: number
    pot?: boolean
  } = $props()

  const POT = 30
  let size = $derived(topic.size as Size)
  let shape = $derived(plantShape(topic.id, size, topic.vigor, topic.dormant))
  let frame = $derived(
    pot
      ? { x: -BOX.half, y: -BOX.height, w: 2 * BOX.half, h: BOX.height + POT }
      : { x: -ICON_FRAME[size] / 2, y: -ICON_FRAME[size] + 2, w: ICON_FRAME[size], h: ICON_FRAME[size] },
  )
  let budAngle = $derived((shape.bud.angle * 180) / Math.PI)
  const fill = (shade: number) => {
    const { h, s, l, lift } = shape.color
    return `hsl(${h.toFixed(1)} ${s.toFixed(1)}% calc(${(l + shade).toFixed(1)}% + ${lift.toFixed(2)} * var(--plant-lift)))`
  }
</script>

<svg
  {height}
  width={(height * frame.w) / frame.h}
  viewBox="{frame.x} {frame.y} {frame.w} {frame.h}"
  aria-hidden="true"
>
  {#if pot}
    <path d="M-17 6 L-13 28 Q-12.6 30 -10.5 30 L10.5 30 Q12.6 30 13 28 L17 6 Z" class="pot" />
    <ellipse cx="0" cy="1" rx="17" ry="3.4" class="soil" />
    <path d="M-19.5 1 Q0 6.5 19.5 1 L19.5 6.5 Q19.5 8 18 8 L-18 8 Q-19.5 8 -19.5 6.5 Z" class="rim" />
  {/if}
  {#each shape.stems as s, i (i)}
    <path d={s.d} class="stem" class:wood={s.woody} stroke-width={s.width} style:stroke={s.woody ? undefined : fill(-6)} />
  {/each}
  {#each shape.leaves as l, i (i)}
    <path d={l.d} style:fill={fill(l.shade)} />
    {#if pot}<path d={l.vein} class="vein" style:stroke={fill(l.shade - 8)} />{/if}
  {/each}
  {#if pot}
    {#each shape.fallen as l, i (i)}<path d={l.d} style:fill={fill(l.shade)} />{/each}
  {/if}
  {#if topic.bud && pot}
    <g transform="translate({shape.bud.x} {shape.bud.y}) rotate({budAngle})">
      <path d="M0 2 C-9 -2 -7 -12 0 -18 C7 -12 9 -2 0 2 Z" class="bud" />
      <path d="M0 3 C-7 1 -8 -4 -6.5 -8 C-4 -5 -2 -4 0 -4 C2 -4 4 -5 6.5 -8 C8 -4 7 1 0 3 Z" style:fill={fill(-4)} />
    </g>
  {:else if topic.bud}
    <!-- In an icon the bud is the message: always the same dot, same place. -->
    <circle cx={frame.x + frame.w * 0.84} cy={frame.y + frame.h * 0.2} r={frame.w * 0.15} class="bud" />
  {/if}
</svg>

<style>
  /* Drooping leaves may reach a little out of the frame. */
  svg { flex: none; display: block; overflow: visible; }
  .stem { fill: none; stroke-linecap: round; stroke-linejoin: round; }
  .wood { stroke: var(--wood); }
  .vein { fill: none; stroke-width: .7; stroke-linecap: round; }
  .bud { fill: var(--bud); }
  .pot { fill: var(--pot); }
  .rim { fill: var(--pot-rim); }
  .soil { fill: var(--soil); }
</style>
