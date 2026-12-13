<!-- The home screen: the day, the week or the month on the left, and what is
     further away in the tray on the right. Plants can be dragged anywhere. -->
<script lang="ts">
  import { onMount, type Snippet } from 'svelte'
  import type { TopicView } from '../api'
  import { layout, monthOf, offOn, weekOf, type Zoom } from '../calendar'
  import { drag } from '../drag.svelte'
  import { dayLabel, horizonLabel, longDay, longRange } from '../format'
  import { meeting } from '../meeting.svelte'
  import { planner } from '../planner.svelte'
  import { topics } from '../topics.svelte'
  import AskDay from './AskDay.svelte'
  import DayView from './DayView.svelte'
  import MorningBand from './MorningBand.svelte'
  import { concerned, morning } from '../morning.svelte'
  import Flag from './Flag.svelte'
  import GreenhouseSwitcher from './GreenhouseSwitcher.svelte'
  import MonthView from './MonthView.svelte'
  import Plant from './Plant.svelte'
  import PlantInput from './PlantInput.svelte'
  import RecordMeeting from './RecordMeeting.svelte'
  import SeedTray from './SeedTray.svelte'
  import WeekView from './WeekView.svelte'

  let {
    onopen, onedit, menu,
  }: { onopen: (id: string, minutes?: boolean) => void; onedit: () => void; menu: Snippet } = $props()

  const ZOOMS: { id: Zoom; label: string }[] = [
    { id: 'day', label: 'Day' }, { id: 'week', label: 'Week' }, { id: 'month', label: 'Month' },
  ]

  onMount(() => {
    planner.tick()
    const timer = setInterval(planner.tick, 30_000)
    return () => {
      clearInterval(timer)
      planner.asking = undefined
    }
  })

  let off = $derived(offOn(planner.today, topics.greenhouses, topics.current))
  let plan = $derived(layout(topics.visible, planner.zoom, planner.today, off))

  const count = (n: number, rest: string) => `${n} ${n === 1 ? 'topic' : 'topics'} ${rest}`
  let waiting = $derived(plan.today.filter((t) => t.bud).length)
  let title = $derived.by(() => {
    if (planner.zoom === 'day') return longDay(planner.today)
    const days = planner.zoom === 'week' ? weekOf(planner.today) : monthOf(planner.today)
    return longRange(days[0], days[days.length - 1])
  })
  let summary = $derived.by(() => {
    if (!topics.loaded) return ''
    if (planner.zoom === 'week') {
      const placed = [...plan.days.values()].flat().length
      return count(placed, placed === 1 ? 'has a day' : 'have a day') + (plan.loose.length ? `, ${plan.loose.length} still ${plan.loose.length === 1 ? 'needs' : 'need'} one.` : '.')
    }
    if (!plan.today.length) return Object.keys(planner.decided).length ? 'Done for today. Enjoy the garden.' : 'Nothing for today.'
    return count(plan.today.length, 'for today') + (waiting ? `, ${waiting} waiting for you.` : '.')
  })
  let moved = $derived(planner.moved && topics.byId(planner.moved.id))
  let ids = $derived(concerned(plan.today, topics.visible, planner.today))
  // The start of the day, once the topics are there.
  $effect(() => {
    if (topics.loaded && planner.zoom === 'day' && ids.length) {
      const day = planner.today
      const list = ids
      queueMicrotask(() => morning.start(day, list))
    }
  })
  const open = (t: TopicView, minutes?: boolean) => onopen(t.id, minutes)
</script>

<div class="home {planner.zoom}" class:dragging={drag.topic}>
  <div class="period">
    <header class="drag">
      <div class="no-drag"><GreenhouseSwitcher {onedit} /></div>
      <div class="zoom no-drag" role="group" aria-label="Zoom">
        {#each ZOOMS as z, i (z.id)}
          <button class:active={planner.zoom === z.id} aria-pressed={planner.zoom === z.id} onclick={() => (planner.zoom = z.id)} title="⌘{i + 1}">{z.label}</button>
        {/each}
      </div>
    </header>
    <h1>{title}</h1>
    {#if planner.zoom === 'month'}
      <p class="summary">A plant is the next time you work on it. <Flag label="A flag is a deadline." /></p>
    {:else}
      <p class="summary">
        <span>{summary}</span>
        {#if planner.zoom === 'day' && ids.length}
          <button class="focus-button" onclick={() => morning.suggest(planner.today, ids)} disabled={morning.choosing} title="Claude suggests the topic to tackle now">Focus</button>
        {/if}
      </p>
    {/if}

    {#if planner.zoom === 'day'}
      <MorningBand day={planner.today} {ids} onopen={open} />
      <DayView {plan} onopen={open} />
    {:else if planner.zoom === 'week'}
      <WeekView {plan} onopen={open} />
    {:else}
      <MonthView {plan} onopen={open} />
    {/if}

    {#if planner.error}<p class="error" role="alert">{planner.error}</p>{/if}
    {#if planner.moved && moved}
      <p class="moved" role="status">
        <span><strong>{moved.title}</strong> is now for {moved.horizon === 'today' ? 'today' : moved.next ? dayLabel(moved.next) : horizonLabel(moved.horizon).toLowerCase()}.</span>
        <button class="ghost" onclick={planner.undoMove}>Undo</button>
        <button class="ghost" onclick={() => (planner.moved = undefined)} aria-label="Close">×</button>
      </p>
    {/if}
    <footer>
      <div class="plant"><PlantInput /></div>
      {#if !meeting.state?.recording}<RecordMeeting onstarted={(id) => onopen(id)} />{/if}
    </footer>
  </div>

  <aside>
    <div class="menu drag"><div class="no-drag">{@render menu()}</div></div>
    <SeedTray sections={plan.tray} onopen={open} />
  </aside>
</div>

{#if planner.asking}
  {#key planner.asking}<AskDay question={planner.asking} />{/key}
{/if}
{#if drag.topic}
  <div class="ghost-plant" style:left="{drag.x}px" style:top="{drag.y}px">
    <Plant topic={drag.topic} height={64} pot />
    <span>{drag.topic.title}</span>
  </div>
{/if}

<style>
  .home { display: grid; grid-template-columns: minmax(0, 1fr) var(--tray-width); height: 100%; --tray-width: clamp(216px, 35%, 440px); }
  .week { --tray-width: clamp(216px, 25%, 320px); }
  .month { --tray-width: clamp(216px, 21%, 280px); }
  .dragging, .dragging :global(*) { cursor: grabbing !important; }
  .period { min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 0 24px 14px 28px; }
  header { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 52px; padding: 8px 0 4px 56px; }
  .zoom { flex: none; display: flex; padding: 3px; border-radius: 10px; background: var(--pale); }
  .zoom button { padding: 5px 14px; border: 0; border-radius: 8px; background: none; font-weight: 600; }
  .zoom .active { background: var(--leaf); color: var(--on-leaf); }
  h1 { margin: 4px 0 0; font-size: 30px; line-height: 1.1; font-weight: 700; letter-spacing: -.02em; }
  .summary { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 14px; min-height: 22px; margin: 5px 0 10px; font-size: 15px; color: var(--text-soft); }
  .summary :global(.flag) { font-size: inherit; }
  .focus-button { padding: 2px 12px; border-radius: 999px; border: 1px solid var(--leaf); background: none; color: var(--text); font-size: 14px; font-weight: 600; }
  .focus-button:hover { background: var(--leaf-soft); }
  footer { flex: none; display: flex; flex-wrap: wrap; align-items: flex-start; gap: 8px 10px; margin-top: 12px; }
  .plant { flex: 1 1 260px; min-width: 0; }
  .plant :global(input) { padding: 8px 12px; border: 2px solid var(--leaf); border-radius: 10px; font-size: 15px; }
  footer :global(.record) { padding: 9px 16px; border-radius: 10px; background: var(--leaf); color: var(--on-leaf); font-weight: 600; }
  .moved { display: flex; align-items: center; gap: 6px; margin: 10px 0 0; padding: 5px 6px 5px 14px; border-radius: 10px; background: var(--leaf-soft); }
  .moved span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .error { margin: 8px 0 0; color: var(--sun); }
  aside { min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 0 16px 10px; background: var(--tray); color: var(--on-tray); --plant-lift: 14%; --leaf: #7fd6a0; --frost: #a5c4e2; --bud: #ff9cc4; --sun: #ffc76b; --plum: #cdb3e6; --pot: #e0a07f; }
  .menu { display: flex; justify-content: flex-end; align-items: center; min-height: 52px; }
  .ghost-plant { position: fixed; z-index: 10; pointer-events: none; transform: translate(-50%, -60%); display: flex; flex-direction: column; align-items: center; }
  .ghost-plant span { max-width: 160px; margin-top: 4px; padding: 2px 8px; border-radius: 6px; background: var(--text); color: var(--bg); font-size: 12px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (max-width: 900px) {
    .period { padding: 0 14px 10px 16px; }
    header { padding-left: 68px; }
    .zoom button { padding: 5px 9px; }
    .plant { flex-basis: 160px; }
    h1 { font-size: 24px; }
    aside { padding: 0 10px 8px; }
    .menu :global(button) { padding: 5px 6px; }
  }
</style>
