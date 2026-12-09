<!-- Add, edit, sort and delete greenhouses. Every change is saved at once. -->
<script lang="ts">
  import { GreenhouseService, type GreenhouseInfo } from '../api'
  import { topics } from '../topics.svelte'

  const COLORS = ['leaf', 'frost', 'bud', 'sun', 'clay', 'plum']
  const DAYS = [
    { id: 1, label: 'Mon' }, { id: 2, label: 'Tue' }, { id: 3, label: 'Wed' }, { id: 4, label: 'Thu' },
    { id: 5, label: 'Fri' }, { id: 6, label: 'Sat' }, { id: 0, label: 'Sun' },
  ]

  let name = $state('')
  let error = $state('')
  let removing = $state('')
  let moveTo = $state('')
  let fate = $state<'move' | 'delete'>('move')
  /** Bumped to redraw the fields from the saved values after a refusal. */
  let revision = $state(0)

  async function run(action: () => Promise<unknown>): Promise<boolean> {
    try {
      await action()
      error = ''
      return true
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      revision++
      return false
    } finally {
      topics.refresh()
    }
  }

  const save = (g: GreenhouseInfo, change: Partial<GreenhouseInfo>) => run(() => GreenhouseService.Save({ ...g, ...change }))

  async function add(e: SubmitEvent) {
    e.preventDefault()
    if (name.trim() && (await run(() => GreenhouseService.Add(name)))) name = ''
  }

  function move(index: number, by: number) {
    const ids = topics.greenhouses.map((g) => g.id)
    const [id] = ids.splice(index, 1)
    ids.splice(index + by, 0, id)
    return run(() => GreenhouseService.Order(ids))
  }

  function toggleDay(g: GreenhouseInfo, day: number) {
    const on = g.days ?? []
    const days = on.includes(day) ? on.filter((d) => d !== day) : [...on, day]
    return save(g, { days })
  }

  const count = (id: string) => [...topics.active, ...topics.herbarium].filter((t) => t.greenhouseId === id).length

  const topicsLabel = (n: number) => (n === 1 ? '1 topic' : `${n} topics`)

  function askRemove(id: string) {
    removing = id
    fate = 'move'
    moveTo = topics.greenhouses.find((g) => g.id !== id)!.id
  }

  async function remove(n: number) {
    const id = removing
    const done = await run(() =>
      n && fate === 'delete' ? GreenhouseService.RemoveWithTopics(id, n) : GreenhouseService.Remove(id, moveTo),
    )
    if (done) removing = ''
  }
</script>

<div class="greenhouses">
  <header class="drag">
    <h2>Greenhouses</h2>
    <p class="muted">Sort your topics: work, personal, a project…</p>
  </header>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#key revision}
    {#each topics.greenhouses as g, i (g.id)}
      <section aria-label={g.name}>
        <div class="row">
          <span class="dot {g.color}"></span>
          <input
            type="text"
            aria-label="Name"
            maxlength="40"
            value={g.name}
            onchange={(e) => save(g, { name: e.currentTarget.value })}
            onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
          />
          <button class="ghost" aria-label="Move up" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
          <button class="ghost" aria-label="Move down" disabled={i === topics.greenhouses.length - 1} onclick={() => move(i, 1)}>↓</button>
          {#if topics.greenhouses.length > 1}<button class="ghost" onclick={() => askRemove(g.id)}>Delete…</button>{/if}
        </div>

        {#if removing === g.id}
          {@const n = count(g.id)}
          <div class="confirm">
            {#if n}
              <label class="row">
                <input type="radio" name="topics-{g.id}" value="move" bind:group={fate} />
                Move its {topicsLabel(n)} to
                <select bind:value={moveTo} onchange={() => (fate = 'move')} aria-label="Move topics to">
                  {#each topics.greenhouses.filter((o) => o.id !== g.id) as o (o.id)}<option value={o.id}>{o.name}</option>{/each}
                </select>
              </label>
              <label class="row">
                <input type="radio" name="topics-{g.id}" value="delete" bind:group={fate} />
                Delete its {topicsLabel(n)} too
              </label>
              {#if fate === 'delete'}
                <p>
                  This cannot be undone. It includes the herbarium, notes, recordings and scratch folders, and stops open Claude
                  sessions. Folders you chose yourself are kept.
                </p>
              {/if}
            {:else}
              <span>It has no topics.</span>
            {/if}
            <div class="row">
              <button onclick={() => remove(n)}>
                {n && fate === 'delete' ? `Delete greenhouse and ${topicsLabel(n)}` : 'Delete greenhouse'}
              </button>
              <button class="ghost" onclick={() => (removing = '')}>Keep</button>
            </div>
          </div>
        {/if}

        <div class="row">
          <span class="label">Colour</span>
          {#each COLORS as c (c)}
            <button class="swatch" class:chosen={g.color === c} aria-label={c} aria-pressed={g.color === c} onclick={() => save(g, { color: c })}>
              <span class="dot {c}"></span>
            </button>
          {/each}
        </div>

        <div class="row">
          <label class="label" for="own-{g.id}">Reminders</label>
          <select id="own-{g.id}" value={g.ownSchedule ? 'own' : 'app'} onchange={(e) => save(g, { ownSchedule: e.currentTarget.value === 'own' })}>
            <option value="app">As in the settings</option>
            <option value="own">Its own schedule</option>
          </select>
        </div>
        {#if g.ownSchedule}
          <div class="schedule">
            <label><input type="checkbox" checked={g.reminders} onchange={(e) => save(g, { reminders: e.currentTarget.checked })} /> Send reminders</label>
            {#if g.reminders}
              <div class="days">
                {#each DAYS as d (d.id)}
                  <button class:on={g.days?.includes(d.id)} aria-pressed={g.days?.includes(d.id) ?? false} onclick={() => toggleDay(g, d.id)}>{d.label}</button>
                {/each}
              </div>
              <div class="row">
                <label><input type="checkbox" checked={g.quietHours} onchange={(e) => save(g, { quietHours: e.currentTarget.checked })} /> Quiet</label>
                {#if g.quietHours}
                  from <input type="time" aria-label="Quiet from" value={g.quietFrom} onchange={(e) => save(g, { quietFrom: e.currentTarget.value })} />
                  to <input type="time" aria-label="Quiet until" value={g.quietTo} onchange={(e) => save(g, { quietTo: e.currentTarget.value })} />
                {/if}
              </div>
            {/if}
          </div>
        {/if}
      </section>
    {/each}
  {/key}

  <form class="row" onsubmit={add}>
    <input type="text" bind:value={name} maxlength="40" placeholder="New greenhouse…" aria-label="New greenhouse name" />
    <button type="submit" disabled={!name.trim()}>Add</button>
  </form>
</div>

<style>
  .greenhouses { height: 100%; overflow: auto; padding: 22px 20px; }
  .greenhouses > :global(*) { max-width: 560px; }
  h2 { margin: 0; font-size: 19px; }
  header p { margin: 2px 0 14px; }
  section { padding: 12px 0; border-top: 1px solid var(--line); }
  .row { display: flex; align-items: center; gap: 6px; min-height: 32px; flex-wrap: wrap; }
  .row > input[type='text'] { flex: 1; min-width: 160px; }
  form { padding-top: 12px; border-top: 1px solid var(--line); }
  .label { width: 80px; color: var(--text-soft); }
  .confirm { margin: 4px 0 8px; padding: 6px 12px; background: var(--bg-sunken); border-radius: var(--radius); }
  .confirm p { margin: 2px 0 6px; color: var(--sun); }
  .swatch { padding: 5px; border-color: transparent; background: transparent; line-height: 0; border-radius: 50%; }
  .swatch.chosen { border-color: var(--text-soft); }
  .schedule { padding-left: 86px; }
  .days { display: flex; gap: 4px; margin: 6px 0; }
  .days button { padding: 2px 8px; color: var(--text-faint); background: transparent; }
  .days button.on { background: var(--leaf-soft); color: var(--text); }
  .error { color: var(--sun); }
</style>
