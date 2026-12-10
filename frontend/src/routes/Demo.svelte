<!--
  Internal page to tune the plants: every size at every vigor, then the two
  real views with made-up topics. With `wails3 dev` or `npm run dev` running,
  open http://127.0.0.1:9245/#/demo in a browser.
-->
<script lang="ts">
  import type { TopicView } from '../lib/api'
  import { SIZES } from '../lib/geometry'
  import GreenhouseView from '../lib/components/GreenhouseView.svelte'
  import Plant from '../lib/components/Plant.svelte'
  import TopicList from '../lib/components/TopicList.svelte'

  const VIGORS = [1, 0.8, 0.65, 0.5, 0.35, 0.25, 0.15]
  let seed = $state(1)
  let bud = $state(false)
  let dormant = $state(false)

  const titles = ['Write the RFC', 'Call the bank', 'Fix the DNS', 'Plan the trip to Lisbon with everyone', 'Taxes', 'Garden shed', 'Learn Rust', 'Photo album']
  let topics = $derived(
    Array.from({ length: 16 }, (_, i): TopicView => {
      const state = ['none', 'waiting_input', 'none', 'done_unread', 'running', 'none', 'none', 'none'][i % 8]
      return {
        id: `demo-${seed}-${i}`, title: titles[i % titles.length], notes: '', folder: '',
        horizon: ['today', 'week', 'month', 'someday'][i >> 2], dueDate: i === 6 ? '2020-01-01' : '',
        claudeState: state, hasSession: false, bud: state === 'waiting_input' || state === 'done_unread',
        size: SIZES[(i * 3 + 1) % 5], vigor: i === 5 ? 1 : VIGORS[(i * 2) % 7], wilting: false, minutesReady: false, dormant: i === 5,
        lastUserActivityAt: 0, lastClaudeEventAt: 0, staleAfterMinutes: 0, dormantUntil: 0,
        greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: i, updatedAt: 0,
      }
    }),
  )
</script>

<div class="demo">
  <p class="controls">
    <button onclick={() => seed++}>Other seeds</button>
    <label><input type="checkbox" bind:checked={bud} /> Bud</label>
    <label><input type="checkbox" bind:checked={dormant} /> Snoozed</label>
  </p>
  <table>
    <thead>
      <tr><th></th>{#each VIGORS as v (v)}<th>{v}</th>{/each}</tr>
    </thead>
    <tbody>
      {#each SIZES as size, i (size)}
        <tr>
          <th>{size}</th>
          {#each VIGORS as vigor (vigor)}
            {@const topic = { id: `${seed}-${i}`, size, vigor, bud, dormant }}
            <td><div><Plant {topic} height={130} pot /><Plant {topic} height={28} /></div></td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
  <div class="views">
    <aside><TopicList items={topics} onselect={() => {}} /></aside>
    <main><GreenhouseView items={topics} onselect={() => {}} /></main>
  </div>
</div>

<style>
  .demo { height: 100%; overflow: auto; padding: 16px; }
  .controls { display: flex; gap: 14px; align-items: center; margin: 0 0 8px; }
  th { font-weight: 500; color: var(--text-soft); }
  td div { display: flex; align-items: flex-end; }
  .views { display: grid; grid-template-columns: 290px 810px; margin-top: 20px; border: 1px solid var(--line); width: max-content; }
  aside { background: var(--bg-sunken); padding: 12px 6px; }
</style>
