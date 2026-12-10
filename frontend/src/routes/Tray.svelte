<!-- Window of the menu bar icon: the topics of the day. -->
<script lang="ts">
  import { AppService } from '../lib/api'
  import { addDays, currentDay, layout, offOn, upcoming } from '../lib/calendar'
  import { dayLabel, dueLabel, dueStatus, reason } from '../lib/format'
  import { topics } from '../lib/topics.svelte'
  import Flag from '../lib/components/Flag.svelte'
  import GreenhouseDot from '../lib/components/GreenhouseDot.svelte'
  import GreenhouseSwitcher from '../lib/components/GreenhouseSwitcher.svelte'
  import Plant from '../lib/components/Plant.svelte'
  import PlantInput from '../lib/components/PlantInput.svelte'
  import RecordingBar from '../lib/components/RecordingBar.svelte'
  import RecordMeeting from '../lib/components/RecordMeeting.svelte'
  import { meeting } from '../lib/meeting.svelte'

  // Topics are read again every minute.
  let today = $derived((void topics.active, currentDay()))
  let items = $derived(layout(topics.visible, 'day', today, offOn(today, topics.greenhouses, topics.current)).today)
  let next = $derived(upcoming(topics.visible))
</script>

<div class="tray">
  <header>
    <h1>Today</h1>
    <button class="open" onclick={() => AppService.ShowMain()}>Open</button>
  </header>
  {#if topics.greenhouses.length > 1}<div class="switch"><GreenhouseSwitcher /></div>{/if}
  <div class="plant-box"><PlantInput /></div>
  <ul>
    {#each items as t (t.id)}
      {@const why = reason(t)}
      <li>
        <button onclick={() => AppService.OpenTopic(t.id)}>
          <span class="plant"><Plant topic={t} height={52} pot /></span>
          <span class="info">
            <span class="title">{t.title}</span>
            <span class="why" class:hot={why.action}><GreenhouseDot topic={t} /> {why.text}</span>
            {#if ['overdue', 'today'].includes(dueStatus(t.dueDate))}<Flag label={dueLabel(t.dueDate)} />{/if}
          </span>
        </button>
      </li>
    {:else}
      {#if topics.loaded}<li class="empty">Nothing for today. Enjoy the garden.</li>{/if}
    {/each}
  </ul>
  <footer>
    {#if next}
      <p>{next.day === addDays(today, 1) ? 'Tomorrow' : dayLabel(next.day)}: {next.topics.map((t) => t.title).join(', ')}</p>
    {/if}
    <RecordingBar onopen={(id) => AppService.OpenTopic(id)} />
    {#if !meeting.state?.recording}<RecordMeeting />{/if}
    <div class="links">
      <button class="ghost" onclick={() => AppService.OpenSettings()}>Settings</button>
      <button class="ghost" onclick={() => AppService.Quit()}>Quit</button>
    </div>
  </footer>
</div>

<style>
  .tray { display: flex; flex-direction: column; height: 100%; background: var(--bg); border: 1px solid var(--line); border-radius: 12px; overflow: hidden; }
  header { display: flex; align-items: center; justify-content: space-between; padding: 12px 10px 6px 16px; }
  h1 { margin: 0; font-size: 22px; font-weight: 700; letter-spacing: -.01em; }
  .open { border: 0; background: none; color: var(--leaf); font-size: 15px; font-weight: 600; }
  .switch { padding: 0 10px 6px; }
  .plant-box { padding: 2px 16px 8px; }
  .plant-box :global(input) { padding: 7px 12px; border: 2px solid var(--leaf); border-radius: 10px; font-size: 15px; }
  ul { flex: 1; min-height: 0; margin: 0; padding: 0 8px; overflow: auto; list-style: none; }
  li button { width: 100%; display: flex; align-items: center; gap: 10px; padding: 6px 8px; border: 0; background: none; text-align: left; }
  li button:hover { background: var(--hover); }
  .plant { flex: 0 0 46px; display: flex; justify-content: center; }
  .info { flex: 1; min-width: 0; line-height: 1.25; }
  .title { font-size: 16px; font-weight: 600; overflow: hidden; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
  .why { display: flex; align-items: center; gap: 5px; margin: 2px 0; color: var(--text-soft); }
  .hot { color: var(--bud); }
  .empty { padding: 20px 8px; color: var(--text-soft); }
  footer { flex: none; padding: 10px 16px 6px; background: var(--tray); color: var(--on-tray); }
  footer p { margin: 0 0 8px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  footer :global(.record) { width: 100%; padding: 9px; border-radius: 10px; background: #fff; color: #10231a; font-weight: 600; }
  footer :global(.ask), footer :global(.bar) { color: var(--text); }
  .links { display: flex; justify-content: space-between; margin: 4px -8px 0; }
  .links button { color: var(--tray-soft); }
</style>
